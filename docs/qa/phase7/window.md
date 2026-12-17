# Phase 7C 第一轮窗口生命周期验证

基线为 `c8005a7`。本轮只新增 [Go 控制器](../../../internal/windowlife/controller.go)和 [fake 测试](../../../internal/windowlife/controller_test.go)。桌面应用仍沿用原关窗逻辑。未连接真实计时、资料库、WebView 或托盘。

[Windows 样本 E](https://github.com/yumestk/shionari/blob/b2327a3/docs/qa/windows-real-1218/README.md) 在关窗后仍运行，重开时原 Job 无法按名打开。保留进程和句柄可以避免这条正常关窗路径丢失观察能力。[模型研究](https://github.com/yumestk/shionari/blob/876c3af/docs/qa/lifecycle-model/README.md) 还指出隐藏会延长已有误计。启用隐藏续计前仍需验证计时资格、持久停计和旧写者隔离。

## 控制器契约

`windowlife.New(service, window)` 每个应用实例创建一次。所有调用交给同一个串行事件循环。Wails 钩子、前端回执和服务通知只入队。不要在控制器调用期间同步回调它，也不要在 UI 线程等待数据库或控制器。适配层负责展示返回的错误。

| 输入 | 可观察结果 |
| --- | --- |
| `RequestClose()` | 可见时请求保存外观。成功后重查任务，有任务才尝试隐藏。无任务只退出本实例。隐藏中或重复请求无操作 |
| `RequestQuit()` | 可见时发新票，取代未完成的关窗请求。保存成功才调用 `StopAndQuit`。隐藏期间没有新编辑，直接调用。重复退出和后到的 X 均不能追加操作 |
| `Finish(ticket, saveErr)` | 仅消费当前等待中的票一次。保存失败、通知发送失败都允许重新请求。迟到回执无效 |
| `Wake()` | 托盘和二次启动共用。每次都显示并聚焦，撤销等待中的 X，保留用户明确的退出意图 |
| `CheckHidden()` | 仅隐藏时重查任务。最后一项结束后退出本实例。查询失败时恢复窗口。任务变化通知或低频兜底检查均可触发 |
| `SetMaintenance(Busy)` | 在备份或恢复开始前串行进入，撤销未完成的票，恢复隐藏窗口。期间关窗、退出返回 `ErrMaintenance`。完成后设为 `Ready`，用户可重试 |
| `SetMaintenance(RestartRequired)` | 恢复已提交或租约失效且维护清理完成后设置。本实例无法切回 `Ready`。下一次 X 或退出仅结束本实例，跳过外观和旧库操作 |

- `Service.HasTasks() (bool, error)` 判断需要跟踪的任务，含已受理的启动。暂停计时也可能仍有任务。错误不能当空闲。接线时必须把本地启动受理、维护进入和从最后一次空闲检查到封闭本实例入口的过程互斥，否则读空后仍可能受理新启动。此接口单独无法消除该竞争。
- `Service.StopAndQuit() error` 负责阻止本实例新启动、处理已受理启动、持久停止同库当时已有的任务。后续新任务独立。失败或提交结果不明须返回错误，重试前由服务复核持久状态。控制器保留可见入口，用户再次选择退出才重试。服务不关闭 UI，不结束游戏。
- `Window.Quit()` 只请求结束本实例，进入终态后不再发送操作。适配器负责让框架放行这个请求，在 `app.Run()` 返回后释放监视器、数据库和租约。隐藏不触发这些清理。fake 只观测到退出请求，无法证明框架已经退出。

## Wails v3.1.0 接线依据

按 [go.mod](../../../go.mod) 锁定版本检查本机模块目录 `$(go env GOMODCACHE)/github.com/wailsapp/wails/v3@v3.1.0/pkg/application`。

| 入口 | 本机源码与限制 |
| --- | --- |
| 关窗 | `webview_window_windows.go:1796` 与 `webview_window.go:1028`。调用 `RegisterHook(events.Common.WindowClosing, …)` 同步 `event.Cancel()` 后排入 X。最终清理阶段放行框架关闭窗口。保留 `Options.Windows.DisableQuitOnLastWindowClosed` 作为防止最后一个窗口触发自动退出的选项 |
| 保存 | `event_manager.go:47` 的返回值为是否取消。将 [现有布尔事件](../../../main.go) 改为 `RegisterEvent[string]` 并发送十进制票号，避免 JS 数字精度损失。发送成功仍需回执。[前端](../../../frontend/src/Settings.tsx) 需处理新票取代旧票、成功或失败后解锁编辑、无回执超时。未加载可编辑外观时可异步回报成功。不能沿用 [一次放行后始终为真的许可](../../../settings.go) |
| 托盘 | `system_tray_manager.go` 的 `app.SystemTray.New()` 已安排运行。用 `SetMenu` 提供“显示窗口”和“退出并停止本库当前计时”。`OnClick`、`OnDoubleClick` 都排入唤回，避免 `systemtray.go:157` 的默认切换。窗口用 `Show()`、`UnMinimise()`、`Focus()` 恢复 |
| 隐藏 | `systemtray_windows.go:293` 初次注册失败仅告警，`application_windows.go:365` 重加失败也仅告警。创建对象无法证明图标可达。`Window.HideToTray()` 须先确认恢复入口再 `Hide()`，用 `IsVisible()` 复查。无法确认或隐藏失败时返回错误，控制器调用 `Show()`。隐藏后发现恢复入口丢失也应排入 `Wake()` |
| 退出 | `application.go:1002` 的 `app.Quit()` 无返回值，`application_windows.go:200` 调用 `ShouldQuit`。只给最终退出放行，不从该钩子推断用户停计。Windows 主线程窗口处理 `WM_ENDSESSION` 时也会调用 `Quit()`，系统结束会话须单独处理 |

二次启动可评估 `Options.SingleInstance.OnSecondInstanceLaunch`。作用域应区分用户和资料库。当前 [启动代码](../../../main.go) 在 `application.New` 前已开库。若使用框架单实例检测，应先处理检测再开库，并缓存窗口就绪前的唤回。保留多实例协议测试路径。

`single_instance_windows.go` 创建 `HWND_MESSAGE` 窗口，通知端却用 [FindWindowW](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-findwindoww) 查顶层窗口。微软对[仅消息窗口](https://learn.microsoft.com/en-us/windows/win32/winmsg/window-features#message-only-windows)给出的查找方式为 `FindWindowEx`。`application.go:207` 在通知失败后也执行 `os.Exit`。这是源码风险，尚无 Windows 失败复现。第二进程退出码不能证明首窗口收到通知。

## 验证与剩余边界

在仓库根目录执行以下命令。用例只读写内存中的模拟值。

```sh
go test -count=1 -cover -v ./internal/windowlife
go test -race -count=10 -shuffle=on ./internal/windowlife
go vet ./internal/windowlife
out=$(mktemp -d)
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -c -o "$out/windowlife.test.exe" ./internal/windowlife
```

在 macOS arm64、Go 1.27.1 上通过以上检查，交叉编译产物写入临时目录。竞态检测覆盖串行模型用例，未覆盖真实事件队列。另用临时探针交叉编译了表中 Wails API 调用。未运行 Windows 程序。

用 `go test -overlay` 每次只替换一处控制器逻辑，以下错误均触发测试失败。

| 故意引入的错误 | 检出用例 |
| --- | --- |
| 忽略票号，或把普通 X 改为停计 | `TestCloseAndWake` |
| 接受保存失败，或维护后保留旧票 | `TestFlushFailureConsumesTicket`、`TestMaintenanceInvalidatesSave` |
| 忽略托盘错误，或跳过可见窗口的唤回 | `TestTrayUnavailable`、`TestCloseAndWake` |
| 查询失败视为空闲，或隐藏后永不释放 | `TestUnknownTaskState`、`TestIdleRelease` |
| 停计失败仍退出 | `TestHiddenQuitFailureCanRetry`、`TestVisibleQuitFailureNeedsFreshConsent` |

Windows 仍需实测托盘初次失败、溢出区和 Explorer 重启，重复唤回与最小化恢复，同库和不同库二次启动，快速改外观后交错点 X 和退出，维护与启动并发，系统注销。隐藏期间核对游戏、Job 句柄和检查点。最后一项结束后核对进程与租约释放。明确退出后核对同库停计、旧写者隔离、游戏仍活和新启动不受影响。
