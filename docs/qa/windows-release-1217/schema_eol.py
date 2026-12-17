"""Run from any directory with Python 3.11+, Git and Go. No checkout changes."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[3]
TESTS = ("TestRealPhase6BV7BackupMigration", "TestV8BackupRoundTripsAllPersonalData",
         "TestRejectInvalidArchivesBeforeInstallation", "TestLeaseAndRestoreCrashInSeparateProcesses")


def probe(tree, eol):
    files = sorted((tree / "internal/storage/migrations").glob("*.sql"))
    if not files:
        raise RuntimeError("Missing migrations")
    digest = hashlib.sha256()
    for file in files:
        data = file.read_bytes().replace(b"\r\n", b"\n")
        if eol == "crlf":
            data = data.replace(b"\n", b"\r\n")
        file.write_bytes(data)
        digest.update(data)
    env = dict(os.environ, GOWORK="off", SHIONARI_DATA_DIR=str(tree / "isolated"))
    cmd = ["go", "test", "-json", "-count=1", "-run", "^(" + "|".join(TESTS) + ")$", "./internal/backup"]
    result = subprocess.run(cmd, cwd=tree, env=env, capture_output=True, timeout=300)
    states = {}
    for line in result.stdout.splitlines():
        event = json.loads(line)
        name, action = event.get("Test"), event["Action"]
        if name and action in ("fail", "pass", "skip"):
            states[name] = action
        if action == "output" and ".go:" in event["Output"]:
            print(event["Output"].strip())
    summary = {t: states.get(t, "missing") for t in TESTS}
    bad = [name for name, status in states.items() if status != "pass"]
    print(json.dumps(dict(eol=eol, sql_sha256=digest.hexdigest(), tests=summary,
                          failed_or_skipped=bad, exit=result.returncode)))
    if result.stderr:
        print(result.stderr.decode(errors="replace"))
    return result.returncode == 0 and not bad and all(v == "pass" for v in summary.values())


def main():
    sha = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()
    print("HEAD", sha)
    with tempfile.TemporaryDirectory(prefix="shionari-sql-") as name:
        tree = Path(name)
        archive = tree / "inputs.zip"
        subprocess.run(["git", "-c", "core.autocrlf=false", "archive", "--format=zip",
                        "-o", str(archive), sha, "internal", "go.mod", "go.sum"], cwd=ROOT, check=True)
        with zipfile.ZipFile(archive) as data:
            data.extractall(tree)
        results = [probe(tree, mode) for mode in ("lf", "crlf")]
    return 0 if all(results) else 1


if __name__ == "__main__":
    raise SystemExit(main())
