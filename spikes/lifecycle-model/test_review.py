"""Independent review cases and archive invariants."""

import unittest
from dataclasses import replace
from pathlib import Path
from tempfile import TemporaryDirectory

import test_ledger as cases
from ledger import Manager, Stale, connect, initialize, read, start
from model import Clock, sample
from test_ledger import EMPTY, M1, dbcopy, rows
from test_model import A, B, F, S


class Review(unittest.TestCase):
    setUp = cases.Ledger.setUp
    connection = cases.Ledger.connection
    tick = cases.Ledger.tick
    through = cases.Ledger.through

    def test_stale_death(self):
        self.through(6)
        first = self.db.execute(
            "SELECT id,owner_pid,owner_created FROM play_sessions WHERE end_reason IS NULL"
        ).fetchone()
        self.tick(10000, F, self.o, "gone")
        third = Manager(self.connection(), (33, 330))
        self.assertEqual(third.poll(self.ticket, lambda row: (F, sample(11000), first)), "observing")
        self.through(15, 11, who=self.o)
        self.assertEqual(rows(self.db), [(0, 5000, "interrupted", 5000), (10000, 15000, None, 5000)])
        print("late death notice for previous SID rejected", rows(self.db))

    def test_repeated_uptime(self):
        for ms in (0, 1000, 2000, 1000, 2000):
            self.tick(ms)
        self.tick(3000, EMPTY)
        self.assertEqual(rows(self.db), [(0, 2000, "job_empty", 2000)])
        print("replayed tick pair", rows(self.db))

    def test_utc_rewind(self):
        for x in (sample(10000), sample(11000), Clock(5000, 12000, 12000), Clock(6000, 13000, 13000)):
            self.w.poll(self.ticket, lambda row, x=x: (F, x, None))
        self.tick(14000, EMPTY)
        self.assertEqual(
            rows(self.db), [(10000, 11000, "interrupted", 1000), (6000, 6000, "job_empty", 0)]
        )
        print("UTC rewind splits session and drops discontinuity", rows(self.db))

    def test_late_local_start(self):
        self.assertTrue(self.w.stop_all())
        f = replace(F, scope=replace(S, work=2, token="c" * 32), root=B)
        with self.assertRaises(Stale):
            self.w.admit(f)
        self.assertIsNone(read(self.db, 2))
        self.assertEqual(self.w.poll(self.ticket, lambda row: (F, sample(0), None)), "stale")
        self.assertFalse(self.o.admit(f).stopped)  # different instance, later launch

    def test_clock_missing_and_fresh_restart(self):
        self.through(2)
        self.w.poll(self.ticket, lambda row: (F, None, None))
        self.through(9, 4)
        self.tick(10000, EMPTY)
        self.assertEqual(
            rows(self.db), [(0, 2000, "interrupted", 2000), (4000, 9000, "job_empty", 5000)]
        )

    def test_no_eligibility_without_role(self):
        f = replace(F, scope=replace(S, work=2, token="e" * 32), root=B)
        unbound = self.o.admit(f)
        self.assertEqual(self.o.poll(unbound, lambda row: (f, sample(0), None)), "paused")
        self.assertEqual(rows(self.db), [])
        self.assertIsNotNone(read(self.db, 2))

    def test_late_checkpoint_after_quit(self):
        self.through(9)
        self.assertTrue(self.o.stop_all())
        self.tick(10000)
        self.assertEqual(rows(self.db), [(0, 5000, "manager_closed", 5000)])
        self.assertTrue(read(self.db, 1).stopped)


