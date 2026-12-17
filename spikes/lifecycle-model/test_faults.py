"""Faults and challenges. The observer connection never reads pending timers."""

import sqlite3
import unittest
from dataclasses import replace
from itertools import permutations
from pathlib import Path
from tempfile import TemporaryDirectory

import test_ledger as cases
from ledger import Manager, Stale, connect, initialize, read, start
from model import Shell, sample
from test_ledger import EMPTY, M1, M2, dbcopy, rows
from test_model import A, B, F, S


class Uncertain(sqlite3.Connection):
    fail = False

    def commit(self):
        super().commit()
        if self.fail:
            self.fail = False
            raise sqlite3.OperationalError("lost commit acknowledgement")


class Faults(unittest.TestCase):
    setUp = cases.Ledger.setUp
    connection = cases.Ledger.connection
    tick = cases.Ledger.tick
    through = cases.Ledger.through

    def test_rebind_cannot_block_quit(self):
        self.through(7)
        new = self.o.select(self.ticket, B, lambda: F)
        self.o.poll(new, lambda row: (F, sample(8000), None))
        self.assertTrue(self.w.stop_all())
        self.assertTrue(read(self.db, 1).stopped)
        self.assertEqual(
            rows(self.db), [(0, 5000, "interrupted", 5000), (8000, 8000, "manager_closed", 0)]
        )

    def test_failed_stop_leaves_window_and_permissions(self):
        self.through(7)
        self.db.execute("""CREATE TRIGGER reject_stop BEFORE UPDATE ON control
                         BEGIN SELECT RAISE(ABORT,'fail stop'); END""")
        shell = Shell()
        self.assertFalse(shell.finish(shell.request("quit"), saved=True, stop=self.w.stop_all))
        self.assertEqual(shell.state, "visible")
        self.assertEqual(read(self.db, 1), self.ticket)
        self.assertEqual(rows(self.db), [(0, 5000, None, 5000)])
        self.db.execute("DROP TRIGGER reject_stop")
        self.assertTrue(shell.finish(shell.request("quit"), saved=True, stop=self.w.stop_all))
        self.assertEqual(rows(self.db), [(0, 5000, "manager_closed", 5000)])

    def test_unacknowledged_commit(self):
        db = sqlite3.connect(self.path, isolation_level=None, factory=Uncertain)
        self.addCleanup(db.close)
        db.execute("PRAGMA foreign_keys=ON")
        self.w = Manager(db, M1)
        self.through(4)
        db.fail = True
        with self.assertRaisesRegex(sqlite3.OperationalError, "lost commit"):
            self.tick(5000)
        self.assertEqual(rows(self.db), [(0, 5000, None, 5000)])
        self.through(11, 6)
        self.tick(12000, EMPTY)
        self.assertEqual(
            rows(self.db), [(0, 5000, "interrupted", 5000), (6000, 11000, "job_empty", 5000)]
        )
        print("committed but acknowledgement lost", rows(self.db))

    def test_atomic_release_rollback(self):
        self.through(7)
        self.db.execute("""CREATE TRIGGER reject_delete BEFORE DELETE ON launches
                         BEGIN SELECT RAISE(ABORT,'fail delete'); END""")
        with self.assertRaisesRegex(sqlite3.IntegrityError, "fail delete"):
            self.tick(8000, EMPTY)
        self.assertEqual(read(self.db, 1), self.ticket)
        self.assertEqual(rows(self.db), [(0, 5000, None, 5000)])
        self.db.execute("DROP TRIGGER reject_delete")
        self.tick(9000, EMPTY)
        self.assertEqual(rows(self.db), [(0, 5000, "interrupted", 5000)])
        self.assertIsNone(read(self.db, 1))
        print("delete aborted after tail update, then retry", rows(self.db))

    def test_failed_checkpoint_and_repeated_cas(self):
        self.through(9)
        self.db.execute("""CREATE TRIGGER reject_span BEFORE UPDATE ON play_spans
                         BEGIN SELECT RAISE(ABORT,'fail span'); END""")
        with self.assertRaisesRegex(sqlite3.IntegrityError, "fail span"):
            self.tick(10000)
        self.db.execute("DROP TRIGGER reject_span")
        self.assertEqual(rows(self.db), [(0, 5000, None, 5000)])
        self.assertEqual(
            self.db.execute("SELECT revision FROM play_sessions WHERE end_reason IS NULL").fetchone(),
            (1,),
        )
        self.through(16, 11)
        self.tick(17000, EMPTY)
        self.assertEqual(
            rows(self.db), [(0, 5000, "interrupted", 5000), (11000, 16000, "job_empty", 5000)]
        )

    def test_duplicate_and_stale_checkpoint(self):
        self.through(4)
        old = replace(self.w.pending[S.token], last=sample(5000), credit=5000)
        self.tick(5000)
        self.tick(5000)
        with self.assertRaises(Stale):
            self.w.save(S.token, old)
        self.tick(6000, EMPTY)
        self.assertEqual(rows(self.db), [(0, 5000, "job_empty", 5000)])
        with self.assertRaises(Stale):
            self.w.save(S.token, old)

    def test_identical_images_different_works_and_legacy_bypass(self):
        other = replace(F, scope=replace(S, work=2, token="b" * 32), root=B)
        two = start(self.db, other)
        with self.assertRaises(sqlite3.IntegrityError):
            self.o.select(two, A, lambda: other)
        self.assertEqual(read(self.db, 2), two)
        two = self.o.select(two, B, lambda: other)
        for i in range(7):
            self.tick(i * 1000)
            self.o.poll(two, lambda row, i=i: (other, sample(i * 1000), None))
        self.assertTrue(self.w.stop_all())
        self.assertTrue(all(read(self.db, i).stopped for i in (1, 2)))
        self.assertEqual(
            rows(self.db), [(0, 6000, "manager_closed", 6000), (0, 5000, "manager_closed", 5000)]
        )
        # Negative control. An already-connected v8-style writer ignores control.stopped.
        self.db.execute(
            """INSERT INTO play_sessions(id,work_id,launch_token,owner_pid,owner_created,
                         started_at_utc_ms,last_confirmed_at_utc_ms) VALUES('old',1,?,90,910,8000,8000)""",
            (S.token,),
        )
        self.assertIsNone(rows(self.db)[-1][2])
        print("negative control: unguarded v8-style INSERT succeeded after global stop")

    def test_relaunch_aba(self):
        self.through(6)
        self.tick(7000, EMPTY)
        new = replace(F, scope=replace(S, token="c" * 32))
        t = start(self.db, new)
        self.assertFalse(self.o.release(self.ticket, lambda: replace(EMPTY, job="missing")))
        self.assertEqual(self.tick(9000, EMPTY), "stale")
        self.assertEqual(read(self.db, 1), t)
        self.assertEqual(rows(self.db), [(0, 6000, "job_empty", 6000)])

    def test_stop_switch_order(self):
        # All actors start with the same ticket. Only the first valid switch can win.
        counts = {5000: 0, 10000: 0}
        for order in permutations("TBSQ"):
            with self.subTest(order=order):
                self.run_order("".join(order), counts)
        self.assertEqual(counts, {5000: 18, 10000: 6})
        print("24 transaction orders, final absolute credits and frequencies", counts)

    def run_order(self, order, counts):
        with TemporaryDirectory() as tmp:
            path = Path(tmp) / "order.sqlite"
            dbcopy(path)
            db, other = connect(path), connect(path)
            try:
                initialize(db)
                a, b = Manager(db, M1), Manager(other, M2)
                t = a.select(start(db, F), A, lambda: F)
                for i in range(10):
                    a.poll(t, lambda row, i=i: (F, sample(i * 1000), None))
                wins = 0
                for action in order:
                    if action == "T":
                        a.poll(t, lambda row: (F, sample(10000), None))
                    elif action == "Q":
                        self.assertTrue(b.stop_all())
                    else:
                        try:
                            b.select(t, B if action == "B" else A, lambda: F)
                            wins += 1
                        except Stale:
                            pass
                self.assertEqual(wins, int(order.index("Q") > min(order.index("B"), order.index("S"))))
                self.assertTrue(read(db, 1).stopped)
                expected = 10000 if order[0] == "T" else 5000
                reason = "manager_closed" if order.replace("T", "")[0] == "Q" else "interrupted"
                self.assertEqual(rows(db), [(0, expected, reason, expected)])
                counts[expected] += 1
            finally:
                db.close()
                other.close()
