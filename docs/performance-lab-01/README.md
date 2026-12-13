# Shionari Performance Lab 01

实验基线为 GitHub `main` 的 `c5c76e733be8d89fd1c1572c077eeadc56ddc8d5`，包含 Phase 6B.1 源码 `a9d42af1d7559496c32a0a1ec6b8994b9248e02f`。SQLite Schema v8，ZIP v1。工作分支为 `codex/performance-lab-01`。

- [基线、环境及结果](baseline.md)
- [瓶颈与发布优先级](bottlenecks.md)
- [优化对照与独立审查](comparison.md)
- [Windows x64 复验](windows.md)
- [原始证据索引](evidence/README.md)

## 复建

从本分支检出并在单独目录放置合成数据。原生编译要求 Go、Node 24、Xcode 命令行工具。WebKit 来自 macOS。Wails 版本由 `go.mod` 固定为 v3.1.0，前端使用提交中的 lockfile 和绑定。

```sh
npm --prefix frontend ci
npm --prefix frontend run build
lab_root="$(mktemp -d "${TMPDIR:-/tmp}/shionari-lab.XXXXXX")"
touch "$lab_root/.shionari-perflab-root"
mkdir "$lab_root/native" "$lab_root/go-baseline" "$lab_root/backup"
go build -o "$lab_root/fixture" ./cmd/perflab
for tier in small medium large stress; do
  for mode in db mixed; do
    "$lab_root/fixture" -dir "$lab_root/$tier-$mode" -tier "$tier" -mode "$mode"
  done
done
for mode in images images-jpeg images-png images-hd; do
  "$lab_root/fixture" -dir "$lab_root/medium-$mode" -tier medium -mode "$mode"
done
"$lab_root/fixture" -dir "$lab_root/small-anomalies" -tier small -mode anomalies

go test -c -o "$lab_root/library.test" ./internal/library
go test -c -o "$lab_root/launch.test" ./internal/launch
go test -c -o "$lab_root/backup.test" ./internal/backup
for tier in small medium large stress; do
  export SHIONARI_PERF_FIXTURE="$lab_root/$tier-db"
  "$lab_root/library.test" -test.run '^TestPerformanceQueryPlans$' -test.v \
    -test.bench '^BenchmarkPerformanceLibrary$' -test.benchmem -test.benchtime=1x -test.count=10 \
    > "$lab_root/go-baseline/$tier.txt"
  "$lab_root/launch.test" -test.run '^$' -test.bench '^BenchmarkPerformanceStatuses$' \
    -test.benchmem -test.benchtime=1x -test.count=10 > "$lab_root/go-baseline/$tier-statuses.txt"
  SHIONARI_PERF_WORKS_JSON="$lab_root/$tier-works.json" "$lab_root/library.test" -test.run '^TestPerformanceExportWorks$'
  TZ=Asia/Shanghai node lab/catalog.mjs "$lab_root/$tier-works.json" > "$lab_root/go-baseline/$tier-catalog.jsonl"
done
SHIONARI_PERF_FIXTURE="$lab_root/stress-db" "$lab_root/library.test" -test.run '^$' \
  -test.bench '^BenchmarkPerformanceLibrary/(Profile2024|List)$' -test.benchtime=2s \
  -test.cpuprofile="$lab_root/go-baseline/cpu.pprof" -test.memprofile="$lab_root/go-baseline/heap.pprof"

go build -trimpath -tags production -o "$lab_root/Shionari-plain" .
go build -trimpath -tags production,perflab -o "$lab_root/Shionari-probed" .
swiftc lab/window.swift -o "$lab_root/window"
sh lab/native-matrix.sh "$lab_root" "$lab_root/window" "$lab_root/Shionari-probed" \
  "$lab_root/Shionari-plain" current coverage launch media soak screenshots

python3 lab/backup-matrix.py "$lab_root" "$lab_root/backup.test" \
  small-db medium-db large-db stress-db small-mixed medium-mixed large-mixed stress-mixed
python3 lab/summarize.py "$lab_root" "$lab_root/metrics.csv"
```

依次运行负载组。原生测量使用已登录且可见的桌面，保持窗口可见。截图只捕捉根据本次进程 PID 查到的窗口。备份工具先复制所选合成目录，在副本内用生产跨进程锁和恢复协议运行。图片及 SQLite 输入、ZIP、二进制和输出目录可留在本地实验目录。

A/B 测试使用两个独立构建目录，基线插桩取 `660ff8812ef7ee077eed1eca54c619e026a3a45a`，优化端取对照报告中的版本。复用同一份合成输入和同一套窗口动作。新版脚本额外接受缺图／损坏背景和手动记录场景，A/B 共同场景使用相同计时及断言。
