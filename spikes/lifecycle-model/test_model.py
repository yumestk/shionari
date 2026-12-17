"""Policy controls, using the same observation stream for opposite roles."""

import unittest
from dataclasses import replace
from itertools import pairwise, product

from model import (
    Binding,
    Clock,
    Frame,
    Preference,
    Process,
    Scope,
    Shell,
    choose,
    eligible,
    interval,
    releasable,
    sample,
)

A = Process(11, 10001, "relay.exe")
B = Process(12, 10002, "relay.exe")
S = Scope("gen1", 1, "a" * 32, "user1/session1", "boot1", "config1", 1)
F = Frame(S, "running", "active", A, (A, B), (A, B))
PIN = Binding(S, A, "manual")


class Policy(unittest.TestCase):
    def test_relay(self):
        # A lives through t=7, B starts at 7 and lives through 14.
        # A visible at 0/1 and 6/7, B at 7/8 and 13/14.
        frames = [
            replace(F, members=tuple(x for x, ok in [(A, t <= 7), (B, t >= 7)] if ok)) for t in range(15)
        ]

        def measure(select):
            yes = [select(t, frame) for t, frame in enumerate(frames)]
            return sum(1000 for a, b in pairwise(yes) if a and b)

        totals = [
            measure(lambda t, f: bool(f.members)),
            measure(lambda t, f: A in f.members),
            measure(lambda t, f: t in {0, 1, 6, 7, 8, 13, 14}),
        ]
        for target in (A, B, None):
            pin = Binding(S, target, "manual") if target else None
            totals.append(measure(lambda t, f, pin=pin: eligible(f, pin)))
        self.assertEqual(totals, [14000, 7000, 4000, 7000, 7000, 0])
        self.assertFalse(eligible(frames[0], Binding(S, B, "manual")))
        self.assertFalse(eligible(frames[-1], PIN))
        print("relay ms [whole,root,visible,confirmed A,confirmed B,unknown]", totals)

    def test_authority_and_preference(self):
        pref = Preference(S.generation, S.work, S.user, S.config, S.policy, A.image, "hash1")
        self.assertIsNone(choose(F, pref, "hash1"))  # same image, two members
        new = replace(A, created=A.created + 1)
        n = replace(F, scope=replace(S, token="b" * 32), root=new, members=(new,), live=(new,))
        self.assertEqual(choose(n, pref, "hash1"), Binding(n.scope, new, "direct"))
        self.assertFalse(eligible(n, PIN))
        self.assertIsNone(choose(n, pref, "hash2"))
        self.assertIsNone(choose(replace(n, job="missing"), pref, "hash1"))
        self.assertIsNone(choose(replace(n, members=()), pref, "hash1"))
        for field, value in [
            ("generation", "g2"),
            ("work", 2),
            ("user", "u2"),
            ("config", "c2"),
            ("policy", 2),
        ]:
            other = replace(n, scope=replace(n.scope, **{field: value}))
            self.assertIsNone(choose(other, pref, "hash1"))
        # Hard limit: an unchanged binary can choose a different role at runtime.
        self.assertTrue(eligible(n, choose(n, pref, "hash1")))
        print("role inversion with identical direct-root input: wrong role would still qualify")

    def test_missing_is_not_denied_or_zero(self):
        lost = replace(F, job="missing", members=())
        self.assertTrue(eligible(lost, PIN))
        for f in (
            replace(lost, scope=replace(S, boot="boot2")),
            replace(lost, scope=replace(S, boot="")),
            replace(lost, scope=replace(S, token="c" * 32)),
            replace(lost, live=(B,)),
            replace(lost, live=(replace(A, created=10000),)),
            replace(lost, live=(replace(A, image="other"),)),
            replace(F, job="denied"),
            replace(F, job="empty"),
            replace(F, members=(B,)),
        ):
            self.assertFalse(eligible(f, PIN))
        self.assertFalse(
            eligible(replace(lost, scope=replace(S, boot="")), replace(PIN, scope=replace(S, boot="")))
        )
        for phase in ("starting", "assigned", "blocked"):
            self.assertFalse(eligible(replace(F, phase=phase), PIN))

    def test_release_requires_separate_proof(self):
        child = Binding(S, B, "manual")
        empty = replace(F, job="empty", members=(), live=(), gone=(A, B))
        self.assertTrue(releasable(empty, child))
        lost = replace(empty, job="missing")
        self.assertFalse(releasable(lost, child))
        self.assertTrue(releasable(lost, child, manual=True))
        for f in (
            replace(lost, live=(B,)),
            replace(lost, live=(A,)),
            replace(lost, gone=(A,)),
            replace(lost, job="denied"),
            replace(empty, live=(B,)),
            F,
        ):
            self.assertFalse(releasable(f, child, manual=True))
        pre = replace(empty, phase="starting", root=None)
        self.assertFalse(releasable(pre, None, manual=True, restarted=True))
        self.assertFalse(releasable(replace(pre, starter_gone=(31, 310)), None, manual=True))
        self.assertTrue(
            releasable(replace(pre, starter_gone=(31, 310)), None, manual=True, restarted=True)
        )

    def test_clock_edges(self):
        for wall, up, awake, expected in [
            (2000, 2000, 2000, 2000),
            (2001, 2001, 2001, 0),
            (1000, 1000, 995, 995),
            (1000, 1000, 994, 0),
            (1150, 1000, 1000, 1000),
            (1151, 1000, 1000, 0),
            (-1, 1000, 1000, 0),
            (1, -1, 1, 0),
            (0, 0, 4, 0),
            (1000, 1000, 1005, 1000),
        ]:
            self.assertEqual(interval(sample(0), Clock(wall, up, awake)), expected)

    def test_close_does_not_grant_quit(self):
        shell = Shell()
        first = shell.request("hide")
        self.assertTrue(shell.finish(first, saved=True))
        self.assertEqual(shell.state, "hidden")
        shell.show()
        second = shell.request("hide")
        self.assertFalse(shell.finish(first, saved=True))
        self.assertFalse(shell.finish(second, saved=False))
        self.assertEqual(shell.state, "visible")
        hide = shell.request("hide")
        quit_id = shell.request("quit")
        self.assertFalse(shell.finish(hide, saved=True))
        self.assertFalse(shell.finish(quit_id, saved=True, busy=True))
        self.assertEqual(shell.state, "visible")
        self.assertTrue(shell.finish(shell.request("quit"), saved=True, stop=lambda: True))
        self.assertEqual(shell.state, "stopped")
        self.assertFalse(shell.finish(quit_id, saved=True))

    def test_exhaustive_short_traces(self):
        # Oracle counts edges in the event labels, independent of eligibility code.
        labels = {
            "A": F,
            "H": replace(F, job="missing", members=()),
            "B": replace(F, members=(B,), live=(B,)),
            "?": replace(F, job="denied"),
            "X": replace(F, scope=replace(S, token="x" * 32)),
        }
        for n, trace in enumerate(product(labels, repeat=6), 1):
            actual = 0
            last = None
            for t, e in enumerate(trace):
                now = sample(t * 650) if eligible(labels[e], PIN) else None
                actual += interval(last, now)
                last = now
            expected = 650 * sum(a in "AH" and b in "AH" for a, b in pairwise(trace))
            self.assertEqual(actual, expected, trace)
        print("bounded observation streams length=6 checked", n)
