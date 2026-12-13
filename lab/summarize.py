#!/usr/bin/env python3
"""Summarize raw lab results, keeping per-run size and failures visible."""
import argparse
from collections import defaultdict
import csv
import gzip
import json
import math
from pathlib import Path
import re
import statistics


def read_jsonl(path):
    if not path.exists() and path.with_suffix(path.suffix+".gz").is_file():
        with gzip.open(path.with_suffix(path.suffix+".gz"), "rt") as stream:
            return [json.loads(line) for line in stream]
    return [json.loads(line) for line in path.read_text().splitlines()] if path.exists() else []


def stats(values):
    values = sorted(values)
    def percentile(p):
        return values[math.ceil(p*len(values))-1]
    return [len(values), statistics.median(values), percentile(.95), percentile(.99), values[-1]]


def go_rows(root):
    for folder in sorted(root.glob("go-*")):
        for path in sorted(folder.glob("*.txt")):
            metrics = defaultdict(list)
            for line in path.read_text().splitlines():
                match = re.match(r"BenchmarkPerformance(?:Library/)?(\S+?)-\d+\s+(\d+)\s+([\d.]+) ns/op(.*)", line)
                if not match:
                    continue
                method, _, ns, extra = match.groups()
                metrics[method, "ms/op"].append(float(ns)/1e6)
                for value, unit in re.findall(r"([\d.]+)\s+(B/op|allocs/op|payload-B)", extra):
                    metrics[method, unit].append(float(value))
            for (method, unit), values in metrics.items():
                yield ["go", folder.name, path.stem, method, unit, "recorded", *stats(values)]
        for path in sorted(folder.glob("*-catalog.jsonl")):
            for record in read_jsonl(path):
                yield ["node", folder.name, path.stem, record["name"], "ms", "recorded", *stats(record["ms_samples"])]
                if record.get("heap_delta_samples"):
                    yield ["node", folder.name, path.stem, record["name"], "heap_delta_bytes", "recorded", *stats(record["heap_delta_samples"])]


def native_rows(root):
    for run_path in sorted((root / "native").glob("*/run.json")):
        run = json.loads(run_path.read_text())
        events = read_jsonl(run_path.parent / "events.jsonl")
        measures = defaultdict(list)
        if run["window_ms_poll"] is not None:
            measures["window-visible-poll", "ms"].append(run["window_ms_poll"])
        origin = run["started_epoch_ms"]
        go_marks = {e["event"]: e["epoch_ms"] for e in events if e["event"] not in {"cover-request", "batch"}}
        for phase in ("sqlite-open", "clean-images", "window-config"):
            if phase+"-end" in go_marks:
                measures[phase, "ms"].append(go_marks[phase+"-end"]-go_marks[phase+"-start"])
        for event in events:
            kind = event["event"]
            if kind == "startup":
                for key in ("script", "dom", "raf2", "first_ipc", "background", "interactive_proxy"):
                    value = event.get(key+"_epoch_ms")
                    if value is not None:
                        measures["startup-"+key, "ms"].append(value-origin)
                measures["startup-dom-nodes", "nodes"].append(event["dom"])
            if kind in {"library-initial", "detail-history", "resource-sample"}:
                for key in ("dom", "images", "loaded", "failed", "unresolved", "go_heap_alloc", "go_heap_inuse", "go_gc"):
                    if key in event:
                        measures[kind+"-"+key, "count_or_bytes"].append(event[key])
            if kind == "cover-request":
                measures["cover-request", "ms"].append(event["ms"])
            if kind != "batch":
                continue
            for entry in event["records"]:
                if entry["event"] == "frames":
                    measures[entry["name"], "raf_interval_ms"].extend(entry["ms_samples"])
                if entry["event"] == "interaction":
                    measures[entry["name"], "ms"].append(entry["ms"])
                    if "dom_ms" in entry:
                        measures[entry["name"], "dom_ms"].append(entry["dom_ms"])
                if entry["event"] == "ipc" and entry["status"] == 200:
                    for key in ("ms", "headers_ms", "body_parse_ms"):
                        measures[entry["method"], key].append(entry[key])
        named = run.get("webkit_lifetime", {})
        gone = {str(pid) for pid in named.get("gone_on_exit", [])}
        samples = read_jsonl(run_path.parent / "processes.jsonl")
        presence = {pid: sum(pid in sample["processes"] for sample in samples) for pid in gone}
        persistent = {pid for pid, count in presence.items() if count >= max(2, len(samples)//2)}
        for sample in samples:
            data = sample["processes"]
            main = data.get(str(run["pid"]))
            if main:
                measures["main-rss", "MiB"].append(main["rss_kib"]/1024)
            if gone:
                for name in ("WebContent", "GPU", "Networking"):
                    values = [info["rss_kib"] for pid, info in data.items() if pid in gone and info["name"].endswith("."+name)]
                    if values:
                        measures["webkit-"+name+"-rss-candidates", "MiB"].append(sum(values)/1024)
                    stable = [info["rss_kib"] for pid, info in data.items()
                              if pid in persistent and info["name"].endswith("."+name)]
                    if stable:
                        measures["webkit-"+name+"-rss-persistent-candidates", "MiB"].append(sum(stable)/1024)
        status = "pass" if run.get("all_scenarios_passed", run["completed"]) else "incomplete"
        for (method, unit), values in measures.items():
            if values:
                yield ["native", run_path.parent.name, run["scenario"], method, unit, status, *stats(values)]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    with args.output.open("w", newline="") as output:
        writer = csv.writer(output, lineterminator="\n")
        writer.writerow(["layer", "source", "case", "metric", "unit", "status", "n", "p50", "p95", "p99", "max"])
        for row in (*go_rows(args.root), *native_rows(args.root)):
            writer.writerow([*row[:7], *(round(value, 6) for value in row[7:])])


if __name__ == "__main__":
    main()
