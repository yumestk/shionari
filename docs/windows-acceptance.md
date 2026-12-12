# Windows x64 人工验收

从 [GitHub 预发布](https://github.com/yumestk/shionari/releases/tag/phase-0.5-windows-validation) 下载 Windows 测试包并解压到新目录，也可按 [Job Object 构建说明](../spikes/README.md)和 [Wails 构建说明](../spikes/wails/README.md)自建产物并放在同一目录，在该目录打开普通权限 PowerShell。任选 Windows 11 x64 测试机，保持系统防护和现有策略。两项探针均随包提供可执行文件，目标机器无需 Go、Node.js 或 NSIS。Wails 应用需要系统 WebView2 Runtime。

记录 Windows 版本、WebView2 版本、步骤及首条错误。优先测普通权限下的典型桌面环境。若由 CI 或沙箱启动，顺带记录该环境，因为外层 Job 可影响进程归属。

## 01 · Windows Job Object

同目录保留 `job-probe-x64.exe` 和 `job-fixture-x86.exe`。后者由主程序调度。

```powershell
.\job-probe-x64.exe -test.v '-test.run=^(TestJobTracking|TestManagerCrash|TestJobIsolation)$' -test.count=1
$LASTEXITCODE
```

预期看到以下用例均为 `PASS`，最后是 `PASS` 和退出码 `0`。耗时、输出顺序和测试进程 ID 可不同。任一 `FAIL`、超时、缺少用例或非零退出码均视为失败。

| 用例 | 程序检查 |
| --- | --- |
| `TestJobTracking/game` | 直属进程在 Job 内，收到受控文件信号后成功退出，Job 计数为零。 |
| `TestJobTracking/launcher` | 启动器已结束而 Job 仍保有一个活进程；释放游戏后归零。 |
| `TestJobTracking/missing` | 不存在的 EXE 返回 `ERROR_FILE_NOT_FOUND`，Job 为空。 |
| `TestJobTracking/x86` | 用 PE 头确认子程序为 x86；x64 主程序将其加入 Job，按信号正常结束。 |
| `TestManagerCrash` | 主程序强制结束自己启动的模拟管理器并等其退出；游戏此后仍能应答。 |
| `TestJobIsolation` | 终止 Job A 后，Job B 的进程仍存活，接到信号后正常退出。 |

首轮通过后可将 `-test.count=1` 改为 `-test.count=10` 检查间歇性问题。每次只操作新建的测试进程和临时标记文件，崩溃用例中的测试子进程最长等候 30 秒。

## 02 · Wails 与 SQLite

先用便携 EXE 验证，再验证安装包。初次测试用独立数据目录，以便清楚区分当前运行的测试记录。请在同一个 PowerShell 里执行两次启动。

```powershell
$env:GALGAME_SPIKE_DATA_DIR = Join-Path $env:TEMP ("GalgamePhase05-" + [guid]::NewGuid())
Start-Process -FilePath .\wails-spike.exe -Wait
# 关闭首轮窗口后，在同一 PowerShell 重开
Start-Process -FilePath .\wails-spike.exe -Wait
```

| 操作 | 通过条件 |
| --- | --- |
| 启动 | 出现 `Galgame Phase 0.5 Spike` 窗口，四项验证按钮及写入按钮可操作。 |
| 先点「读取 SQLite」 | 返回 `platform: windows/amd64`、当前数据目录内 `probe.sqlite` 和空 `records`。 |
| 输入 `phase05 日本語`，点「写入 SQLite」 | 结果含数字 `id` 及原样 `text`；点读取时出现这条记录。 |
| 点「触发 Go 错误」 | Go Promise 返回错误，界面显示 `EMPTY_TEXT` 和 `Test text is required`。再次读取没有新增记录。 |
| 点「发送 Go 事件」 | 「前端收到的事件」显示 `GO_EVENT_OK`。该字段来自事件监听。 |
| 点「选择文件」，选一个自建文本文件 | 返回其完整路径和 `cancelled: false`。再打开并取消，返回空路径和 `cancelled: true`。 |
| 最小化再还原，关闭窗口 | 还原后仍可操作；关闭后 PowerShell 的 `Start-Process -Wait` 返回。 |
| 重开、点「读取 SQLite」 | 保留同一 `id` 和 `phase05 日本語`，数据库路径与首轮相同。 |

如便携 EXE 缺少 WebView2，请记录。目标机可通过 Microsoft Evergreen Standalone Installer 预装运行时，安装包自带的安装引导在缺运行时时通常需要联网。同机已有运行时时可断网重跑 Wails 项，确认本地功能。验收包未做 Authenticode 签名，若系统或组织策略拦截，记录此条件并换到允许该测试产物的验收环境。 [Microsoft WebView2 分发](https://learn.microsoft.com/en-us/microsoft-edge/webview2/concepts/distribution)

## 03 · 安装与卸载

1. 对照同目录的 `SHA256SUMS.txt`，可用 `Get-FileHash -Algorithm SHA256 .\wails-spike-amd64-installer.exe` 核对。
2. 运行 `.\wails-spike-amd64-installer.exe`，保留默认的专用安装目录，按向导完成当前用户安装。在开始菜单启动 `Galgame Phase 0.5 Spike`。
3. 使用安装版重复「读取、写入、退出、重开、读取」。从开始菜单启动时会使用默认数据目录，界面应显示 `%APPDATA%\GalgamePhase05Spike\probe.sqlite` 的实际展开路径。
4. 从 Windows 的已安装应用中卸载，检查开始菜单入口和安装文件被移除。本地测试数据库供人工核查，卸载后若仍存在，可按界面记录的路径单独清理。

如果安装器顺利结束但开始菜单无法启动，或装机后写入／重启回读失败，记录为安装分发失败，保留错误和所用文件哈希。窗口和 SQLite 测试均通过后，把 Windows 结果回填到 [Windows QA 交接](validation.md)。

## Phase 4C · 真实本地 Galgame 兼容性验收

本阶段延期至 Phase 5 完成后的用户人工使用测试，仍待验收。以届时交付的 Windows 版本为准。现有测试基线为已通过 Phase 4B 实机复验的 [Windows x64 时钟修复包](https://github.com/yumestk/shionari/releases/tag/phase-4b-windows-clock-fix)。用普通用户桌面会话、独立 `SHIONARI_DATA_DIR` 和自己有权运行的真实本地样本。先从资源管理器直接启动各入口，确认该样本在同一环境可正常使用并正常退出。若游戏需要写存档，使用测试槽位或有条件时使用隔离副本。报告中只记录必要的样本版本及路径特征，不提交游戏文件、存档或私人路径。

| 样本 | 操作 | 通过条件 |
| --- | --- | --- |
| 普通本地 EXE | 在游戏库配置游戏入口并启动，进入可游玩界面后保持至少两个检查点，再从游戏菜单退出。 | 界面显示运行中，SQLite 有一条开放会话及递增的已确认时长；退出后进程归零，占位清除，历史以 `job_empty` 结算。 |
| 32 位旧游戏 | 先核对入口或实际游戏进程为 x86，使用同一正常启动与退出流程。 | 在 Windows x64 上可以正常进入游戏，记录非零已确认时长并结算；记录验证的究竟是启动器还是游戏本体的架构。 |
| Unicode 安装路径 | 选用已能直接运行且安装路径包含中文或日文与空格的样本，从 Shionari 配置原路径。 | 路径保存与重开回读一致，实际启动的是该入口，使用原 EXE 目录作为默认工作目录，结束后正常结算。 |
| 汉化启动器派生子进程 | 配置真实汉化启动器，确认它派生出实际游戏。记录根进程、真实游戏进程和 Job 成员身份，等待启动器退出后继续游玩，再正常退出游戏。 | 根退出、游戏子进程仍在原 Job 时继续显示运行中并更新时长。同一个 Job 只累计一份时长，最后游戏退出后才清除占位并结算。 |

至少对一个成功样本复验重复点击启动、管理器正常关窗后的游戏存活及重开后的状态。重复点击只允许一个启动组。重开能观察原 Job 时，允许以新会话接续可信时长。原 Job 失联时应显示跟踪中断，保留已确认时长；确认游戏和启动器均已退出后才能人工解除，按中断语义处理。验证过程中使用游戏自身的退出操作。PID 须结合启动时间和镜像路径核对，同名进程不能作为归属证据。

按 [Phase 4B 的 SQLite 只读核对](development.md#进程观察与-sqlite-只读核对)核对 token、会话与段。普通单实例可用 Stopwatch 与已确认游玩时长对照，沿用稳定观测区间约 2 秒的误差标准并记录测量起止。遇到 Windows 外层 Job、提权或外部代理导致的归属异常，记录实际现象和独立启动基线，保留首条错误；只能确认真实游戏处于现有边界时，按该边界描述，不把未确认身份当作成功归属。单一游戏可覆盖多个样本条件，各条分别核对。

在 [Windows 验收记录](validation.md) 为各用例记录 PASS、FAIL 或 NOT TESTED，并附 Windows 版本、源码 SHA、样本版本和最小复现证据。合成 fixture 的既有通过结果不能代替这里的真实样本验收。

## Phase 6B · 备份与恢复

本节使用 [Phase 6B 开发交接](development.md#当前交接--phase-6b-备份与恢复)列出的同一源码与产物。使用已有 WebView2 Runtime 的 Windows x64 普通用户桌面会话。准备一张合成图片、独立游戏合成 fixture 及其合成存档。所有操作使用临时库和外部临时 ZIP。维护前退出使用同一库的旧版 Shionari。

```powershell
$exe = (Resolve-Path .\shionari.exe).Path
Get-FileHash -LiteralPath $exe -Algorithm SHA256
$qa = Join-Path $env:TEMP ('Shionari-6B-' + [guid]::NewGuid())
New-Item -ItemType Directory -Path (Join-Path $qa '档案') -Force | Out-Null
$game = New-Item -ItemType Directory -Path (Join-Path $qa '合成游戏') -Force
Copy-Item -LiteralPath .\launch-fixture.exe -Destination $game.FullName
'{"Depth":0,"Seconds":120}' | Set-Content (Join-Path $game.FullName 'fixture.json') -Encoding Ascii
'synthetic save' | Set-Content (Join-Path $game.FullName 'save.txt') -Encoding Ascii
$env:SHIONARI_DATA_DIR = Join-Path $qa '隔离数据'
$first = Start-Process -FilePath $exe -PassThru
```

1. 添加两个不同进度和收藏状态的测试作品，保存 Unicode 路径、封面、高清背景及非默认外观。用合成 fixture 生成已结算会话。记录库、个人档案时长及原始图片、合成 EXE、存档的 `Get-FileHash`。保存对话框按取消，确认无新文件；再保存到 `$qa\档案`。ZIP 预期含清单、独立数据库与引用图片。用「打开备份所在目录」验证资源管理器打开正确位置。
2. 备份目标选同名 ZIP，取消覆盖并对照原哈希。再确认覆盖。另以无共享方式打开同一目标文件，尝试写入和覆盖后检查旧 ZIP 哈希，应提示失败或不可写。操作结束释放测试句柄。
3. 修改当前作品、设置并新增作品。打开恢复选择器先取消，打开 ZIP 看到预览后再按 Escape。核对焦点、当前作品数以及数据无变化。再次选 ZIP，确认完整替换。记下回退 ZIP，退出后用相同数据环境及 EXE 重开。对照步骤 1 的作品、图片、历史、外观和外部文件哈希。回退 ZIP 应能在另一空测试库预检并恢复至修改后的状态。
4. 在归档目录另建损坏 ZIP（例如用文本创建扩展名为 ZIP 的文件）。应在预检被拒绝，重开后当前库完整。在原位置保存手动 ZIP 应被拒绝。缩小窗口，检查预览滚动、Tab、Escape、重复点击及失败文案。
5. 用同一数据目录启动第二实例。两端分别请求备份／恢复，验证明确拒绝及原库可用。退出第二实例后可维护。在合成游戏仍运行时同样验证拒绝，游戏应继续运行。使用已有 Phase 4A.1 合成场景实测跟踪中断时仍拒绝，按正常恢复流程清理测试占位后才允许维护。
6. 运行 `.\backup.test.exe -test.v`。套件中的进程退出测试只终止自行创建的隔离子进程，并覆盖安装新代、提交前与提交后三个确定时点。预期根据提交点分别读回旧、旧、新库，回退 ZIP 均可读取。记录实际退出码与输出。物理断电另行记录。

合成游戏启动时会写入 `started-<Group>-0.json`。观察至少一个检查点后，从该文件读取 `Group`，在合成游戏目录创建空的 `release-<Group>`，等待窗口状态结算。无需按进程名称终止。

Windows 文件占用可在隔离 ZIP 上用 `[IO.File]::Open($zip, 'Open', 'Read', 'None')` 取得句柄，并在 `finally` 调用 `Dispose()`。记录 Windows、WebView2、源码 SHA、产物哈希及实测／未测项目。启动恢复报告库损坏时，保留测试数据根，并用独立目录按备份文档验证回退 ZIP。[恢复协议](backup-restore.md#提交点与恢复)

## Phase 6B.1 · 个人游玩档案

按 Phase 6B 的步骤使用独立 `SHIONARI_DATA_DIR`、合成图片和启动 fixture。使用 Phase 6B.1 交接所列便携包和源码哈希。

1. 手动添加无 EXE 的作品并标为已通关。打开详情的「个人档案」。确认进度不会自动填写通关日期。填写评分 8.3、仅年月的历史日期和 40 小时累计，再依次验证评分 0.0、10.0 与清空。游戏库按个人评分排序时，0.0 仍排在未评分之前。首页选中未安装作品时能打开详情。
2. 在游玩记录新增同日 2 小时和 1 小时补录。验证日期默认今天、未来日期及超过 24 小时被拒绝。编辑日期和时长，检查统计。取消删除后记录仍在，再确认删除，自动记录保持原样。重启核对作品资料与补录。
3. 用合成 fixture 生成已结算自动会话。检查作品及个人档案累计求和、同日活跃天数只加一天、日期详情拆分自动与手动来源。改变 Windows 时区后，自动区间按新时区复算，手动日期和通关日期保持原样。恢复测试机器的原时区。
4. 生成新版 ZIP，修改作品档案并恢复。重启后比较评分、精度、三来源时长、最近记录和热力图。用仓库中的 Phase 6B [v7 测试 ZIP](../internal/backup/testdata/phase6b-v7.zip) 重复恢复，确认旧记录保留，新增字段为空。对照原 ZIP 的 SHA-256，迁移后原始文件应完全相同。
5. 小窗检查表单、键盘操作和可滚动布局。运行随包 `backup.test.exe -test.v`，并继续执行上节余下的文件占用、跨进程和提交故障验收。记录实际退出码与测试结果。
