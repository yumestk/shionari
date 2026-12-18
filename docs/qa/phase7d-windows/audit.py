"""Offline audit of captured Windows evidence. No application or Windows required."""
from pathlib import Path
import json
import sys

if not __debug__:
    raise SystemExit("Assertions required")
folder = Path(__file__).resolve().parent / "evidence"


def data(name):
    return [json.loads(line) for line in (folder / (name + ".jsonl")).read_text(encoding="utf8").splitlines()]


def rows(items, run, event=None):
    result = [r for r in items if r["run"] == run and (event is None or r["event"] == event)]
    assert result, (run, event)
    return result


def credit(row):
    return sum(item[-1] for item in row["ledger"])


def within(ledger, start, end):
    prev = start
    for _, a, b, _, ms in ledger:
        if not (prev <= a <= b <= end and 0 <= ms <= b - a + 2):
            return False
        prev = b
    return True


def assess(group):
    # Expected roles come from fixture control flow, never inferred from the DB.
    end = group[-1]
    role = end["event"]
    life = end["root_life"]
    total = credit(end["final"])
    if role == "survivor":
        deadline = sum(end["children"][0])
        samples = [r for r in group[:-1] if r["ms"] > deadline and r["members"] == 1
                   and r["root"] and not r["windows"]]
        assert len(samples) >= 2
        if credit(samples[-1]) - credit(samples[0]) > 1600 and total > deadline + 1600:
            return "helper-growth"
    if role == "abort" and total and end["exit_code"] == 1:
        return "failed-start"
    if role in ("handoff", "relay"):
        if "children" not in end:
            return "see-instrumented-repeat"
        start, duration = end["children"][0]
        assert duration > 5000 and any(not r["root"] and r["windows"] for r in group[:-1])
        if not any(b > start + 1600 and ms > 0 for _, _, b, _, ms in end["final"]["ledger"]):
            return "child-missed"
    if role in ("direct", "small", "scene", "gap", "late", "early", "scenehelper"):
        if abs(life - total) > 1600:
            return "runtime-mismatch"
    return "ok"


def audit():
    libs = data("library")
    keys = {"v7-lf", "v7-crlf", "v8-lf", "v8-crlf"}
    for key in keys:
        u, = [r for r in rows(libs, "upgrade") if r["src"] == key]
        assert u["new"] == u["back_in_W1"] and u["rollback_src"] == int(key[1])
        for exe, v in (("normal", 8), ("QA", 9)):
            x, = [r for r in rows(libs, "export") if r["src"] == key and r["exe"] == exe]
            assert x["version"] == v and x["digest"] == u["new"]
    assert {r["src"] for r in rows(libs, "restore", "GUI-restore") if r["equal"] and r["version"] == 9} == keys
    trip, = rows(libs, "restore", "v9-GUI")
    assert trip["v9_roundtrip"] and trip["W1_rejected_v9"] and trip["W1_recovered_rollback"]
    assert rows(libs, "junction")[0]["before_match"]
    guard, = rows(libs, "cut", "marker")
    assert guard["exit"] and not guard["db"]
    for name in ("hard", "busy", "zip", "writer", "share"):
        r, = rows(libs, "cut", name)
        assert r["version"] == 8 and r["intact"] and not r["rollbacks"]
    assert rows(libs, "cut", "stale")[0]["error"] == "no such table: works"
    rec = data("recovery")
    for name in ("hold", "lost", "mismatch"):
        group = rows(rec, "recover", name)
        end = group[-1]
        assert within(end["ledger"], 0, end["life"])
        for old, new in zip(group[::2], group[1::2]):
            i = len(old["ledger"])
            assert credit(old) == credit({"ledger": new["ledger"][:i]})
            assert old["job_error"] == (2 if name == "lost" else 0)
            if name == "mismatch":
                assert credit(end) == credit(old)
            else:
                assert new["ledger"][i][1] >= new["restart"] and credit(new) > credit(old)
    original, other = rows(rec, "replace")
    assert not original["unlock"] and other["new_instance"] and credit(original) == credit(other)
    _, stop, third, _ = rows(rec, "multi")
    assert stop["live"] == [1, 2] and all(x[1] == 1 for x in stop["launches"])
    assert third["ledger"][:2] == stop["ledger"] and third["ledger"][2][-1] > 0
    win = data("window")
    for run in ("tray2", "locked"):
        assert not rows(win, run, "hidden")[0]["visible"] and rows(win, run, "left")[0]["visible"]
        q, = rows(win, run, "tray-quit")
        assert q["game"] and not q["manager"] and q["launches"][0][1] == 1
    assert rows(win, "locked", "locked")[0]["visible"]
    samples = data("samples")
    for case in ("DM7", "DMV7", "EMV7", "FMV7"):
        group = rows(samples, case)
        end, = rows(group, case, "exit")
        assert group[-1]["event"].startswith("reopen")
        assert end["ledger"] == group[-1]["ledger"] and not group[-1]["launches"]
        assert within(end["ledger"], 0, end["life"])
        assert bool(credit(end)) == (case in ("DMV7", "EMV7"))
    e = rows(samples, "EMV7", "EMV7")
    hidden = [r for r in e if r.get("visible") is False and r["ms"] < 65600]
    assert credit(hidden[-1]) > credit(hidden[0]) and len(e[-1]["ledger"]) == 1
    roles = data("roles")
    failures = set()
    for row in roles:
        if "final" not in row or row["event"].endswith("8"):
            continue
        result = assess(rows(roles, row["run"], row["event"]))
        print(row["run"], row["event"], result, credit(row["final"]))
        if result not in ("ok", "see-instrumented-repeat"):
            failures.add(result)
    return failures


if __name__ == "__main__":
    assert not within([[1, 1, 4, None, 3], [1, 3, 6, None, 3]], 0, 6)
    assert not within([[1, 1, 4, None, 8]], 0, 6)
    issues = audit()
    if "--gate" in sys.argv:
        raise SystemExit(int(bool(issues)))
    assert issues == {"helper-growth", "failed-start", "child-missed", "runtime-mismatch"}
    print("Recorded counterexamples reproduced. NO-GO.")
