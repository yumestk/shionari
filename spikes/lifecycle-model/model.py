"""Portable model. OS facts are supplied by a synthetic observer, never discovered here."""

from dataclasses import dataclass


@dataclass(frozen=True)
class Process:
    pid: int
    created: int
    image: str


@dataclass(frozen=True)
class Scope:
    generation: str
    work: int
    token: str
    user: str
    boot: str
    config: str
    policy: int


@dataclass(frozen=True)
class Frame:
    scope: Scope
    phase: str
    job: str
    root: Process | None
    members: tuple[Process, ...]  # positively verified in the original Job
    live: tuple[Process, ...]  # exact current handles, incl. own image check
    gone: tuple[Process, ...] = ()  # neither live nor gone means unknown
    starter_gone: tuple[int, int] | None = None


@dataclass(frozen=True)
class Binding:
    scope: Scope
    target: Process
    source: str


@dataclass(frozen=True)
class Preference:
    generation: str
    work: int
    user: str
    config: str
    policy: int
    image: str
    digest: str


def eligible(f, pin):
    if (
        pin is None
        or pin.scope != f.scope
        or f.phase != "running"
        or pin.source not in ("direct", "manual")
        or f.root is None
        or pin.target not in f.live
        or pin.target in f.gone
        or (pin.source == "direct" and pin.target != f.root)
    ):
        return False
    if f.job == "active":
        return pin.target in f.members
    return f.job == "missing" and not f.members and bool(f.scope.boot)


def choose(f, preference, digest):
    """Opt-in direct-root candidate. Only a new launch can consume this suggestion."""
    if not preference or not digest or digest != preference.digest or f.job != "active":
        return None
    s = f.scope
    if (s.generation, s.work, s.user, s.config, s.policy) != (
        preference.generation,
        preference.work,
        preference.user,
        preference.config,
        preference.policy,
    ):
        return None
    matches = [p for p in f.members if p.image == preference.image]
    if matches != [f.root]:
        return None
    pin = Binding(s, f.root, "direct")
    return pin if eligible(f, pin) else None


def releasable(f, pin, manual=False, restarted=False):
    if f.phase in ("starting", "assigned") and not f.starter_gone:
        return False
    if f.job not in ("empty", "missing") or f.members or f.live:
        return False
    if pin and pin.scope != f.scope:
        return False
    for p in (f.root, pin.target if pin else None):
        if p and (p not in f.gone or p in f.live):
            return False
    if f.root is None:
        return manual and restarted
    return f.job == "empty" or manual


@dataclass(frozen=True)
class Clock:
    utc: int
    uptime: int
    awake: int


def sample(ms):
    return Clock(ms, ms, ms)


def interval(a, b):
    if not a or not b:
        return 0
    wall, up, awake = b.utc - a.utc, b.uptime - a.uptime, b.awake - a.awake
    if 0 < up <= 2000 and awake > 0 and wall >= 0 and abs(up - awake) <= 5 and abs(wall - up) <= 150:
        return min(up, awake)
    return 0


class Shell:
    """No clock or process state. A quit action needs a successful durable stop first."""

    def __init__(self):
        self.state = "visible"
        self.pending = None
        self.serial = 0

    def request(self, action):
        if self.state == "stopped" or action not in ("hide", "quit"):
            return None
        if self.pending and self.pending[1] == "quit":
            return self.pending[0]
        self.serial += 1
        self.pending = self.serial, action
        return self.serial

    def finish(self, request, *, saved, busy=False, stop=None):
        if not self.pending or self.pending[0] != request:
            return False
        _, action = self.pending
        self.pending = None
        if busy or not saved or (action == "quit" and (not stop or not stop())):
            self.state = "visible"
            return False
        self.state = "hidden" if action == "hide" else "stopped"
        return True

    def show(self):
        if self.state == "hidden":
            self.state = "visible"
