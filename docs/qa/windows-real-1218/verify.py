"""Offline cross-check. Standard library only. No access to games or Windows."""
from copy import deepcopy
import json
from pathlib import Path


def rows(name):
    path = Path(__file__).parent / "evidence" / (name + ".jsonl")
    return [json.loads(line) for line in path.read_text(encoding="utf-8").splitlines()]


def check(value, message):
    if not value:
        raise ValueError(message)


def verify(case, events, db):
    def one(kind):
        result, = [e for e in events if e["event"] == kind]
        return result

    check(events[-1]["event"] == "done" and all(a["t"] <= b["t"]
          for a, b in zip(events, events[1:])), "incomplete or reordered")
    start, end, tail = one("attached"), one("exit"), one("followup")
    life = end["life_ms"]
    check(start["verified"] and start["profile_checks"] == 9, "attachment")
    # FILETIME vs the first observed termination on the external monotonic clock.
    delta = start["offset_ms"] + end["t"] - life
    check(-20 <= delta <= tail["max_gap_ms"] + 60, "lifetime")
    check(tail["t"] - end["t"] >= 6950 and tail["alive"] == tail["descendants"] == 0,
          "follow-up")
    samples = [e for e in events if e["event"] == "observe"]
    check(samples[-1]["dead"] and not any(e["children"] for e in samples), "descendants")
    if case in ("DDV1", "DMV1", "EDV1", "EMV1", "EMV2"):
        check(end["exit_code"] == "0x0" and any(
            not e["dead"] and e["windows"] and e["t"] < one("manual-check")["t"]
            for e in samples), "missing main window")
    if case.startswith("F"):
        check(end["exit_code"] == "0xc0000005", "unexpected exit")
    if case[1] == "D":
        check(all(not s["ledger"] and s["job"] is None for s in samples), "direct")
        return life, None
    check(any(s["job"] == 1 for s in samples) and
          all(s["job"] in [None, -1, 0, 1] for s in samples), "Job count")
    session, = db["sessions"]
    reason, confirmed, closed, count, credit = session
    last, = samples[-1]["ledger"]
    check(last[2:] == [reason, credit] and last[1] - last[0] == confirmed and count == 1,
          "SQLite difference")
    check(0 < credit <= life and last[1] <= life + 2 and
          abs(confirmed - credit) <= 150 and closed >= confirmed, "impossible interval")
    check(one("restart")["stable"] and db["quick_check"] == "ok"
          and one("restart")["reservations"] == len(db["launches"]), "restart")
    if case == "EMV2":
        stop, resumed = one("closed"), one("reopened")
        check(all(e["error"] == 2 and e["still_live"] for e in (stop, resumed))
              and resumed["stable"] and one("manual-check")["t"] - resumed["t"] > 10000
              and stop["credit"] == credit and reason == "manager_closed"
              and db["launches"] == ["running"], "W2 counterexample")
    else:
        check(not db["launches"] and samples[-1]["job"] == -1 and reason == "job_empty",
              "reservation")
    if case == "DM1":
        dialog = [s["ledger"][0][3] for s in samples if any(w[1] for w in s["windows"])]
        check(len(dialog) >= 2 and dialog[-1] > dialog[0], "no credit during dialog")
    return life, credit


if __name__ == "__main__":
    data = {r["case"]: r for r in rows("persisted")}
    for case in "DD1 DM1 DDV1 DMV1 ED1 ED2 EDV1 EMV1 EMV2 FD1 FDV1 FMV1".split():
        life, credit = verify(case, rows(case), data.get(case))
        print(case, "OS", life, "SQLite", credit, "ms")
    for case, defect in [("DMV1", "SQLite difference"), ("EMV2", "W2 counterexample"),
                         ("FMV1", "lifetime")]:
        events, db = rows(case), deepcopy(data[case])
        if case == "DMV1":
            db["sessions"][0][-1] *= 2
        if case == "EMV2":
            next(e for e in events if e["event"] == "reopened")["error"] = 0
        if case == "FMV1":
            next(e for e in events if e["event"] == "exit")["life_ms"] += 2000
        try:
            verify(case, events, db)
        except ValueError as err:
            check(str(err) == defect, "wrong control")
        else:
            raise ValueError("missed " + defect)
    print("Rejected duplicate credit, false Job recovery and incorrect process lifetime.")
