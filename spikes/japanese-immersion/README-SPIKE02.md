# Spike 02 · 实时文本接入

实验沿用 Spike 01 的离线词典、查词与收藏。只使用实验作品「雨夜来信」「停摆的时钟」和独立数据目录。实施与验证结果见 [Spike 02 报告](REPORT-SPIKE02.md)。JMdict 下载、校验与索引构建见 [Spike 01](README.md)。

## macOS 构建和运行

在 `spikes/japanese-immersion` 目录运行以下命令。复现使用 Go 1.27.1、Node 22.22.2 与 macOS 26.4 的命令行工具。 `$SPIKE_DATA` 是实验目录的绝对路径，内含已构建的 `jmdict.sqlite`。可沿用 Spike 01 的独立收藏库，或另建目录并只复制索引。

```sh
npm --prefix frontend ci
npm --prefix frontend run build
mkdir -p bin
go build -trimpath -tags production -o bin/reader02 .
go build -trimpath -o bin/publisher ./cmd/publisher
bin/reader02 -data "$SPIKE_DATA"
```

- 点击「粘贴」提交原文。整段保留原始空白与换行，单次最多 4,096 个 Unicode 码点。
- 「文本来源」选择实验作品和「本地回放」，设定间隔后启用。「打开文本」可换为自己的 UTF-8 文本文件，非空行成为回放条目。回放读到文件末尾停止。
- 运行下列发布者。它会输出地址及合成发送记录。在阅读窗选择「实时 WebSocket」，填入对应地址并启用。同一作品、同一来源、配置相同的重复启用复用当前接入。

```sh
bin/publisher -listen 127.0.0.1:12345 -mode normal -rate 2
# 独立运行，每对相邻文本在去重窗口内发送
bin/publisher -mode duplicate -rate 20 -count 12
bin/publisher -mode increment -rate 20 -count 5
bin/publisher -mode burst -rate 1000 -count 2000
```

支持模式 `normal`、`duplicate`、`increment`、`ocr`、`burst`、`disconnect`、`handshake`、`large`、`invalid`、`slow`、`concurrent`。不显式设 `-listen` 时使用随机 IPv4 回环端口。 `-count=0` 持续发送，指定计数时到限后保持连接并等待关闭。 `burst` 每秒在尽可能短的时间内发出一批，`-rate` 表示每批目标条数。重启场景由测试脚本结束进程，再用原地址启动新实例。正文和标记均为原创合成数据。 [原创回放语料](cmd/publisher/dialogue.txt) · [发布器](cmd/publisher/main.go)

## 回归与负载复现

```sh
SHIONARI_SPIKE_PUBLISHER="$PWD/bin/publisher" go test -race -count=1 -v ./...
go vet ./...
go test -run '^$' -bench '^BenchmarkIngress$' -benchmem -count=3 ./reading
node --experimental-strip-types --disable-warning=ExperimentalWarning --test frontend/test/*.test.mjs
```

在 macOS 图形会话运行以下命令。每轮输出目录需尚未存在。测试会打开真实 Wails 窗口并截取指定进程的原生窗口，屏幕截图须得到 macOS 授权。脚本默认阻止外网连接，允许本机回环。它会用独立 Socket 进程模拟上游，观测退出并清理两个实验进程。

```sh
caffeinate -di /usr/bin/python3 -B tools/stream-check.py "$SPIKE_DATA" "$RUN_ROOT/soak" --rate 2 --count 3601 --seconds 1809
/usr/bin/python3 -B tools/stream-check.py "$SPIKE_DATA" "$RUN_ROOT/fast" --rate 10 --count 120 --seconds 14
/usr/bin/python3 -B tools/stream-check.py "$SPIKE_DATA" "$RUN_ROOT/burst" --rate 100 --count 1200 --seconds 14 --burst
/usr/bin/python3 -B tools/stream-check.py "$SPIKE_DATA" "$RUN_ROOT/extreme" --rate 1000 --count 12000 --seconds 14 --burst
/usr/bin/python3 -B tools/stream-check.py "$SPIKE_DATA" "$RUN_ROOT/live" --mode live --narrow
/usr/bin/python3 -B tools/stream_results.py "$RUN_ROOT/soak" --min-source-seconds 1800
```

严格对账要求低速档的每个合成标记都有稳定显示样本。如果系统桌面环境暂停双 rAF 采样，先保留脚本报告的样本缺口，再用 `stream_results.py --allow-partial-paint --min-source-seconds 1800` 获取明确标记为覆盖不全的诊断汇总。发布、接收、React 提交、资源采样和真实连接关闭的断言仍会执行。若长跑已达到持续时间且只落盘阶段快照，可再加 `--checkpoint`。该汇总会标明未验收正常关窗，适合保留实测经过而不将完整流程判为通过。

`live` 路径会写入合成收藏。复现 Spike 01 的保存和重开回归时，给原生测试脚本传另一份实验数据目录。此路径按已保存的原文、候选、读音及义项验证，不依赖网络。

```sh
go build -trimpath -tags production -o bin/reader .
bash tools/native-check.sh exercise "$REGRESSION_DATA" "$RUN_ROOT/regression"
bash tools/native-check.sh reopen "$REGRESSION_DATA" "$RUN_ROOT/reopen"
```

## Windows x64 构建

沿用编好的前端。将实验程序、发布者及实验索引通过本地方式复制到 Windows 机器，在独立目录运行并传入 `-data`。实际 Windows 联调顺序见 [报告末尾](REPORT-SPIKE02.md#windows-实机清单待验证)。

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -tags production -ldflags "-H windowsgui" -o bin/reader02-windows-x64.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o bin/publisher-windows-x64.exe ./cmd/publisher
```

索引、收藏库、编译产物和上游快照保留本地。仓库中的运行记录只含合成原文、测试计数和测量值。
