# Phase 7C Windows 候选

[窗口控制器](../../../internal/windowlife/controller.go) 由 [桌面适配器](../../../internal/windowlife/desktop/host_windows.go) 驱动。仅 Windows 的 `phase7qa` 构建在 `storage.Phase7` 为真时启用。默认构建继续使用原外观握手与关窗逻辑。此分支依赖 7A 的服务接口，开库、隔离目录和迁移由主控集成。不要单独分发本分支的 EXE。

## 窗口与服务的分工

| 操作 | 实现与失败处理 |
| --- | --- |
| X、Alt+F4 | `WindowClosing` 同步取消，向 [串行队列](../../../internal/windowlife/desktop/loop.go) 投递请求。保存外观后调用 `HasTasks(ctx)`。仍有任务才尝试隐藏。无任务仅退出本实例。状态未知则保持可见并报错 |
| 托盘 | [Win32 适配](../../../internal/windowlife/desktop/tray_windows.go) 使用 Wails v3.1.0 的 `w32` 封装。运行时就绪、`NIM_ADD` 成功且能查到图标矩形或成功更新图标后才隐藏。每秒复查，失效就恢复窗口。单击和双击都显示，右键提供显示和退出。显示后移除图标 |
| 再次启动 | [具名事件](../../../internal/windowlife/desktop/instance_windows.go) 在开库前区分登录会话、用户 SID 和清理后转大写的目录路径。同一作用域内，第二实例通知第一实例 `Show`、`UnMinimise`、`Focus`。第一实例确认可见且没有最小化后应答，第二实例退出。等待超过 10 秒会报错，第二实例不再开库 |
| 明确退出 | 设置和右键菜单的“退出并停止本库当前计时”共用 `RequestQuit`。可见时取代正在保存的 X，隐藏时使用已保存状态。只调用一次 `StopAndQuit(ctx)`。失败恢复窗口并提示在设置中重试。普通 X、唤回和系统注销均不产生同库停计意图 |
| 维护 | [backupRequest](../../../maintenance.go) 在访问库前通过队列进入维护，撤销旧票并恢复窗口。期间拒绝关闭和退出。恢复提交或租约失效后保留必须重启状态，下一次关窗只结束本实例，跳过旧库操作 |
| 释放 | 隐藏时继续持有监视器、Job 句柄和资料库租约。每秒检查剩余任务，空闲才退出。7A 的 `HasTasks` 读空时封闭本地启动入口，不能在可见时作普通状态查询。明确退出由 `StopAndQuit` 等待已受理启动并持久化停计。两条路径最后都由 `app.Quit()` 放行框架清理 |

[前端](../../../frontend/src/Settings.tsx) 和 [Go 回执](../../../settings.go) 用十进制字符串传递一次性票号。重复或迟到的回执无效。唤回撤销等待中的 X，保留已经明确提出的退出。前端等待保存最多 8 秒，Go 等待回执最多 10 秒。失败后重新请求会签发新票。未读入可编辑外观时跳过保存。旧的 `FinishAppearanceClose` 在候选中只处理恢复后的重启提示。

