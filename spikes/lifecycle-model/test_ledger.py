"""File-backed SQLite checks against another connection's committed rows."""

import tempfile
import unittest
from concurrent.futures import ThreadPoolExecutor
from dataclasses import replace
from pathlib import Path
from threading import Barrier
from zipfile import ZipFile

from ledger import Manager, Stale, connect, initialize, read, start
from model import Clock, Shell, sample
from test_model import A, B, F, S

ROOT = Path(__file__).resolve().parents[2]
EMPTY = replace(F, job="empty", members=(), live=(), gone=(A, B))
LOST = replace(F, job="missing", members=())
M1, M2 = (31, 310), (32, 320)


def dbcopy(path, version=8, eol="lf"):
    with ZipFile(ROOT / f"internal/backup/testdata/v{version}-{eol}.zip") as z:
        path.write_bytes(z.read("database/shionari.sqlite"))


def rows(db):
    return db.execute("""SELECT s.started_at_utc_ms, s.last_confirmed_at_utc_ms, s.end_reason,
                         coalesce(sum(p.credited_ms),0) FROM play_sessions s
                         LEFT JOIN play_spans p ON p.session_id=s.id WHERE s.id!='legacy'
                         GROUP BY s.id ORDER BY s.rowid""").fetchall()


class Ledger(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.path = Path(tmp.name) / "case.sqlite"
        dbcopy(self.path)
        self.db = self.connection()
        initialize(self.db)
        self.w = Manager(self.connection(), M1)
        self.o = Manager(self.connection(), M2)
        self.before = start(self.db, F)
        self.ticket = self.w.select(self.before, A, lambda: F)

    def connection(self):
        db = connect(self.path)
        self.addCleanup(db.close)
        return db

    def tick(self, ms, frame=F, who=None, owner="alive", **kw):
        caller = who or self.w
        caller.control_ms = max(caller.control_ms, ms)
        return caller.poll(
            self.ticket, lambda row: (frame, sample(ms), row if owner == "gone" else None), **kw
        )

    def through(self, end, begin=0, **kw):
        for t in range(begin, end + 1):
            self.tick(t * 1000, **kw)

    def test_writer_first(self):
        self.through(7)
        self.assertEqual(rows(self.db), [(0, 5000, None, 5000)])
        self.tick(8000, EMPTY)
        self.tick(9000, EMPTY, self.o)
        self.assertEqual(rows(self.db), [(0, 7000, "job_empty", 7000)])
        self.assertIsNone(read(self.db, 1))
        print("writer first", rows(self.db))

    def test_observer_first(self):
        self.through(7)
        self.assertEqual(self.tick(8000, EMPTY, self.o), "defer")
        self.assertEqual(rows(self.db), [(0, 5000, None, 5000)])
        self.tick(8500, EMPTY)
        self.assertEqual(rows(self.db), [(0, 7000, "job_empty", 7000)])
        self.assertIsNone(read(self.db, 1))
        print("observer first with cooperative writer", rows(self.db))

    def test_unresponsive_writer(self):
        self.through(7)
        self.assertEqual(self.tick(8000, EMPTY, self.o, "unknown"), "defer")
        self.assertEqual(self.tick(9200, EMPTY, self.o), "defer")
        self.tick(9500, EMPTY, self.o)
        self.tick(9600, EMPTY)
        self.assertEqual(rows(self.db), [(0, 5000, "interrupted", 5000)])
        self.assertIsNone(read(self.db, 1))
        print("unresponsive writer after grace", rows(self.db))

    def test_helper(self):
        self.through(7)
        helper = replace(F, members=(B,), live=(B,), gone=(A,))
        self.through(18, 8, frame=helper)
        self.assertIsNotNone(read(self.db, 1))
        self.assertEqual(rows(self.db), [(0, 7000, "interrupted", 7000)])
        self.tick(19000, EMPTY)
        self.assertIsNone(read(self.db, 1))
        print("helper alone 11000 ms", rows(self.db))

    def test_hide_stop_and_fence(self):
        shell = Shell()
        self.through(5)
        self.assertTrue(shell.finish(shell.request("hide"), saved=True))
        self.through(11, 6)
        self.assertEqual(rows(self.db), [(0, 10000, None, 10000)])
        self.assertTrue(shell.finish(shell.request("quit"), saved=True, stop=self.w.stop_all))
        self.tick(12000, who=self.o, owner="gone")
        self.ticket = read(self.db, 1)
        self.through(20, 13, who=self.o, owner="gone")
        self.assertEqual(rows(self.db), [(0, 11000, "manager_closed", 11000)])
        print("hidden through 11s, quit, second observer", rows(self.db))
        self.ticket = self.o.select(self.ticket, A, lambda: F)
        self.through(27, 21, who=self.o)
        self.tick(28000, EMPTY, self.o)
        self.assertEqual(rows(self.db)[1], (21000, 27000, "job_empty", 6000))

    def test_crash_recovery(self):
        self.through(2)
        self.w.db.close()
        self.tick(30000, LOST, self.o, "gone")
        self.through(37, 31, frame=LOST, who=self.o)
        self.o.db.close()
        third = Manager(self.connection(), (33, 330))
        self.tick(80000, LOST, third, "gone")
        self.through(85, 81, frame=LOST, who=third)
        successor = replace(LOST, live=(B,), gone=(A,))
        self.tick(86000, successor, third)
        self.assertEqual(
            rows(self.db),
            [
                (0, 0, "interrupted", 0),
                (30000, 35000, "interrupted", 5000),
                (80000, 85000, "interrupted", 5000),
            ],
        )
        self.assertIsNotNone(read(self.db, 1))
        print("double crash, no Job name, successor rejected", rows(self.db))

    def test_no_steal_or_switch_by_old_ticket(self):
        self.through(6)
        self.tick(7000, LOST, self.o, "unknown")
        self.assertEqual(rows(self.db), [(0, 5000, None, 5000)])
        stale = self.ticket
        self.ticket = self.o.select(stale, B, lambda: F)
        with self.assertRaises(Stale):
            self.o.select(stale, A, lambda: F)
        self.assertFalse(self.w.release(stale, lambda: replace(EMPTY, job="missing")))
        self.w.poll(stale, lambda row: (EMPTY, sample(9000), None))
        self.through(16, 10, who=self.o)
        self.assertFalse(self.o.release(self.ticket, lambda: LOST))
        self.assertFalse(self.o.release(self.ticket, lambda: replace(LOST, live=(), gone=(A,))))
        self.assertTrue(self.o.release(self.ticket, lambda: replace(EMPTY, job="missing")))
        self.assertEqual(
            rows(self.db), [(0, 5000, "interrupted", 5000), (10000, 15000, "user_confirmed", 5000)]
        )

    def test_invalid_pin(self):
        for f in (LOST, replace(F, members=(A,)), replace(F, scope=replace(S, config="changed"))):
            with self.assertRaises(Stale):
                self.o.select(self.ticket, B, lambda f=f: f)
        self.assertEqual(read(self.db, 1), self.ticket)
        self.assertEqual(rows(self.db), [])

    def test_discontinuity(self):
        self.through(1)
        for clock in (
            Clock(2000, 2000, 1000),
            Clock(3000, 3000, 2000),
            Clock(8000, 4000, 3000),
            Clock(9000, 5000, 4000),
            Clock(12000, 8000, 7000),
            Clock(13000, 9000, 8000),
        ):
            self.w.poll(self.ticket, lambda row, clock=clock: (F, clock, None))
        self.tick(14000, EMPTY)
        spans = self.db.execute(
            "SELECT start_utc_ms, credited_ms FROM play_spans WHERE session_id!='legacy' ORDER BY sequence"
        ).fetchall()
        self.assertEqual(spans, [(0, 1000), (2000, 1000), (8000, 1000), (12000, 1000)])
        print("span start and absolute ms after sleep, wall jump and gap", spans)

    def test_racing_claims(self):
        barrier = Barrier(2)

        def race(pid):
            db = connect(self.path)
            try:
                m = Manager(db, pid)
                barrier.wait(timeout=5)
                return m.poll(self.ticket, lambda row: (F, sample(0), None))
            finally:
                db.close()

        with ThreadPoolExecutor(2) as pool:
            self.assertCountEqual(pool.map(race, [M1, M2]), ["claimed", "observing"])
        self.assertEqual(rows(self.db), [(0, 0, None, 0)])
        print("independent connections racing, open rows", len(rows(self.db)))
