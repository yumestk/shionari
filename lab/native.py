#!/usr/bin/env python3
"""Drive the instrumented workflow in a real macOS Wails window."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import time


def processes():
    raw = subprocess.check_output(["ps", "-axo", "pid,ppid,rss,%cpu,comm"], text=True)
    result = {}
    for line in raw.splitlines()[1:]:
        pid, parent, rss, cpu, executable = line.strip().split(maxsplit=4)
        name = executable.rsplit("/", 1)[-1]
        result[int(pid)] = {"parent": int(parent), "rss_kib": int(rss), "cpu_pct_ps": float(cpu), "name": name}
    return result


def winid(probe, pid):
    return subprocess.check_output([probe, str(pid)], text=True).strip()


def size_state(data):
    files = [path for path in data.rglob("*") if path.is_file() and path.parent.name != "covers"] if data.exists() else []
    return {"files_excluding_images": len(files), "bytes_excluding_images": sum(path.stat().st_size for path in files)}


def run(options):
    if options.data.is_symlink():
        raise ValueError("fixture directory must be a physical directory")
    data = options.data.resolve()
    output = options.output.resolve()
    if not (data.parent / ".shionari-perflab-root").is_file():
        raise ValueError("data parent must be a dedicated experiment directory")
    marker = data / "perflab-fixture.json"
    if data.exists() and not marker.is_file() and not (data / ".perflab-empty").is_file():
        raise ValueError("existing data directory has no fixture marker")
    fixture = json.loads(marker.read_text()) if marker.exists() else {}
    output.mkdir()
    window_probe = options.probe.resolve()
    events = output / "events.jsonl"
    env = {
        **os.environ,
        "SHIONARI_DATA_DIR": str(data),
        "SHIONARI_PERF_LOG": str(events),
        "SHIONARI_PERF_FIXTURE_MODE": fixture.get("Mode", "db"),
        "SHIONARI_PERF_WORKS": str(fixture.get("Works", 0)),
        "SHIONARI_PERF_SCENARIO": options.scenario,
        "SHIONARI_PERF_SOAK": str(options.soak),
    }
    before = processes()
    before_size = size_state(data)
    start = time.time_ns()/1e6
    window = None
    elapsed = None
    offset = 0
    forced = False
    terminal = False
    errors = []
    fallback = False
    with (output / "stderr.log").open("wb") as stderr, (output / "processes.jsonl").open("w") as pslog:
        app = subprocess.Popen([options.app.resolve()], env=env, stdout=stderr, stderr=stderr)
        try:
            deadline = time.monotonic()+options.timeout
            next_ps = 0
            while time.monotonic() < deadline:
                if not window:
                    window = winid(window_probe, app.pid)
                    if window:
                        elapsed = time.time_ns()/1e6-start
                        if options.scenario == "plain":
                            terminal = True
                            time.sleep(0.5)
                            break
                if time.monotonic() >= next_ps:
                    current = processes()
                    relevant = {
                        name: value | {"new_since_launch": name not in before}
                        for name, value in current.items()
                        if name == app.pid or ("WebKit" in value["name"] and value["name"].startswith("com.apple."))
                    }
                    pslog.write(json.dumps({"epoch_ms": time.time_ns()/1e6, "processes": relevant})+"\n")
                    next_ps = time.monotonic()+1
                if events.exists():
                    with events.open("rb") as reader:
                        reader.seek(offset)
                        for line in reader:
                            if not line.endswith(b"\n"):
                                break
                            event = json.loads(line)
                            offset += len(line)
                            if event["event"] == "screenshot" and window and event["name"] in {"home", "library", "history", "profile"}:
                                result = subprocess.run(["screencapture", "-x", "-o", "-l", window,
                                                         output / (event["name"]+".png")], capture_output=True, text=True)
                                if result.returncode:
                                    (output / "capture-error.txt").write_text(result.stderr)
                            if event["event"] == "batch":
                                errors.extend(item for item in event["records"] if item["event"] == "scenario-error")
                            if event["event"] == "harness-show-fallback":
                                fallback = True
                            if event["event"] in {"done", "fatal"}:
                                if event["event"] == "fatal":
                                    errors.append(event)
                                terminal = event["event"] == "done"
                                break
                if terminal or app.poll() is not None:
                    break
                time.sleep(0.035)
        finally:
            if app.poll() is None:
                if terminal and options.scenario != "plain":
                    try:
                        app.wait(timeout=3)
                    except subprocess.TimeoutExpired:
                        pass
                if app.poll() is None:
                    forced = True
                    app.terminate()
                    try:
                        app.wait(timeout=3)
                    except subprocess.TimeoutExpired:
                        app.kill()
                        app.wait()
    after = processes()
    with (output / "processes.jsonl").open() as pslog:
        candidates = {int(pid) for line in pslog for pid, info in json.loads(line)["processes"].items()
                      if info["name"].startswith("com.apple.WebKit.") and info["new_since_launch"]}
    webkit_lifetime = {"new_candidate_pids": sorted(candidates),
                       "gone_on_exit": sorted(candidates - after.keys())}
    if not fixture and (data / "shionari.sqlite").is_file():
        (data / ".perflab-empty").touch()
    meta = {"scenario": options.scenario, "started_epoch_ms": start, "window_ms_poll": elapsed, "pid": app.pid,
            "exit_code": app.returncode, "stopped_by_harness": forced, "completed": terminal, "fixture": fixture,
            "all_scenarios_passed": terminal and not errors and bool(window), "errors": errors, "show_fallback": fallback,
            "webkit_lifetime": webkit_lifetime,
            "before_files": before_size, "after_files": size_state(data)}
    (output / "run.json").write_text(json.dumps(meta, indent=2)+"\n")
    print(json.dumps({"output": output.name, **{key: meta[key] for key in ("completed", "window_ms_poll", "exit_code")}}), flush=True)
    return terminal and not errors and bool(window)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for arg in ("app", "data", "output", "probe"):
        parser.add_argument("--"+arg, type=Path, required=True)
    parser.add_argument("--scenario", choices=["startup", "full", "screens", "plain", "mutations"], default="full")
    parser.add_argument("--soak", type=int, default=0)
    parser.add_argument("--timeout", type=int, default=180)
    raise SystemExit(0 if run(parser.parse_args()) else 1)
