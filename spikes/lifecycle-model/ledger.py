"""Research protocol, only for disposable W1 fixture copies. Times are integer ms."""

import sqlite3
from contextlib import contextmanager
from dataclasses import dataclass
from uuid import uuid4

from model import Binding, Clock, Process, Scope, choose, eligible, interval, releasable


class Stale(Exception):
    pass


def connect(path):
    db = sqlite3.connect(path, isolation_level=None)
    db.execute("PRAGMA foreign_keys=ON")
    return db


def initialize(db):
    # Extra objects make this copy intentionally incompatible with the v8 exporter.
    with immediate(db):
        if db.execute("""SELECT EXISTS(SELECT 1 FROM launches)
                          OR EXISTS(SELECT 1 FROM play_sessions WHERE closed_at_utc_ms IS NULL)""").fetchone()[
            0
        ]:
            raise Stale("occupied legacy fixture")
        db.execute("""
        CREATE TABLE control (
            token TEXT PRIMARY KEY REFERENCES launches(token) ON DELETE CASCADE,
            generation TEXT NOT NULL, user TEXT NOT NULL, boot TEXT NOT NULL,
            config TEXT NOT NULL, policy INTEGER NOT NULL,
            floor_ms INTEGER NOT NULL DEFAULT 0, epoch INTEGER NOT NULL DEFAULT 0, stopped INTEGER NOT NULL DEFAULT 0 CHECK(stopped IN (0,1))
        ) STRICT;
        """)
        db.execute("""
        CREATE TABLE pin (
            token TEXT PRIMARY KEY REFERENCES control(token) ON DELETE CASCADE,
            pid INTEGER NOT NULL, created INTEGER NOT NULL, image TEXT NOT NULL,
            source TEXT NOT NULL CHECK(source IN ('manual','direct')),
            UNIQUE(pid,created)
        ) STRICT;
        """)


@dataclass(frozen=True)
class Ticket:
    scope: Scope
    phase: str
    root: tuple
    starter: tuple
    epoch: int
    stopped: bool
    pin: Binding | None

    def matches(self, frame):
        p = frame.root
        return (
            frame.scope == self.scope
            and frame.phase == self.phase
            and (frame.starter_gone is None or self.starter == frame.starter_gone)
            and (self.root == ((p.pid, p.created) if p else (0, 0)))
        )


def read(db, work):
    row = db.execute(
        """SELECT l.token,phase,root_pid,root_created,owner_pid,owner_created,
                         generation,user,boot,config,policy,epoch,stopped,pid,created,image,source
                         FROM launches l JOIN control USING(token) LEFT JOIN pin USING(token)
                         WHERE l.work_id=?""",
        (work,),
    ).fetchone()
    if row:
        s = Scope(row[6], work, row[0], *row[7:11])
        pin = Binding(s, Process(*row[13:16]), row[16]) if row[13] else None
        return Ticket(s, row[1], row[2:4], row[4:6], row[11], bool(row[12]), pin)


@contextmanager
def immediate(db):
    db.execute("BEGIN IMMEDIATE")
    try:
        yield
        db.commit()
    except BaseException:
        db.rollback()
        raise


def start(db, f):
    """Seed a synthetic launch at a specified phase. No actual CreateProcess."""
    s = f.scope
    with immediate(db):
        db.execute(
            "INSERT INTO launches VALUES(?,?,?,31,310,?,?)",
            (s.work, s.token, f.phase, f.root.pid if f.root else 0, f.root.created if f.root else 0),
        )
        db.execute(
            "INSERT INTO control VALUES(?,?,?,?,?,?,0,0,0)",
            (s.token, s.generation, s.user, s.boot, s.config, s.policy),
        )
        return read(db, s.work)


@dataclass
class Timer:
    sid: str
    last: Clock
    start: Clock
    rev: int = 0
    seq: int = 1
    credit: int = 0
    saved: int = 0


