"""Make a test-only overlay under a fresh temporary directory. Run from repository root."""
import json
from pathlib import Path
import tempfile

source = Path("internal/launch/direct_windows_test.go").resolve()
old = "output, err := manager.CombinedOutput()"
new = """logfile, e := os.CreateTemp(dir,"run-*.log")
    if e != nil {t.Fatal(e)}
    manager.Stdout, manager.Stderr = logfile, logfile
    err := manager.Run()
    logfile.Close()
    output, e := os.ReadFile(logfile.Name())
    if e != nil {t.Fatal(e)}"""
code = source.read_text(encoding="utf8")
if code.count(old) != 1:
    raise SystemExit("Expected fixed direct test")
folder = Path(tempfile.mkdtemp(prefix="p7-diag-"))
test = folder / source.name
test.write_text(code.replace(old, new), encoding="utf8", newline="\n")
overlay = folder / "test-overlay.json"
overlay.write_text(json.dumps({"Replace": {str(source): str(test)}}), encoding="utf8")
print(overlay)
