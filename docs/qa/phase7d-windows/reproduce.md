# Windows 复核说明

## 先看证据

在本分支根目录运行 `python -B docs/qa/phase7d-windows/audit.py`。只用标准库。默认核查固定证据和预期反例，退出 0 表示复现了记录中的问题。加 `--gate` 遇到反例退出 1。脚本用重叠的两段和超量入账验证拒绝逻辑。它不能替代产品重测。

- [roles.jsonl](evidence/roles.jsonl) 中 old 是普通版，sim 是候选首次，extra 加持子进程句柄，recheck 含历史源码，published 是将交付工具复制到新的外部目录再跑。archive 使用最终脚本和 git archive 提取的旧版工具再次复跑。事件名后缀 8 表示普通版，其余为候选。每次独立新建库。早期记录不含 children，复测补齐。root_life、children 中的 [相对创建时间, 寿命] 来自 GetProcessTimes，单位 ms。Job 成员数和窗口按约 130 ms 轮询，windows 为 [属于根, 客户区宽, 高]。短命进程可能未采到，关闭过渡时也可能出现 Job 数与句柄状态相差一帧。
- [samples.jsonl](evidence/samples.jsonl) 的 V 为可见桌面。win 为 [本次窗口序号, 是否 #32770, 外框宽, 高]。profile 为重定向检查通过数。ms 相对于入口创建时刻，life 使用进程句柄，gap 为连续采样的最大单调间隔。每次状态变化才输出。WM_CLOSE 请求和二次启动有单独事件。DM7 最后一条另用新浏览器目录读取同一测试库。标题和错误原因由人工核对，仅保留分类。
- [recovery.jsonl](evidence/recovery.jsonl) 和 [window.jsonl](evidence/window.jsonl) 中 live 仅列本次作品编号。ledger 按会话为 [作品号, 开始, 最后确认, 结束原因, 片段入账合计]，时间相对于单次入口或多作品第一个入口。launches 为 [作品号, stopped, epoch, floor_ms, 目标 PID 和创建时间均等于根]，v8 只保留作品号。floor_ms 是单调时钟下界，不能与 UTC 或时长相加。账本取自活动代只读 SQLite。未持有跨查询快照，以稳定状态和结算后复读为准。
- [library.jsonl](evidence/library.jsonl) 的摘要是排序 JSON 逻辑数据的 SHA-256，含封面摘要和去除 v9 表名前缀后的序列。v7 初态缺手工表，升级后的摘要与 v8 初态不同是预期的。以逐行核对和相同来源的回读为准。cut 的 UI 表示错误窗口仍在，另验库版本和内容。junction 在隔离根目录同级创建指向合成库的目录联接点，经别名启动，UI 报路径或文件不独立。
- [checks.txt](evidence/checks.txt) 为白名单摘录。full 和 full additional 来自原入口，launch、one 是包级和单测重跑，gui 为 GUI 夹具，no-pipe 和 overlay 为仅替换测试输出的诊断。嵌套同名单测 PASS 是管理器子进程结果。保留父进程 FAIL。旧夹具缺 VisibleWindow 所致的一次排查超时不计入对照。

## 原生环境

Windows 11 x64 26H2 26300.10251，普通交互会话。Go 1.26.12、Node 24.14.0、npm 11.9、Python 3.13.2、pywin32、psutil、MinGW GCC、.NET Framework 4 UI Automation、WebView2。固定源码迁移文件检出为 CRLF。npm ci、前端构建、22 项前端测试、单 worker 的 13 项浏览器测试、两套行尾矩阵、普通 Go 测试均通过。浏览器使用模拟 IPC。候选 vet 通过后原生门禁失败。未用旧版夹具的通过情况替代候选检查。

| 二进制 | 来源和标签 | 本机 SHA-256 |
| --- | --- | --- |
| normal.exe | 1e59e49 production | 272EBFF090770A565125784D9586082B83C8B2461064DA630C060A01243BDD1C |
| QA.exe | 1e59e49 production,phase7qa | 3906C6EDD87D2F911C170F96ABFC1824699EE86EE546CB671ABDABFFC6965EDB |
| W1.exe | c8005a726898b8ffe3df73b84684754cdd98b36a production | F55E6649CCA48CD07BF3C744D3281CA26B9B42F9B559559DF6EF87669133CBCD |

## 重跑合成实验

在独立检出中先遵循[开发交接](https://github.com/yumestk/shionari/blob/12ca468bfa5ece895f48fba3fe6204cf8af0a4dc/docs/qa/phase7/windows.md)固定 SHA 干净构建。原门禁单独留存。诊断实验允许继续，结果不得覆盖失败。以下命令从固定源码根运行，PowerShell 中先设置 `$reports` 指向验收分支本目录的绝对路径。仅使用自己新建的临时文件夹。W1 和前次工具通过 git archive 提取。此处从仓库历史复用进程与 Job 观察函数，不运行旧脚本主程序。

```powershell
$ErrorActionPreference = 'Stop'
if ((git rev-parse HEAD) -ne '1e59e49d07d0c2c64623205eb239169dab05028e') { throw 'source mismatch' }
function Invoke-CheckedBuild([scriptblock]$Action) {
    & $Action
    if ($LASTEXITCODE -ne 0) { throw "Failed $Action" }
}
$t = Join-Path $env:TEMP ('p7d-' + [guid]::NewGuid().ToString('N'))
$env:P7PREV = Join-Path $t 'previous'
$w1 = Join-Path $t 'w1src'
New-Item -ItemType Directory -Path $t,$env:P7PREV,$w1 | Out-Null
Copy-Item "$reports\tools\*" -Destination $t
$env:GOWORK = 'off'
$env:GOFLAGS = ''
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
$env:PYTHONUTF8 = '1'
$env:SHIONARI_DATA_DIR = Join-Path $t 'guard'
Invoke-CheckedBuild { git archive --format=tar -o "$t\prev.tar" b2327a3c4d618773055d5197795e87d10f3fb2ab docs/qa/windows-release-1217 spikes/windows-lifecycle }
Invoke-CheckedBuild { tar.exe -xf "$t\prev.tar" -C $env:P7PREV }
Invoke-CheckedBuild { git archive --format=tar -o "$t\w1.tar" c8005a726898b8ffe3df73b84684754cdd98b36a }
Invoke-CheckedBuild { tar.exe -xf "$t\w1.tar" -C $w1 }
Push-Location $w1
try {
    Invoke-CheckedBuild { npm.cmd --prefix frontend ci }
    Invoke-CheckedBuild { npm.cmd --prefix frontend run build }
    Invoke-CheckedBuild { go build -tags production -ldflags '-H windowsgui' -o "$t\W1.exe" . }
} finally { Pop-Location }
Invoke-CheckedBuild { go build -tags production -ldflags '-H windowsgui' -o "$t\normal.exe" . }
Invoke-CheckedBuild { go build -tags 'production,phase7qa' -ldflags '-H windowsgui' -o "$t\QA.exe" . }
Invoke-CheckedBuild { go build -ldflags '-H windowsgui' -o "$t\fixture.exe" ./cmd/launch-fixture }
Invoke-CheckedBuild { gcc -O2 -Wall -Werror -mwindows "$t\roles.c" -o "$t\roles.exe" -luser32 }
Invoke-CheckedBuild { gcc -O2 -mwindows "$env:P7PREV\docs\qa\windows-release-1217\scene.c" -o "$t\scene.exe" -luser32 }
$fx = "$env:windir\Microsoft.NET\Framework64\v4.0.30319"
Invoke-CheckedBuild { & "$fx\csc.exe" /nologo /target:winexe /out:"$t\uia.exe" /r:"$fx\WPF\UIAutomationClient.dll" /r:"$fx\WPF\UIAutomationTypes.dll" /r:"$fx\WPF\WindowsBase.dll" "$t\uia.cs" }
```

脚本均在临时目录为每例生成独立合成库和用户目录，候选标记为 synthetic。运行目录保持为固定源码根以便读取历史夹具。使用私有桌面，不需要用户真实游戏。每项独立留存标准输出。UI 时序异常时保留失败，检查是否加载、是否命中预期按钮后仅重跑该项。无断言报错只说明取得了数据，仍需对账。

```powershell
python -B "$t\sim.py" survivor handoff scene scene8
python -B "$t\sim.py" direct gap early late relay small abort scenehelper
python -B "$t\sim.py" survivor8 handoff8 early8 late8 relay8 small8
python -B "$t\recover.py" hold lost mismatch
python -B "$t\replace.py"
python -B "$t\multi.py"
python -B "$t\locks.py" maintenance edit save
python -B "$t\history.py" upgrade v7-lf v7-crlf v8-lf v8-crlf
python -B "$t\history.py" roundtrip v8-lf v7-lf v7-crlf v8-crlf
python -B "$t\backup.py"
python -B "$t\cut.py" marker writer busy share hard zip
```

**门禁差分。** 先记录 `node scripts/verify-phase7.mjs`。使用同一源码默认控制台构建的 launch-fixture-x64.exe 和 x86 夹具。测试覆盖文件只写临时目录，不改正式源码。最后一项改用 GUI 夹具时仅运行 x64 单测。

```powershell
$env:SHIONARI_FIXTURES = $t
Invoke-CheckedBuild { go build -o "$t\launch-fixture-x64.exe" ./cmd/launch-fixture }
$env:GOARCH = '386'
Invoke-CheckedBuild { go build -o "$t\launch-fixture-x86.exe" ./cmd/launch-fixture }
$env:GOARCH = 'amd64'
go test -count=1 -v -tags phase7qa -run '^TestNativeDirectEntry$' ./internal/launch
$overlay = python -B "$t\overlay.py"
go test -overlay $overlay -count=2 -v -tags phase7qa -run '^TestNativeDirectEntry$' ./internal/launch
go test -overlay $overlay -count=1 -tags phase7qa ./...
$env:SHIONARI_FIXTURES = Join-Path $t 'gui'
New-Item -ItemType Directory $env:SHIONARI_FIXTURES | Out-Null
Copy-Item "$t\fixture.exe" "$env:SHIONARI_FIXTURES\launch-fixture-x64.exe"
go test -count=1 -v -tags phase7qa -run '^TestNativeDirectEntry$' ./internal/launch
```

**真实桌面仅在获准独占后操作。** 用开发交接中独立合成入口，等首个持久点，最小化后双击同一候选，确认原窗恢复。X 后在溢出区用原窗口 HWND 和 UID 1 调用 Shell_NotifyIconGetRect，核对宿主和命中位置，左击恢复。在管理器前台按 Alt+F4，右击原图标，核对菜单所属 PID，选择“退出并停止本库当前计时”。第二轮在右击前用独立 SQLite 连接 BEGIN IMMEDIATE，持有到窗口恢复报错，回滚后从设置重试。记录游戏进程句柄、窗口可见性、管理器退出与活动代账本。禁止照抄桌面坐标。重启 Explorer、注销、睡眠及系统时钟变更需单独授权。

**实游需单独沿用授权与隔离前提。** 参照[先前流程](https://github.com/yumestk/shionari/blob/b2327a3c4d618773055d5197795e87d10f3fb2ab/docs/qa/windows-real-1218/README.md)。将副本的单一获准入口作为唯一作品，先私有桌面复测 D 的失败，不重试。可见桌面逐个运行 F、E、D。E 在标题关闭管理器，至少观察两次写点，再二次启动唤回，关窗后从游戏正常退出。游戏采样约 90 ms，持有根句柄核对 PID、创建时间与路径，同步读取 Job、窗口与活动代。重开后再读。此处没有随附入口、资源、存档、屏幕图像或自动点击脚本。
