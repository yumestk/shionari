"""Review a *complete* replay offline, without Windows, Go or Shionari."""
from copy import deepcopy
import json
from pathlib import Path
import sys


def check(ok, why):
    if not ok:
        raise ValueError(why)


def key(row):
    if row["case"] == "relay-gap":
        return "held" if row["keep"] else "gone"
    return row.get("policy", row["case"])


def verify(data):
    rows = {key(row): row for row in data}
    check(len(data) == len(rows) == 14, "missing or duplicate case")
    check(len(rows["build"]["sha256"]) == 2, "build")
    for name in ("background", "exit"):
        row = rows[name]
        start, = row["before"]
        end, = row["closed"]
        check(row["game_survived"] and start[:2] == end[:2] and end[3] == "manager_closed"
              and row["pid"] == start[0] and start[4] <= end[4] <= row["leaf_ms"], "window close")
        if name == "background":
            hidden, = row["hidden"]
            check(hidden[:2] == start[:2] and hidden[3] is None and
                  start[4] + 4000 <= hidden[4] <= end[4], "hidden discontinuity")
    for name in ("lost", "pin", "keeper"):
        row = rows[name]
        old, = row["old"]
        closed, *tail = row["final"]
        check(closed == old[:3] + ["interrupted", old[4]], "changed checkpoint")
        check((row["job_error"], row["remaining"]) == ((0, 0) if name == "keeper" else (2, 1)),
              "Job lifetime")
        if name == "lost":
            check(not tail, "unverified recovery")
        else:
            new, = tail
            check(closed[2] < row["restart_lower_bound"] <= new[1], "backfill or overlap")
            check(4000 <= new[4] <= new[2] - new[1] + 150 and
                  new[4] + old[4] <= row["leaf_ms"], "replay or missing credit")
            check(new[3] == ("job_empty" if name == "keeper" else "interrupted"), "wrong reason")
    direct = rows["direct"]
    prior = direct["old"]
    check(len(prior) == 1 and prior[0][4] == 0 and len(direct["attempts"]) == 2, "early crash")
    for attempt in direct["attempts"]:
        history = attempt["ledger"]
        check(len(history) == len(prior) + 1 and history[:-2] == prior[:-1]
              and history[-2] == prior[-1][:3] + ["interrupted", prior[-1][4]], "repeated recovery")
        new = history[-1]
        check(history[-2][2] < attempt["restart_lower_bound"] <= new[1] and
              4000 <= new[4] <= new[2] - new[1] + 150, "unobserved time")
        prior = history
    check(prior[-1][3] == "interrupted" and sum(s[4] for s in prior) <= direct["leaf_ms"]
          and direct["remaining"] == 1 and direct["job_error"] == 2, "direct settlement")
    for name in ("held", "gone"):
        row = rows[name]
        check(row["old_proof_rejected"] and row["first"][1] < row["second"][1]
              and row["verified_member"] == (name == "held"), "stale successor")
    for name in ("first", "second", "whole", "unknown", "observer-first"):
        row = rows[name]
        a, b = row["observations"]
        check(row["duplicate_blocked"] and row["final_launches"] == 0 and
              a["times"][0] < b["times"][0] <= a["times"][1] < b["times"][1], "relay order")
        for actor in (a, b):
            t0, t1 = actor["times"]
            check(round((t1 - t0) / 10000) == actor["life_ms"] and actor["no_window_ms"] >= 5500,
                  "process or gap measurement")
        if name == "unknown":
            check(row["ledger"] == [] and a["credit_ms"] == b["credit_ms"] == 0, "guessed role")
            continue
        session, = row["ledger"]
        total = session[4]
        if name == "whole":
            check(total > max(a["life_ms"], b["life_ms"]) and session[3] == "job_empty", "whole control")
            continue
        target, other = (a, b) if name == "first" else (b, a)
        # Compare SQLite UTC endpoints with GetProcessTimes, even if totals look plausible.
        start, stop = [t // 10000 - 11644473600000 for t in target["times"]]
        check(start <= session[1] <= session[2] <= stop, "wrong credited interval")
        check(other["checkpoint_gain_ms"] == 0 and target["checkpoint_gain_ms"] >= 4000 and
              b["credit_ms"] == total and a["credit_ms"] == (total if target is a else 0), "helper time")
        loss = target["life_ms"] - total
        if name == "observer-first":
            check(loss >= 1750 and total == b["checkpoint_gain_ms"] and session[3] == "job_empty",
                  "missing early-settlement counterexample")
        else:
            check(0 <= loss < 1750, "target overrun or lost tail")


if __name__ == "__main__":
    source = Path(sys.argv[1]) if len(sys.argv) > 1 else (
        Path(__file__).resolve().parents[2] / "docs/qa/windows-lifecycle/evidence/replay.jsonl")
    data = [json.loads(line) for line in source.read_text(encoding="utf-8-sig").splitlines()]
    verify(data)
    for name, field, idx, reason in [
        ("pin", "final", 1, "backfill or overlap"),
        ("keeper", "final", 4, "replay or missing credit"),
        ("second", "ledger", 1, "wrong credited interval"),
    ]:
        corrupt = deepcopy(data)
        session = next(r for r in corrupt if key(r) == name)[field][-1]
        session[idx] = 0 if idx == 1 else session[4] + 5000
        try:
            verify(corrupt)
        except ValueError as exc:
            check(str(exc) == reason, "wrong negative control")
        else:
            raise RuntimeError("mutation escaped: " + reason)
    print("Complete replay consistent. Rejected backfill, duplicate credit and wrong target interval.")
