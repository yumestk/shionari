# Windows 复验步骤

在独立工作树执行。使用普通用户、合成文件和可丢弃的数据库。命令从仓库根目录运行。本轮 Windows x64 26H2 26300.10251，WebView2 159.0.4402.55，Go 1.26.12，Node 24.14.0，npm 11.9.0，Python 3.13.2。主机 16 个逻辑处理器。系统权限、时间、时区、显示和电源设置均未改动。

## 1. 先复现备份阻断

[行尾对照脚本](schema_eol.py)读取当前 HEAD 的内部包与模块文件。仅在临时副本改变迁移 SQL 行尾，不修改 Git 配置或工作树。脚本执行仓库现有测试，检查实际运行名、跳过和失败。当前实测为 Windows，脚本未调用 Windows 专用接口。使用 Go 1.26 与 Python 3.11 以上。

```powershell
$qa = 'docs/qa/windows-release-1217'
git rev-parse HEAD
git ls-files --eol internal/storage/migrations
python "$qa/schema_eol.py"
$LASTEXITCODE
```

基线预期退出 1。LF 全过，CRLF 拒绝原版 v7 ZIP，同构建 v8 往返仍通过。单次最短复现为 CRLF 检出后运行以下命令。

```powershell
go test -count=1 -v ./internal/backup -run '^TestRealPhase6BV7BackupMigration$'
```

用[集成历史目录](../release-integration-02/evidence/fixtures)复核真实影响。分别解压 v7、v8 原件，每次只在新副本上操作。

1. 用 LF 与 CRLF 两个构建各对一份独立副本启动两次。进程级设置 SHIONARI_DATA_DIR 指向该副本，APPDATA 指向独立的空目录。每次关窗后运行原有 [compare-legacy.py](../release-integration-02/evidence/fixtures/compare-legacy.py)，输入原件与当前目录。不要对生产库运行。
2. 打开设置中的数据管理，创建新的外部 ZIP，记录是否成功。再在空库预检 [v7 ZIP](../../../internal/backup/testdata/phase6b-v7.zip)。核对原件哈希。
3. 分别用两构建创建各自的新库与 ZIP。用 CRLF 构建打开 LF 历史库，选择 CRLF 新 ZIP，先看预览，再确认完整替换。反方向重复。失败后对比作品行和 .shionari-active。核对时查询 sqlite_schema 中非空 SQL，按名称对齐，再仅在内存中把 CRLF 换为 LF。不能将这种诊断比较当作放宽归档校验的实现方案。
4. 另测与构建匹配的新库。系统另存为确认之后、应用内确认覆盖之前，用 [IO.File]::Open($zip,'Open','Read','None') 持有隔离 ZIP。确认失败，finally 释放后复算 SHA-256。解除占用再次覆盖，预检和恢复后把回退包导到另一隔离库。检查 manifest 的条目集合、长度和 SHA-256，独立执行 integrity_check 和 foreign_key_check。见[实测](evidence/archive.jsonl)。

## 2. 构建 Windows 产物

遵循[开发端资源生成参数](../../development.md)。在新工作树中执行。不要复用历史包内同名 EXE。验收目录留在仓库外。

```powershell
$out = New-Item -ItemType Directory (Join-Path $env:TEMP ("shionari-build-" + [guid]::NewGuid()))
$env:CGO_ENABLED = '0'
$env:GOARCH = 'amd64'
npm.cmd --prefix frontend ci --no-audit --no-fund
npm.cmd --prefix frontend test
npm.cmd --prefix frontend run build
go mod verify
wails3 generate syso -arch amd64 -icon build/windows/icon.ico -manifest build/windows/shionari.exe.manifest -info build/windows/info.json -out shionari_windows_amd64.syso
go build -buildvcs=true -trimpath -tags production -ldflags="-s -w -H windowsgui" -o "$out/shionari.exe" .
go build -trimpath -ldflags="-s -w -H windowsgui" -o "$out/launch-fixture-x64.exe" ./cmd/launch-fixture
$env:GOARCH = '386'
go build -trimpath -ldflags="-s -w -H windowsgui" -o "$out/launch-fixture-x86.exe" ./cmd/launch-fixture
$env:GOARCH = 'amd64'
$env:SHIONARI_FIXTURES = $out.FullName
$env:SHIONARI_DATA_DIR = Join-Path $out 'isolated'
go test -p 4 -count=1 -v ./...
```

