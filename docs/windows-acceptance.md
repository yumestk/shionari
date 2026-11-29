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

如果安装器顺利结束但开始菜单无法启动，或装机后写入／重启回读失败，记录为安装分发失败，保留错误和所用文件哈希。窗口和 SQLite 测试均通过后，把 Windows 结果回填到 [Windows QA 交接](handoff/validation.md)。