class History(unittest.TestCase):
    def test_original_rows_and_idle(self):
        for v in (7, 8):
            for eol in ("lf", "crlf"):
                with self.subTest(v=v, eol=eol), TemporaryDirectory() as folder:
                    path = Path(folder) / "history.sqlite"
                    dbcopy(path, v, eol)
                    db = connect(path)
                    try:
                        self.check_copy(db, v)
                    finally:
                        db.close()
        print("v7/v8 LF/CRLF copies: original rows unchanged, idle only after release; no ZIP migration")

    def check_copy(self, db, v):
        idle = """SELECT NOT (EXISTS(SELECT 1 FROM launches)
                    OR EXISTS(SELECT 1 FROM play_sessions WHERE closed_at_utc_ms IS NULL))"""

        def history():
            tables = ["works", "launch_configs"] + (["manual_play_records"] if v == 8 else [])
            original = [db.execute(f"SELECT * FROM {name} ORDER BY rowid").fetchall() for name in tables]
            return original + [
                db.execute("SELECT * FROM play_sessions WHERE id='legacy'").fetchall(),
                db.execute("SELECT * FROM play_spans WHERE session_id='legacy'").fetchall(),
            ]

        before = history()
        self.assertTrue(before[-1] and before[-2])
        self.assertEqual(db.execute("PRAGMA user_version").fetchone(), (v,))
        initialize(db)
        m = Manager(db, M1)
        ticket = m.select(start(db, F), A, lambda: F)
        for i in range(7):
            m.poll(ticket, lambda row, i=i: (F, sample(i * 1000), None))
        self.assertEqual(db.execute(idle).fetchone(), (0,))
        m.stop_all()
        self.assertEqual(db.execute(idle).fetchone(), (0,))
        watcher = Manager(db, (40, 400))
        watcher.poll(read(db, 1), lambda row: (EMPTY, sample(7000), None))
        self.assertEqual(db.execute(idle).fetchone(), (1,))
        self.assertEqual(rows(db), [(0, 6000, "manager_closed", 6000)])
        self.assertEqual(db.execute("SELECT * FROM pin").fetchall(), [])
        self.assertEqual(db.execute("SELECT * FROM control").fetchall(), [])
        self.assertEqual(db.execute("PRAGMA foreign_key_check").fetchall(), [])
        self.assertEqual(db.execute("PRAGMA integrity_check").fetchall(), [("ok",)])
        self.assertEqual(history(), before)