class Manager:
    """Each manager serializes calls locally. DB arbitrates between independent managers."""

    def __init__(self, db, identity, *, checkpoint_ms=5000):
        # Independently driven synthetic scheduler time, in the same boot domain as uptime.
        self.control_ms = 0
        self.checkpoint_ms = checkpoint_ms
        self.db = db
        self.identity = identity
        self.pending = {}
        self.wait = {}
        self.closed = False

    def admit(self, frame):
        if self.closed:
            raise Stale
        return start(self.db, frame)

    def current(self, t):
        return not self.closed and read(self.db, t.scope.work) == t

    def select(self, t, target, observe, *, preference=None):
        # A manual selection or explicit resume must revalidate membership under lock.
        with immediate(self.db):
            if not self.current(t):
                raise Stale
            if preference:
                frame, digest = observe()
                pin = choose(frame, preference, digest)
                if t.epoch or t.stopped or t.pin or not pin or pin.target != target:
                    raise Stale
            else:
                frame = observe()
                pin = Binding(t.scope, target, "manual")
            if not t.matches(frame) or frame.job != "active" or not eligible(frame, pin):
                raise Stale
            token = t.scope.token
            self.finish(token, "interrupted")
            self.db.execute("DELETE FROM pin WHERE token=?", (token,))
            self.db.execute(
                "INSERT INTO pin VALUES(?,?,?,?,?)",
                (token, target.pid, target.created, target.image, pin.source),
            )
            self.db.execute(
                "UPDATE control SET epoch=epoch+1, stopped=0, floor_ms=max(floor_ms,?) WHERE token=?",
                (self.control_ms, token),
            )
            return read(self.db, t.scope.work)

    def save(self, token, timer):
        if timer.credit <= timer.saved:
            return
        changed = self.db.execute(
            """UPDATE play_sessions SET revision=revision+1,
            last_confirmed_at_utc_ms=? WHERE launch_token=? AND id=? AND owner_pid=?
            AND owner_created=? AND revision=? AND closed_at_utc_ms IS NULL""",
            (timer.last.utc, token, timer.sid, *self.identity, timer.rev),
        )
        if changed.rowcount != 1:
            raise Stale
        written = self.db.execute(
            """INSERT INTO play_spans VALUES(?,?,?,?)
            ON CONFLICT(session_id,sequence) DO UPDATE SET credited_ms=excluded.credited_ms
            WHERE start_utc_ms=excluded.start_utc_ms AND credited_ms<excluded.credited_ms""",
            (timer.sid, timer.seq, timer.start.utc, timer.credit),
        )
        if written.rowcount != 1:
            raise Stale
        self.db.execute(
            "UPDATE control SET floor_ms=max(floor_ms,?) WHERE token=?", (timer.last.uptime, token)
        )
        timer.rev += 1
        timer.saved = timer.credit

    def finish(self, token, reason, *, flush=False):
        timer = self.pending.pop(token, None)
        if (
            flush
            and timer
            and self.db.execute(
                """SELECT 1 FROM play_sessions WHERE launch_token=? AND id=? AND owner_pid=?
                   AND owner_created=? AND closed_at_utc_ms IS NULL""",
                (token, timer.sid, *self.identity),
            ).fetchone()
        ):
            self.save(token, timer)
        self.db.execute(
            """UPDATE play_sessions SET closed_at_utc_ms=last_confirmed_at_utc_ms,
                        end_reason=? WHERE launch_token=? AND closed_at_utc_ms IS NULL""",
            (reason, token),
        )
        self.wait.pop(token, None)

    def stop_all(self):
        if self.closed:
            return True
        # Linearization point is the transaction, including in-flight reservations.
        try:
            with immediate(self.db):
                for (token,) in self.db.execute("SELECT token FROM control").fetchall():
                    self.finish(token, "manager_closed", flush=True)
                self.db.execute("UPDATE control SET stopped=1, epoch=epoch+1 WHERE stopped=0")
            self.closed = True
            return True
        except (Stale, sqlite3.Error):
            self.pending.clear()
            return False

    def release(self, t, observe, restarted=False):
        with immediate(self.db):
            if not self.current(t):
                return False
            f = observe()
            if not t.matches(f) or not releasable(f, t.pin, manual=True, restarted=restarted):
                return False
            if f.job == "empty" and f.root:  # route trusted zero through the writer protocol
                return False
            self.finish(t.scope.token, "user_confirmed")
            self.db.execute("DELETE FROM launches WHERE token=?", (t.scope.token,))
            return True

    def poll(self, t, observe):
        try:
            with immediate(self.db):
                if not self.current(t):
                    return "stale"
                return self._step(t, observe)
        except (sqlite3.Error, Stale):
            # Never replay the old tail after a failure, even if COMMIT took effect.
            self.pending.pop(t.scope.token, None)
            raise

    def _step(self, t, observe):
        token = t.scope.token
        row = self.db.execute(
            """SELECT id,owner_pid,owner_created FROM play_sessions
                              WHERE launch_token=? AND closed_at_utc_ms IS NULL""",
            (token,),
        ).fetchone()
        # A death observation is scoped to the row just read, never a global boolean.
        f, now, dead = observe(row)
        timer = self.pending.get(token)
        mine = row and row[1:] == self.identity
        if timer and (not mine or timer.sid != row[0]):
            self.pending.pop(token)
            timer = None
        if (mine and not timer) or (row and not mine and dead == row):
            self.finish(token, "interrupted")
            row = mine = None

        if t.matches(f) and releasable(f, t.pin):
            reason = "job_empty"
            if row and not mine:
                # Give a live/unknown writer one bounded chance, without holding the DB lock.
                sid, since = self.wait.setdefault(token, (row[0], self.control_ms))
                if sid != row[0]:
                    self.wait[token] = row[0], self.control_ms
                    return "defer"
                if self.control_ms - since < 1500:
                    return "defer"
                reason = "interrupted"
            self.finish(token, reason, flush=bool(mine))
            self.db.execute("DELETE FROM launches WHERE token=?", (token,))
            return "released"

        self.wait.pop(token, None)
        if t.stopped or not now or not t.matches(f) or not eligible(f, t.pin):
            if mine:
                self.finish(token, "interrupted", flush=True)
            return "paused"
        if row and not mine:
            return "observing"
        if not row:
            floor = self.db.execute("SELECT floor_ms FROM control WHERE token=?", (token,)).fetchone()[0]
            if now.uptime < max(floor, self.control_ms):
                return "old-baseline"
            sid = uuid4().hex
            self.db.execute(
                """INSERT INTO play_sessions(id,work_id,launch_token,owner_pid,
                            owner_created,started_at_utc_ms,last_confirmed_at_utc_ms)
                            VALUES(?,?,?,?,?,?,?)""",
                (sid, t.scope.work, token, *self.identity, now.utc, now.utc),
            )
            self.pending[token] = Timer(sid, now, now)
            return "claimed"

        if now.uptime <= timer.last.uptime:
            return "duplicate"
        if now.utc < timer.last.utc:
            self.finish(token, "interrupted", flush=True)
            return "rewind"
        delta = interval(timer.last, now)
        if not delta:
            self.save(token, timer)
            self.pending[token] = Timer(timer.sid, now, now, timer.rev, timer.seq + 1)
            return "break"
        timer.credit += delta
        timer.last = now
        if timer.credit - timer.saved >= self.checkpoint_ms:
            self.save(token, timer)
        return "sampled"
