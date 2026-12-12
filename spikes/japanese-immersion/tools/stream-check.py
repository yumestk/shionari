#!/usr/bin/env python3
"""Drive independent loopback publisher processes and a real macOS Wails window."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import time

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("data", type=Path)
parser.add_argument("out", type=Path)
parser.add_argument("--mode", choices=["stream", "live"], default="stream")
parser.add_argument("--rate", type=int, default=2)
parser.add_argument("--count", type=int, help="defaults to one second fewer than the specified measurement duration")
parser.add_argument("--seconds", type=int, default=14)
parser.add_argument("--burst", action="store_true")
parser.add_argument("--narrow", action="store_true")
args = parser.parse_args()
if args.seconds<2 or args.rate<1 or args.rate>1000 or (args.count is not None and args.count<1):
    parser.error("require duration >= 2 s, rate 1–1000, and positive count")
if args.count is None:
    args.count=args.rate*(args.seconds-1)
out = args.out.resolve()
out.mkdir(parents=True, exist_ok=False)
os.chdir(Path(__file__).resolve().parents[1])
profile = """(version 1)
(allow default)
(deny network-outbound)
(deny network-inbound)
(allow network-outbound (remote ip "localhost:*"))"""
publisher_profile = profile + '\n(allow network-inbound (local ip "localhost:*"))'
app = None
pub = None
opener = ["/usr/bin/sandbox-exec", "-p"]
events = out / "supervisor.ndjson"
timeout_options = {"timeout": 10, "check": True}

def record(event, **details):
    with events.open("a") as log:
        print(json.dumps(dict(event=event, atUs=time.time_ns() // 1000, **details)), file=log)

def stop(proc, force=False):
    if proc and proc.poll() is None:
        if force:
            proc.kill()
        else:
            proc.terminate()
        try:
            proc.wait(timeout=4)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait()

def publisher(name, bind, mode, rate, count, base=0):
    path = out / (name + ".ndjson")
    with path.open("x") as stdout, (out / (name + ".stderr")).open("x") as stderr:
        command = [str(Path("bin/publisher").resolve()), f"-listen={bind}", f"-mode={mode}",
                   f"-rate={rate}", f"-count={count}", f"-base={base}"]
        consumer = subprocess.Popen(opener + [publisher_profile] + command, stdout=stdout, stderr=stderr)
    deadline = time.monotonic() + 8
    while time.monotonic() < deadline and consumer.poll() is None:
        with path.open() as log:
            line = log.readline()
            if line.endswith("\n"):
                address = json.loads(line)["address"]
                record("publisher-started", name=name, pid=consumer.pid)
                return consumer, address
        time.sleep(.05)
    stop(consumer)
    raise RuntimeError(f"Publisher did not start, see {name}.stderr")

def screenshot(name):
    if not window_tool.exists():
        subprocess.run(["clang", "-fobjc-arc", "-framework", "Foundation", "-framework", "CoreGraphics", "tools/window-id.m", "-o", str(window_tool)], timeout=30, check=True)
    win = subprocess.check_output([str(window_tool), str(app.pid)], text=True, timeout=5).strip()
    subprocess.run(["/usr/sbin/screencapture", "-x", "-o", "-l" + win, str(out / f"{name}.png")], **timeout_options)

try:
    probe = ["/usr/bin/python3", "-c", """
import errno, socket
try:
    socket.create_connection(("1.1.1.1", 443), timeout=2).close()
except OSError as e:
    print(f"Socket errno={e.errno}, {e}")
    raise SystemExit(0 if e.errno in (errno.EACCES, errno.EPERM) else 1)
else:
    raise SystemExit(2)
"""]
    with (out / "outside-network.log").open("x") as log:
        result = subprocess.run(opener + [profile] + probe, timeout=6, stdout=log, stderr=log)
    if result.returncode != 0:
        raise RuntimeError("Outside-network probe did not report permission denial")
    record("outside-network-blocked", code=result.returncode)
    window_tool = Path("bin/window-id").resolve()
    if args.mode == "live":
        pub, address = publisher("upstream-first", "127.0.0.1:0", "normal", 10, 0)
    else:
        pub, address = publisher("upstream", "127.0.0.1:0", "burst" if args.burst else "normal", args.rate, args.count)
    result_path = out / "native.json"
    command = [str(Path("bin/reader02").resolve()), f"-data={args.data.resolve()}", f"-qa={args.mode}",
               f"-qa-result={result_path}", f"-qa-seconds={args.seconds}", f"-qa-url=ws://{address}/api/ws/text/origin"]
    if args.narrow:
        command.append("-narrow")
    with (out / "native.log").open("x") as log:
        app = subprocess.Popen(opener + [profile] + command, stdout=log, stderr=log)
    record("app-started", pid=app.pid)
    deadline = time.monotonic() + (max(90, args.seconds + 30))
    next_ps = 0
    handled = set()
    while time.monotonic() < deadline and app.poll() is None:
        if time.monotonic() >= next_ps:
            stats = subprocess.check_output(["ps", "-p", str(app.pid), "-o", "rss=,%cpu="], text=True).split()
            if len(stats) == 2:
                record("process", rssKiB=int(stats[0]), cpuPercent=float(stats[1]))
            next_ps = time.monotonic() + (5 if args.seconds >= 60 else .5)
        if result_path.is_file():
            result = json.loads(result_path.read_text())
            stage = result["stage"]
            if stage not in handled:
                handled.add(stage)
                record(stage)
                if stage in {"lookup", "overload", "done"}:
                    screenshot(stage)
                if stage in {"kill", "kill-again"}:
                    stop(pub, force=True)
                    record("publisher-killed", pid=pub.pid, status=pub.returncode)
                if stage == "disconnected":
                    pub,_ = publisher("upstream-restarted", address, "normal", 2, 0, 10000)
                if stage == "switched":
                    pub,_ = publisher("upstream-burst", address, "burst", 1000, 1000, 20000)
                if stage == "done":
                    if not result["ok"]:
                        raise RuntimeError(result["error"])
                    # The instrumented app invokes the actual window Close
                    # after allowing time for the screenshot.
                    status = app.wait(timeout=16)
                    if status != 0:
                        raise RuntimeError(f"Native window exit status {status}")
                    record("app-exited", status=status)
                    if args.mode=="stream":
                        from stream_results import summarize
                        upstream_log=out / "upstream.ndjson"
                        close_deadline=time.monotonic()+2
                        while '"event":"closed"' not in upstream_log.read_text() and time.monotonic()<close_deadline:
                            time.sleep(.05)
                        summary=summarize(out, count=args.count, min_source_seconds=1800 if args.seconds>=1800 else 0)
                        (out / "summary.json").write_text(json.dumps(summary,ensure_ascii=False,indent=2)+"\n")
                    break
        time.sleep(.1)
    else:
        raise RuntimeError("Native QA exited early or did not finish before its deadline")
finally:
    stop(app)
    stop(pub)
