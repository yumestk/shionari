#!/usr/bin/env python3
"""Reconcile synthetic publisher IDs, Go counters, WebView samples and process log."""
import argparse
import json
import math
from pathlib import Path
import statistics

def readlog(path):
    return [json.loads(row) for row in path.read_text().splitlines() if row]

def percentiles(values, scale=1):
    if not values:
        return None
    values = sorted(values)
    return {name: round(values[math.ceil(p * len(values)) - 1] / scale, 3)
            for name, p in (("p50", .5), ("p95", .95), ("p99", .99))}

def summarize(path, count=None, min_source_seconds=0, allow_partial_paint=False, checkpoint=False):
    path = Path(path)
    publisher = readlog(path / "upstream.ndjson")
    app = readlog(path / "supervisor.ndjson")
    native = json.loads((path / "native.json").read_text())
    batched = "exportedPaints" in native
    samples_path = path / "samples.ndjson"
    painted_path = path / "painted.ndjson"
    commit_path = path / "commit-us.json"
    requested_files=(samples_path,painted_path) if checkpoint else (samples_path,painted_path,commit_path)
    if batched and not all(p.is_file() for p in requested_files):
        raise ValueError("incomplete batched native evidence")
    samples = readlog(samples_path) if samples_path.exists() else native["samples"]
    send_rows = [event for event in publisher if event["event"] == "send"]
    sends = {event["id"]: event["atUs"] for event in send_rows}
    if len(send_rows) != len(sends):
        raise ValueError("duplicate producer IDs in the stream log")
    readiness = publisher[0]
    start, end = native["startUs"], native["nowUs"]
    send_times=list(sends.values())
    if send_times != sorted(send_times) or any(not start<=value<=end for value in send_times):
        raise ValueError("producer timestamps fall outside the native measurement interval or order")
    process = [row for row in app if row["event"] == "process"]
    ready = [row for row in process if row["atUs"] - process[0]["atUs"] > 4000000]
    shown = [row for batch in readlog(painted_path) for row in batch] if painted_path.exists() else native["painted"]
    if "exportedPaints" in native and native["exportedPaints"] != len(shown):
        raise ValueError("persisted paint batches disagree with the native export counter")
    displayed = {row["id"] for row in shown}
    counters = native["context"]["counts"]
    expected_stage="running" if checkpoint else "done"
    if not native["ok"] or native["stage"] != expected_stage:
        raise ValueError(f"Expected native QA stage {expected_stage}: {native.get('error')}")
    if len(sends) != (count or readiness["count"]):
        raise ValueError(f"publisher emitted {len(sends)} unique IDs, expected {count or readiness['count']}")
    if not sends or not shown or not displayed <= sends.keys() or len(displayed) != len(shown):
        raise ValueError("native frames and synthetic IDs failed reconciliation")
    receive_ranks = {marker: rank for rank, marker in enumerate(sends, start=1)}
    if any(receive_ranks[row["id"]] != row["seq"] for row in shown):
        raise ValueError("synthetic marker order disagrees with local reception sequence")
    previous_seq,previous_paint=0,start
    for row in shown:
        if not (row["seq"]>previous_seq and previous_paint<=row["paintedUs"]<=end
                and sends[row["id"]]<=row["receivedUs"]<=row["committedUs"]<=row["paintedUs"]):
            raise ValueError("native phase timestamps or display ordering fail reconciliation")
        previous_seq,previous_paint=row["seq"],row["paintedUs"]
    if counters["received"] != len(sends) or counters["received"] != sum(
            counters[key] for key in ("committed", "dropped", "duplicate", "rejected", "merged")):
        raise ValueError(f"published, received and categorized frame counts disagree: {counters}")
    normal = readiness["mode"] == "normal" and readiness["rate"] <= 10
    full_display = displayed == sends.keys()
    if normal:
        if any(counters[key] for key in ("dropped", "duplicate", "rejected", "merged")) or counters["connections"] != 1:
            raise ValueError(f"unexpected losses or reconnect in normal/fast run: {counters}")
        if native["lineCommits"]!=len(sends):
            raise ValueError("normal React line commits do not match the published count")
        if not full_display and not allow_partial_paint:
            raise ValueError(f"only {len(displayed)}/{len(sends)} native display samples were observed")
    commit_timings = json.loads(commit_path.read_text()) if commit_path.exists() else native.get("commitUs")
    if batched and not checkpoint and len(commit_timings) != counters["committed"]:
        raise ValueError("Go commit timing count disagrees with committed lines")
    measured_go = [row["committedUs"] - row["receivedUs"] for row in shown]
    if batched and not checkpoint and normal and any(commit_timings[row["seq"]-1] != latency for row,latency in zip(shown,measured_go)):
        raise ValueError("per-message Go commit latency does not match the native trace")
    if batched and not checkpoint and not normal:
        # Gaps in the received sequence can come from drops. Go commits and
        # native samples are independently in order, so samples form a subsequence.
        commit_order=iter(commit_timings)
        for latency in measured_go:
            if not any(recorded==latency for recorded in commit_order):
                raise ValueError("Go commit timings do not cover the displayed samples in order")
    commit_scope="every-commit" if commit_timings else "stable-display-samples"
    if not commit_timings:
        commit_timings = measured_go
    clocks = [commit_timings,
              [row["paintedUs"] - row["committedUs"] for row in shown],
              [row["paintedUs"] - sends[row["id"]] for row in shown]]
    if any(min(values) < 0 for values in clocks):
        raise ValueError("clock ordering failed for one or more measured frames")
    source_span = max(sends.values()) - min(sends.values())
    gap_us = max((b - a for a, b in zip(send_times, send_times[1:])), default=0)
    duration = (end - start) / 1e6
    # Count the planned slots, the duration of active measurement, and the
    # observed cadence separately. First/last message timestamps exclude the
    # leading/trailing slot edges and can drift by one interval under load.
    if min_source_seconds and (not normal or duration < min_source_seconds or
                               len(sends) < math.ceil(min_source_seconds * readiness["rate"]) or
                               source_span / 1e6 + 2 / readiness["rate"] < min_source_seconds or
                               gap_us / 1e6 > 2.5 / readiness["rate"]):
        raise ValueError(f"load did not sustain {min_source_seconds}s of regular publication")
    if min_source_seconds>=1800:
        for label, rows, allowed_gap in (("Go",samples,13_000_000),("process",process,9_000_000)):
            timestamps=[row["atUs"] for row in rows]
            max_gap=max((b-a for a,b in zip(timestamps,timestamps[1:])),default=duration*1e6)
            if (timestamps!=sorted(timestamps) or timestamps[0]>start+2_000_000
                    or timestamps[-1]<end-allowed_gap or max_gap>allowed_gap):
                raise ValueError(f"{label} resource samples do not cover the full collection")
    if normal:
        ideal = (len(sends) - 1) / readiness["rate"]
        if source_span / 1e6 < ideal - .5 or source_span / 1e6 > ideal + 1:
            raise ValueError("normal publisher cadence drifted beyond the experiment tolerance")
    exit_event = next((row for row in app if row["event"] == "app-exited"),None)
    connections = {row["connection"] for row in send_rows}
    same_sockets = [row for row in publisher if row["event"]=="closed" and row["connection"] in connections]
    phase_end = native["nowUs"]
    closed_connections = {row["connection"] for row in same_sockets}
    socket_offset=None
    if not checkpoint:
        if (not exit_event or exit_event["status"]!=0 or closed_connections!=connections or len(same_sockets)!=len(connections)
                or any(row["atUs"]<=max(phase_end,send_times[-1]) or row["atUs"]>exit_event["atUs"]+2_000_000
                       for row in same_sockets)):
            raise ValueError("publisher did not observe the expected socket close at native shutdown")
        socket_offset=round((max(row["atUs"] for row in same_sockets)-exit_event["atUs"])/1000,3)
    summary = {
        "evidenceStage": "last-periodic-checkpoint" if checkpoint else "complete",
        "nativeWindowCloseVerified": not checkpoint,
        "mode": readiness["mode"],
        "nominalRate": readiness["rate"],
        "collectSeconds": duration,
        "publisherFirstToLastSeconds": source_span / 1e6,
        "publisherMaxGapMs": round(gap_us / 1000, 3),
        "sent": len(sends),
        **counters,
        "observedStablePaint": len(shown),
        "completeStablePaintCoverage": full_display,
        "lastStablePaintId": shown[-1]["id"],
        "lastStablePaintAfterStartSeconds": round((shown[-1]["paintedUs"]-start)/1e6,3),
        "committedWithoutStablePaintSample": counters["committed"] - len(shown),
        "commitLatencySamples": len(clocks[0]),
        "commitLatencyScope": commit_scope,
        "receiveToCommitMs": percentiles(clocks[0], 1000),
        "commitToStablePaintMs": percentiles(clocks[1], 1000),
        "sendToStablePaintMs": percentiles(clocks[2], 1000),
        "historyMax": max(row["history"] for row in samples),
        "historyBytesMax": max(row["bytes"] for row in samples),
        "goHeapMiB": {key: round(value / (1024**2), 2) for key, value in
            (("min", min(row["heapAlloc"] for row in samples)),
             ("max", max(row["heapAlloc"] for row in samples)),
             ("last", samples[-1]["heapAlloc"]))},
        "goroutines": [row["goroutines"] for row in samples],
        "rssMiB": {"steadyMedian": round(statistics.median(row["rssKiB"] for row in ready) / 1024, 2),
                   "sampledPeak": round(max(row["rssKiB"] for row in process) / 1024, 2)},
        "cpuSamplePercent": {"steadyMedian": statistics.median(row["cpuPercent"] for row in ready),
                             "sampledPeak": max(row["cpuPercent"] for row in process)},
        "snapshots": native["snapshots"],
        "readerCommits": native["readerCommits"],
        "lineCommits": native["lineCommits"],
        "longTaskSupported": native["longTaskSupported"],
        "frameGaps": native.get("frameGaps"),
        "publisherSocketCloseVsAppWaitMs": socket_offset,
        "window": [native["width"], native["height"]],
        "reducedMotion": native["reducedMotion"],
    }
    return summary

if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("run")
    parser.add_argument("--min-source-seconds", type=int, default=0)
    parser.add_argument("--allow-partial-paint", action="store_true", help="output diagnostic metrics when normal display samples are missing")
    parser.add_argument("--checkpoint",action="store_true",help="inspect the last periodic snapshot of an incomplete run without certifying shutdown")
    args = parser.parse_args()
    print(json.dumps(summarize(args.run,min_source_seconds=args.min_source_seconds,allow_partial_paint=args.allow_partial_paint,
                               checkpoint=args.checkpoint),
                     ensure_ascii=False, indent=2))