class Handoff(unittest.TestCase):
    setUp = cases.Ledger.setUp
    connection = cases.Ledger.connection
    tick = cases.Ledger.tick
    through = cases.Ledger.through

    def test_takeover_clock_before_durable_floor(self):
        self.through(6)
        self.tick(2000, F, self.o, "gone")
        self.through(7, 3, who=self.o)
        self.tick(8000, EMPTY, self.o)
        self.assertEqual(
            rows(self.db), [(0, 5000, "interrupted", 5000), (5000, 7000, "job_empty", 2000)]
        )
        print("late takeover clock and replay to 7000", rows(self.db))

    def test_occupied_legacy_library(self):
        with TemporaryDirectory() as folder:
            path = Path(folder) / "upgrade.sqlite"
            dbcopy(path)
            db = connect(path)
            try:
                db.execute("INSERT INTO launches VALUES(1,?,'running',31,310,11,10001)", (S.token,))
                with self.assertRaises(Stale):
                    initialize(db)
                self.assertEqual(db.execute("SELECT token FROM launches").fetchall(), [(S.token,)])
                self.assertEqual(
                    db.execute("SELECT name FROM sqlite_schema WHERE name='control'").fetchall(), []
                )
            finally:
                db.close()

    def test_pre_activation(self):
        f = replace(
            F,
            scope=replace(S, work=2, token="e" * 32),
            phase="starting",
            root=None,
            job="missing",
            members=(),
            live=(),
        )
        t = self.o.admit(f)
        self.assertFalse(self.o.release(t, lambda: replace(f, starter_gone=(88, 880)), restarted=True))
        self.assertFalse(self.o.release(t, lambda: replace(f, starter_gone=t.starter)))
        self.assertTrue(self.o.release(t, lambda: replace(f, starter_gone=t.starter), restarted=True))

    def test_stopped_when_start_pending(self):
        f = replace(F, scope=replace(S, work=2, token="c" * 32), phase="assigned", root=B)
        self.o.admit(f)
        self.assertTrue(self.w.stop_all())
        self.db.execute("UPDATE launches SET phase='running' WHERE work_id=2")
        t = read(self.db, 2)
        self.assertTrue(t.stopped)
        self.assertEqual(
            self.o.poll(t, lambda row: (replace(f, phase="running"), sample(0), None)), "paused"
        )
        self.assertEqual(rows(self.db), [])

    def test_opt_in_direct_once(self):
        from model import Preference

        new = replace(A, created=A.created + 1, pid=A.pid + 100)
        f = replace(F, scope=replace(S, work=2, token="f" * 32), root=new, members=(new,), live=(new,))
        p = Preference(S.generation, 2, S.user, S.config, S.policy, A.image, "hash")
        t = self.o.admit(f)
        with self.assertRaises(Stale):
            self.o.select(t, new, lambda: (f, "updated"), preference=p)
        t = self.o.select(t, new, lambda: (f, "hash"), preference=p)
        self.assertEqual(t.pin.source, "direct")
        self.assertEqual(self.o.poll(t, lambda row: (f, sample(0), None)), "claimed")
        self.assertTrue(self.w.stop_all())
        with self.assertRaises(Stale):
            self.o.select(read(self.db, 2), new, lambda: (f, "hash"), preference=p)

    def test_per_sample_cost(self):
        # Fixed positive observations 0..7150 ms. Compare revision counts, not physical IO.
        result = []
        for cadence in (5000, 650):
            with TemporaryDirectory() as folder:
                path = Path(folder) / "cadence.sqlite"
                dbcopy(path)
                db = connect(path)
                try:
                    initialize(db)
                    w = Manager(db, M1, checkpoint_ms=cadence)
                    t = w.select(w.admit(F), A, lambda: F)
                    for ms in range(0, 7151, 650):
                        w.poll(t, lambda row, ms=ms: (F, sample(ms), None))
                finally:
                    db.close()  # no final flush
                observer = connect(path)
                try:
                    result.append(
                        observer.execute("""SELECT revision,credited_ms FROM play_sessions
                         JOIN play_spans ON session_id=id WHERE end_reason IS NULL""").fetchone()
                    )
                finally:
                    observer.close()
        self.assertEqual(result, [(1, 5200), (11, 7150)])
        print("crash through 7150ms, revisions and saved ms [5s, each sample]", result)

    def test_grace_independent_of_play_clock(self):
        self.through(7)
        self.o.control_ms = 8000
        self.assertEqual(self.o.poll(self.ticket, lambda row: (EMPTY, None, None)), "defer")
        self.o.control_ms = 8200
        self.assertEqual(self.o.poll(self.ticket, lambda row: (EMPTY, sample(7000), None)), "defer")
        self.tick(8500, EMPTY)
        self.assertEqual(rows(self.db), [(0, 7000, "job_empty", 7000)])

    def test_no_pre_resume_credit(self):
        self.through(7)
        self.w.stop_all()
        self.o.control_ms = 30000
        self.ticket = self.o.select(read(self.db, 1), A, lambda: F)
        self.through(9, 7, who=self.o)
        self.through(32, 30, who=self.o)
        self.tick(33000, EMPTY, self.o)
        self.assertEqual(
            rows(self.db), [(0, 7000, "manager_closed", 7000), (30000, 32000, "job_empty", 2000)]
        )
        print("explicit resume at 30000 rejects cached samples", rows(self.db))

    def test_writer_during_initialization(self):
        import sqlite3

        with TemporaryDirectory() as folder:
            path = Path(folder) / "race.sqlite"
            dbcopy(path)
            db, legacy = connect(path), connect(path)
            results = []
            try:
                legacy.execute("PRAGMA busy_timeout=0")

                def insert(stmt):
                    if "CREATE TABLE control" in stmt:
                        try:
                            legacy.execute(
                                "INSERT INTO launches VALUES(1,?,'running',31,310,11,10001)", (S.token,)
                            )
                            results.append("inserted")
                        except sqlite3.OperationalError as exc:
                            results.append(exc.sqlite_errorcode)

                db.set_trace_callback(insert)
                initialize(db)
                self.assertEqual(results, [sqlite3.SQLITE_BUSY])
                self.assertEqual(db.execute("SELECT count(*) FROM launches").fetchone(), (0,))
            finally:
                db.close()
                legacy.close()
