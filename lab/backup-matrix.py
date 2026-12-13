#!/usr/bin/env python3
"""Collect backup phases, process resource usage and sampled disk occupancy."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import time


def footprints(root, archive):
    paths = [p for p in root.rglob("*") if p.is_file()]
    paths.extend(p for p in (archive, *archive.parent.glob(".shionari-backup-*.tmp")) if p.is_file())
    sizes = [0, 0]
    for path in paths:
        try:
            info = path.stat()
        except FileNotFoundError:
            continue
        sizes[0] += info.st_size
        sizes[1] += info.st_blocks*512
    return {"files": len(paths), "logical_bytes": sizes[0], "reported_allocated_bytes": sizes[1]}


def run(root, binary, spec, prefix, profile, leave_pending):
    if not (root / ".shionari-perflab-root").is_file() or not (root / spec / "perflab-fixture.json").is_file():
        raise ValueError("a dedicated experiment directory and generated fixture are required")
    name = prefix+spec
    copy = root / ("backup-"+name)
    archive = root / ("backup-"+name+"-export.zip")
    if copy.exists() or archive.exists():
        raise ValueError(f"backup copy already exists: {copy}")
    subprocess.run(["cp", "-cR", root / spec, copy], check=True)
    before = footprints(copy, archive)
    env = {**os.environ, "SHIONARI_PERF_BACKUP_COPY": str(copy),
           "SHIONARI_PERF_LEAVE_PENDING": "1" if leave_pending else "0"}
    command = [binary, "-test.run", "^TestPerformanceBackup$", "-test.v"]
    if profile:
        command += ["-test.cpuprofile="+str(root / "backup" / (name+".pprof"))]
    clock = time.monotonic()
    samples = [{"elapsed_ms": 0, **before}]
    next_disk = clock+1
    with (root / "backup" / (name+".txt")).open("w") as out:
        with subprocess.Popen(command, env=env, stdout=out, stderr=out) as job:
            while True:
                pid, status, usage = os.wait4(job.pid, os.WNOHANG)
                if pid:
                    job.returncode = os.waitstatus_to_exitcode(status)
                    break
                if time.monotonic() >= next_disk:
                    samples.append({"elapsed_ms": 1000*(time.monotonic()-clock), **footprints(copy, archive)})
                    next_disk = time.monotonic()+1
                time.sleep(0.025)
    samples.append({"elapsed_ms": 1000*(time.monotonic()-clock), **footprints(copy, archive)})
    payload = {"fixture": spec, "exit": job.returncode, "samples": samples, "rusage": {
        "cpu_user_s": usage.ru_utime, "cpu_system_s": usage.ru_stime,
        "peak_rss_bytes_darwin": usage.ru_maxrss, "block_input_operations": usage.ru_inblock,
        "block_output_operations": usage.ru_oublock}}
    (root / "backup" / (name+"-disk.json")).write_text(json.dumps(payload, indent=2)+"\n")
    print(json.dumps({"fixture": name, "exit": job.returncode, "ms": samples[-1]["elapsed_ms"]}), flush=True)
    return job.returncode


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path)
    parser.add_argument("binary", type=Path)
    parser.add_argument("specs", nargs="+")
    parser.add_argument("--prefix", default="")
    parser.add_argument("--profile", action="store_true")
    parser.add_argument("--leave-pending", action="store_true")
    args = parser.parse_args()
    root = args.root.resolve()
    (root / "backup").mkdir(exist_ok=True)
    outcomes = [run(root, args.binary.resolve(), spec, args.prefix, args.profile, args.leave_pending) for spec in args.specs]
    raise SystemExit(int(any(outcomes)))
