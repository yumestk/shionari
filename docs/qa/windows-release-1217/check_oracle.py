import copy
import json
from pathlib import Path
from native import issues

evidence = Path(__file__).with_name("evidence")
_, normal, close, crash = [json.loads(line) for line in (evidence / "native.jsonl").read_text().splitlines()]
for row in (normal, close, crash):
    if issues(row) != row["issues"]:
        raise RuntimeError("Verdict changed for " + row["case"])

for mutation, expected in [
    ("duplicate", "overcount"),
    ("drop", "normal settlement"),
    ("restart", "unsettled or changed on restart"),
    ("orphan", "normal settlement")
]:
    row = copy.deepcopy(normal)
    if mutation == "duplicate":
        row["final"] *= 2
    elif mutation == "drop":
        row["final"][0][-1] = 0
    elif mutation == "restart":
        row["stable"] = False
    else:
        row["remaining"] = 1
    if expected not in issues(row):
        raise RuntimeError("Missed " + mutation)
    print(mutation, issues(row))
