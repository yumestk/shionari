"""Read the W1 fixture, overlay one virtual Go test. Optional QA check needs the pinned git object."""

import json
import os
import subprocess
import sys
from pathlib import Path
from tempfile import TemporaryDirectory
from zipfile import ZipFile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
QA = "489da25d4925a342e386669e4072b20c01099345"


def source(path):
    return subprocess.check_output(["git", "cat-file", "blob", QA + ":" + path], cwd=ROOT)


def windows(tmp):
    evidence = "docs/qa/windows-lifecycle/evidence/"
    check, raw = tmp / "verify.py", tmp / "replay.jsonl"
    check.write_bytes(source("spikes/windows-lifecycle/verify.py"))
    raw.write_bytes(source(evidence + raw.name))
    subprocess.run([sys.executable, "-I", "-B", check, raw], check=True)
    (row,) = [
        r for r in map(json.loads, raw.read_bytes().splitlines()) if r.get("policy") == "observer-first"
    ]
    loss = row["observations"][1]["life_ms"] - row["ledger"][0][4]
    scenes = source("docs/qa/windows-release-1217/evidence/scene.jsonl")
    deltas = []
    for r in map(json.loads, scenes.splitlines()):
        if r.get("step") == "scene-final":
            a, b = r["game_times"]
            deltas.append(r["ledger"][0][4] - round((b - a) / 10000))
    if deltas != [-563, 6047, 11216] or loss != 2345:
        raise ValueError((deltas, loss))
    print("QA offline scene deltas_ms", deltas, "observer_loss_ms", loss, flush=True)


def control(tmp):
    fixture = tmp / "fixture.sqlite"
    with ZipFile(ROOT / "internal/backup/testdata/v8-lf.zip") as archive:
        fixture.write_bytes(archive.read("database/shionari.sqlite"))
    overlay = tmp / "overlay.json"
    virtual = ROOT / "internal/launch/lifecycle_control_test.go"
    if virtual.exists():
        raise FileExistsError(virtual)
    overlay.write_text(json.dumps({"Replace": {str(virtual): str(HERE / "baseline.go.txt")}}))
    run = subprocess.run(
        [
            "go",
            "test",
            "-mod=readonly",
            "-overlay",
            overlay,
            "-count=1",
            "-v",
            "-run",
            "^TestLifecycleControl$",
            "./internal/launch",
        ],
        cwd=ROOT,
        env=dict(os.environ, LAB_FIXTURE=str(fixture), GOWORK="off", PWD=str(ROOT)),
        stdout=subprocess.PIPE,
        check=False,
        text=True,
    )
    print(run.stdout, end="")
    run.check_returncode()
    if "--- PASS: TestLifecycleControl" not in run.stdout:
        raise RuntimeError("overlay did not run")


if __name__ == "__main__":
    with TemporaryDirectory() as folder:
        if "--qa" in sys.argv:
            windows(Path(folder))
        control(Path(folder))
