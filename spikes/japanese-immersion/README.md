# Shionari Japanese Immersion Spike 01

当前原型与实时接入的复现命令见 [Spike 02](README-SPIKE02.md)。以下保留 Spike 01 的固定输入、评测口径与历史运行路径。

独立实验模块。阅读窗只访问指定实验目录的词典与收藏 SQLite。默认目录为系统用户配置目录下的 `ShionariImmersionSpike01`。临时数据、词典、索引和二进制均由操作者保管。

## 固定输入及许可

- JMdict 日英传统 XML，头部生成日期 2026-12-12。官方 HTTPS 下载地址为 [EDRDG 英语快照](https://www.edrdg.org/pub/Nihongo/JMdict_e.gz)。本次归档 gzip 10,642,493 字节，解压 XML 63,459,843 字节。SHA-256 为 `d2bc42d5e1d109e498f1c315e3b3312228e5a8b94e28dddc3c72379051210463`。官网会更新同名文件，复现本报告时应使用哈希匹配的本地快照。新版本也可构建，但应另记哈希和结果。
- JMdict © Electronic Dictionary Research and Development Group，CC BY-SA 4.0。SQLite 和 Yomitan 对照 ZIP 均为 JMdict 派生数据。实验不随 Git 分发。将来分发时，与派生数据一起保留原始来源、版权、许可及改动说明。 [EDRDG 许可](https://www.edrdg.org/edrdg/licence.html)
- Kagome 固定在 `8e4345425ac4ba492d06b0ab91a0392c1361bf10`，Go 模块伪版本见 `go.mod`。用 `kagome-dict/ipa v1.2.7`。代码和封装为 MIT，IPADIC 数据有独立 NAIST／ICOT 条件。分发任何二进制前保留对应公告。 [Kagome 许可](https://github.com/ikawaha/kagome/blob/8e4345425ac4ba492d06b0ab91a0392c1361bf10/LICENSE) · [IPADIC 公告](https://github.com/ikawaha/kagome-dict/blob/9a521be947bb872248a98be1e1d819dae3ef3e4f/ipa/NOTICE.txt)
- Wails `v3.1.0`、React 和 SQLite 由本实验的模块及锁文件固定。Yomitan 只在独立 Chromium profile 运行上游扩展，实验仓库仅含调用工具。 [Yomitan 官方发布](https://github.com/yomidevs/yomitan/releases/tag/26.11.25.0)

## 构建与运行

本目录需要 Go 1.26+、Node 22+。macOS 原生构建使用当前 Xcode Command Line Tools。先构建前端，再构建嵌入静态文件的窗口程序。

```sh
mkdir -p data bin
curl -fL https://www.edrdg.org/pub/Nihongo/JMdict_e.gz -o data/JMdict_e.gz
shasum -a 256 data/JMdict_e.gz
(cd frontend && npm ci && npm run build)
go build -o bin/lab ./cmd/lab
bin/lab build -input data/JMdict_e.gz -index data/jmdict.sqlite
go build -tags production -o bin/reader .
bin/reader -data "$PWD/data"
```

词典构建在同目录临时文件里执行，成功后置换索引。更新索引前退出试验窗口。打开文件支持 64 KiB 内的 UTF-8 纯文本。每行作为一条原文，换行用于分句，首句之后可点击「下一句」。模拟对白使用原创固定文本。阅读正文支持悬停、点击及 Tab 聚焦后用方向键移动、Enter 查词、Esc 关闭。注音由分词器提供，作为对照开关。收藏写入独立 `immersion-saved.sqlite`，短历史只在内存保留。

```sh
go test ./...
go test -race ./lookup
go vet ./...
bin/lab lookup -text '窓の外で、雨音がした。' -position 7
bin/lab eval -split dev
bin/lab eval -split holdout
/usr/bin/time -l bin/lab bench -backend sqlite -queries 2000
/usr/bin/time -l bin/lab bench -backend memory -queries 2000
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags production -ldflags '-H windowsgui' -o bin/reader-windows-amd64.exe .
```

`lookup -position` 从零起算，单位是 JS UTF-16，定位到字符起点。评测工具从原创 TSV 自动推导位置和范围，保留集单独运行。原始保留记录可通过 `-entry-ids ''` 重现原标注口径。追加的 `corpus/entry-ids.tsv` 给有歧义的词指定条目 ID。当前排序实现没有读取评测文件。

## 实机与外部对照

```sh
tools/native-check.sh exercise "$PWD/data" "$PWD/data/wide"
tools/native-check.sh reopen "$PWD/data" "$PWD/data/reopen" narrow
```

脚本需要 macOS GUI 会话与屏幕录制权限，启动该进程专用的网络拒绝规则，用合成输入驱动实际 WKWebView 的 React 和 Wails IPC。脚本抓取同 PID 的原生窗口。测试输出为通过双 requestAnimationFrame 近似的呈现时刻，以及 IPC 往返，不是显示硬件计时。

Yomitan 对照使用固定版 `yomitan-chrome-playwright.zip`，SHA-256 `96539345ff86e780e3481660a25e75cef666e62843942fd974f1ab9bc440bcfb`。解压到临时位置，从同一词典索引生成仅用于对照的格式，离线导入隔离的 Chromium profile。转换保留写法和读音限制、英文义项、日语活用类别和词条序号，未带入频率词典和全部富文本元数据。

```sh
python3 tools/yomitan-fixture.py data/jmdict.sqlite data/yomitan-fixture.zip
PLAYWRIGHT_MODULE=/path/to/playwright/index.mjs node tools/yomitan-baseline.mjs /path/to/extracted-extension data/yomitan-fixture.zip data/yomitan-holdout.json
```

对照依赖独立安装的 Playwright 及其 Chromium，工具在 profile 里加载该版本原有的 DictionaryImporter、IndexedDB 和扫描器调用的 Translator。分别从真实标注指向位置和人工标注词首取输入。词首结果用于剥离词内定位差异。对照不会修改用户已有的浏览器扩展或配置。

详细结论与实测边界见 [实验报告](REPORT.md)，原始小型证据见 [evidence](evidence/)。