本机临时 Go ZIP 的 SHA-256 为 9c7ccefaccc9865cc5493fb02f6eddc053d45acbc6e86f30ab6c400613d7fcf4，与官方清单相符。模块经 go.sum 与 go mod verify 核验。npm 首次跳过可选原生包，按锁文件下载 lightningcss-win32-x64-msvc 1.33.0，核验 SHA-512 后解入 node_modules，生产前端构建成功。[前端测试](evidence/frontend.log)

本机无 Wails CLI。直接用 windres 嵌入原始 XML 的试验构建因三段版本号被 Windows 拒绝，错误码 14001。该构建已排除。本轮实际使用 Wails v3.1.0 模块的 internal/commands/syso.go，复制到单独目录，只将包名改为 main，提供 DisableFooter 布尔变量及调用 GenerateSyso 的入口，沿用该模块 go.mod、go.sum 和上面五项参数。winres v0.3.1 解析清单后生成资源。虽然传入 buildvcs=true，本地 go version -m 未显示 vcs.revision，依据构建前的干净 HEAD、产物指纹和独立副本的同哈希交叉核对。无法仅凭文件名确认最终发行包。

全仓测试设置两种架构的 fixture 目录，否则原生测试可能直接跳过。唯一预期跳过为仅供子进程调用的 TestNativeManagerHelper。实测源为 api-ms-win-core-realtime-l1-1-1.dll。系统休眠没有实测。TestPlayClockAndJobLifetime 中的休眠场景使用模拟时钟。[日志](evidence/go-windows.log)

## 3. 对无插桩 EXE 执行原生计时复验

[原生脚本](native.py)需要 Windows、Python、pywin32、psutil、Windows PowerShell 和系统 UI Automation。只传本次从仓库构建的可信 EXE。脚本专用非前台桌面，不切换输入桌面。每个用例新建数据根并按进程隔离 APPDATA。只强退当前脚本直接创建的管理器。合成叶可自行超时退出。短命 WebView2 派生进程延迟释放目录时，清理报错按工具失败排查。

```powershell
python "$qa/native.py" "$out/shionari.exe" "$out/launch-fixture-x86.exe"
$LASTEXITCODE
python -B "$qa/check_oracle.py"
```

正常用例要求入口退出、叶在原 Job 内、时长只记一次且占位解除。短时误差带为少计最多 1,600 ms，多计最多 250 ms，后者容许启动器到叶创建的差。管理器重启独立检查 11 秒观测窗。该版返回 1，查看具体 issues 区分产品判据和脚本异常。账本元组依次为所有者 PID、开始 UTC 毫秒、最后确认 UTC 毫秒、结束原因和段合计毫秒。进程创建与退出为原始 FILETIME，两者相减除以 10,000。检查成员后立即关闭 Job 查询句柄，不能让验证工具在管理器退出时额外保活具名对象。

[反向检查](check_oracle.py)在内存中改变已采集的正常样本，要求重复、丢失、重启改写和孤立占位都触发错误。[结果](evidence/oracle.log)只证明判定逻辑，产品行为来自[实际运行](evidence/native.jsonl)。对于双实例接续，确保第二实例在第一实例关闭前已显示游戏运行中。对比同一叶、同一 token、两个时段不重叠。解除占位前必须确认合成叶真正退出。

## 4. 重放助手独存