Wails 内置托盘初次添加失败只告警，见本机模块 `pkg/application/systemtray_windows.go:293`。内置单实例路径在通知失败后也会退出，见 `application.go:207`。因此使用可检查结果的原生调用。[图标矩形查询](https://learn.microsoft.com/en-us/windows/win32/api/shellapi/nf-shellapi-shell_notifyicongetrect) 在溢出区可能失败，故允许 [Shell_NotifyIconW](https://learn.microsoft.com/en-us/windows/win32/api/shellapi/nf-shellapi-shell_notifyiconw) 更新成功作为注册证据。两者都无法证明用户能看到并点击。唤回应答也无法证明系统允许抢占前台。目录别名、联接点和大小写敏感目录不具备统一的物理库身份，跨实例正确性仍依赖服务与数据库协议。

## 开发端结果

在 macOS arm64、Go 1.27.1 和 Node 24.22.1 上，以 `b4882d6` 为基线。所有业务数据均为合成值。

- Wails CLI v3.1.0 重新生成绑定。前端构建和 22 项单元测试通过。两个新增浏览器用例在接线前均失败，接线后全部 11 项 Playwright 用例通过。覆盖超过 JS 安全整数的票号、旧回执、保存失败和重试。
- 默认根包测试、窗口包十轮打乱顺序的竞态检查和定向 `go vet` 通过。队列测试验证服务阻塞时回调仍可入队，维护撤销旧票，退出后拒绝维护。
- 先用临时签名桩交叉编译。换成 `f203d2f` 的 launch 和 library 改动后，首次运行退出测试报缺少 `v9_works`。再叠加 `24a37b4` 的 storage 和 backup 改动后，空闲封闭与明确退出测试均通过。各组均以 `b4882d6` 为差异起点，经临时 `go -overlay` 使用。未提交签名桩或其他分支源码。
- Windows amd64 默认和候选 GUI 均交叉编译通过。仅候选二进制包含 `host.HideToTray`、`host.watch`、`host.StopAndQuit`。Windows 测试程序仅编译。尚未实测 Windows 桌面、系统托盘或跨进程唤回。

## Windows 复验

在主控完成合并和隔离后，按固定集成 SHA 构建。仅使用标记为合成库的全新目录。以下命令在仓库根目录的 PowerShell 中运行。

```powershell
$root = Join-Path ([System.IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString())
New-Item -ItemType Directory -Path $root | Out-Null
$env:SHIONARI_DATA_DIR = Join-Path $root 'library'
New-Item -ItemType Directory -Path $env:SHIONARI_DATA_DIR | Out-Null
Set-Content -Encoding ascii -Path (Join-Path $env:SHIONARI_DATA_DIR '.shionari-phase7-qa') -Value synthetic
npm --prefix frontend ci
npm --prefix frontend test
npm --prefix frontend run build
npm --prefix frontend run test:ui -- --workers=1
go test -tags phase7qa -count=1 -v ./internal/windowlife/...
go test -tags phase7qa -count=1 -run 'TestIdleCheckSealsStartOnlyOnSuccess|TestExplicitQuitDrainsThenStopsOnce' ./internal/launch
$exe = Join-Path $root 'Shionari.exe'
go build -tags 'phase7qa,production' -ldflags '-H windowsgui' -o $exe .
Start-Process -FilePath $exe
```

任一命令失败先保留输出并停下。具名事件测试验证连续两次唤回均需新应答，不能替代两个真实进程的窗口操作。每项记录 SHA、PID、窗口状态、托盘状态、账本变化和错误提示。

1. 空库点 X，确认进程退出且无托盘残留。启动合成游戏后快速拖动外观滑块再点 X。确认窗口隐藏、管理器 PID 不变、游戏仍活且合格目标检查点继续推进。
2. 分别用托盘单击、双击、右键显示和再次执行 `Start-Process -FilePath $exe` 恢复，重复隐藏和唤回。检查外观值、最小化恢复、原窗口可见且没有第二个长期进程。换另一标记目录应独立启动。检查溢出区与 Explorer 自行重启后的恢复。无法确认托盘时必须有可见窗口。
3. 隐藏后结束最后一个合成任务，确认管理器退出、租约释放。保留一个助手时分别核对跟踪任务和计时状态。不得仅按窗口消失判定游戏结束。
4. 在设置和托盘分别明确退出。核对游戏存活、同库已有任务停止计时、重开不补记、后续新启动可独立计时。使用服务测试覆盖同库多个写者，普通双击会走唤回。
5. 在隔离库中制造写锁竞争，分别覆盖保存失败和停计失败。核对窗口可见、失败有提示、解除锁后可重试。备份中点 X 不得退出。恢复提交后应能直接退出重启。系统注销在专用测试会话单独验证。

## 第一轮历史证据

[Windows 样本 E](https://github.com/yumestk/shionari/blob/b2327a3/docs/qa/windows-real-1218/README.md) 在关窗后仍运行，重开时原 Job 无法按名打开。保留进程和句柄可以避免这条正常关窗路径丢失观察能力。[模型研究](https://github.com/yumestk/shionari/blob/876c3af/docs/qa/lifecycle-model/README.md) 还指出隐藏会延长已有误计。启用隐藏续计前仍需验证计时资格、持久停计和旧写者隔离。

用 `go test -overlay` 每次只替换一处控制器逻辑，以下错误均触发测试失败。

| 故意引入的错误 | 检出用例 |
| --- | --- |
| 忽略票号，或把普通 X 改为停计 | `TestCloseAndWake` |
| 接受保存失败，或维护后保留旧票 | `TestFlushFailureConsumesTicket`、`TestMaintenanceInvalidatesSave` |
| 忽略托盘错误，或跳过可见窗口的唤回 | `TestTrayUnavailable`、`TestCloseAndWake` |
| 查询失败视为空闲，或隐藏后永不释放 | `TestUnknownTaskState`、`TestIdleRelease` |
| 停计失败仍退出 | `TestHiddenQuitFailureCanRetry`、`TestVisibleQuitFailureNeedsFreshConsent` |