在独立合成目录以 MinGW gcc.exe -mwindows 编译 [scene.c](scene.c)，链接 -luser32，生成 scene.exe。复制本轮 x64 fixture 到该目录，命名为 assistant.exe。只使用新建目录。把 fixture.json 写成 ASCII 的 `{"Depth":0,"Seconds":35}`。绝对路径作为作品入口，工作目录由应用设置。

1. 先不创建 after.txt。通过首页继续故事启动。按 launches.root_pid 和 root_created 校验游戏进程句柄。窗口 A、无窗口、窗口 B 应只有一个会话。用 GetProcessTimes 读取实际创建、退出时间。
2. 在新的同构目录放置空 after.txt。游戏主进程将在退出前启动没有游戏功能的助手。主进程退出后核对 started-*-0.json 对应 PID 的镜像与 IsProcessInJob。仅保持进程句柄。
3. 分别在主进程退出后约 6.5 秒和 11.5 秒观察 SQLite，再在该合成目录创建 release-加上本次 Group 的空文件。核对叶退出、占位清理、会话结束原因和段合计。每次使用新库、独立目录。[生产数据](evidence/scene.jsonl)

## 5. 理解窗口、归档和性能证据

生产版用于真实启动、生产计时三组、助手实验和历史库首启重启。额外的可观测构建仅在临时 Wails 依赖副本 pkg/application/webview_window_windows.go 设置 DataPath 前追加 WebView2 参数 --remote-debugging-port=0，通过独立 modfile 指向此副本。业务、前端和存储逻辑不改。该参数只供私有桌面的隔离应用在本机观测，未用于生产版。Wails 自带加载器清空 WEBVIEW2_* 覆盖。最初两次生产启动探测使用了默认 WebView 缓存目录，应用库始终通过 SHIONARI_DATA_DIR 隔离。之后按进程另设 APPDATA，并通过设置页目录、SQLite 唯一作品和重开记录验证隔离。

通过 WebView2 读取实际 DOM 并触发表单、导航和按钮。文件选择经过真实 Win32 对话框，定向发送文件名和确认或取消，系统覆盖询问使用其原生按钮。未替换文件选择返回值。最初控制器未处理系统覆盖询问而超时，补上后重跑整条路径。此方式不证明前台鼠标、实体键盘或系统候选窗体验。输入试验用 WebView2 的 imeSetComposition 和 insertText，预览取消用 Escape。小窗检查滚动后按钮中心命中。[小窗](evidence/layout.jsonl)

性能每个规模依次放入 n 部作品、m 条完整日期记录。标题为“合成 ”接从 1 起的序号，创建毫秒为 1700000000000 加序号。第 i 条记录从 0 起，作品号为 i mod n 加 1，日期为 2026-11-30 减去 (i mod n) mod 300 天，每条一分钟。偶数作品挂一张相同内容的 300 × 420 PNG，路径不同。序号除以三余一的作品使用同一合成 x86 EXE 的不同本地硬链接，余二使用不存在的路径，其余不配路径。先用 SQLite 复核计数和分钟总量。

三档按小到大、大到小交替五轮。每次新 WebView 配置，未清系统文件缓存。用宿主单调计时，首页从创建进程至标题出现，游戏库从导航到卡片数、最近添加首项、可启动按钮数及非零布局宽度正确，排序从选择最近游玩至首项变为对应编号，档案从导航至总数和首条历史完成布局。轮询间隔 10 ms，首页 50 ms，包含观测开销。测量不含最后一帧呈现。该组合的规模与集成报告一致，内容和计时终点有差异，不能据此比较系统快慢。

复核时遵循 Prove It Works，要求无观测参数的实际 EXE 重放关键计时问题。Test Behavior, Not Implementation 使计时判据取自进程句柄和独立 SQLite 读取。Build the Lever 用两个复验脚本保留发现。Explain the Number 限制性能结论到实际判定完成的界面操作。本次无可用的跨厂商审查模型和 Cursor 专用审查工具，争议点用本机对照实验复核。
