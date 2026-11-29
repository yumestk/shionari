# 桌面技术选型

2026-11-29 · Phase 0

**条件性推荐方案 B，Wails v3.1.0 + Go + React/TypeScript + SQLite。** Go 与个人开发者现有经验相符，能减少业务服务、并发与测试代码的学习和审阅成本。源码已证明 Go 可以承担 Windows 游戏进程探测，本轮的 Win32 探针进一步确认 Go 的挂起启动和 Job Object 路径可以链接为 Windows x64。方案 A 在同类项目中已有更直接的 Job Object、崩溃收尾及打包证据，并有成熟的桌面发布和插件工具链。选型取决于 Windows 实机验收，尤其是代表性汉化启动器和安装包。

## Wails 版本取舍

| 发布线 | 核实状态 | 本项目取舍 |
| --- | --- | --- |
| **v3.1.0** | 11 月 1 日正式发布，GitHub Releases API 的 `prerelease=false`，`releases/latest` 指向该版。v3.0.0 于 10 月 26 日 GA。v3.1.0 含 WebView2 请求兼容修复及对话框生命周期修复，同时引入实验性的无 cgo macOS／Linux 后端。 | 新项目以该版稳定 API 起步，固定 CLI、Go 模块及前端 runtime 版本，使用常规桌面后端和标准打包任务。近期正式发布带来实际升级和回归成本。 [v3.0.0](https://github.com/wailsapp/wails/releases/tag/v3.0.0) · [v3.1.0](https://github.com/wailsapp/wails/releases/tag/v3.1.0) · [该版 Go module](https://github.com/wailsapp/wails/blob/v3.1.0/v3/go.mod) |
| **v2.17.1** | 同为 11 月 1 日正式发布，是核查到的最新 v2，继续接收关键更新。以 `wails.Run`、`Bind`、基于 context 的 runtime 和生成的 `wailsjs` 为主。 | 单窗口 MVP 可用，API 的生产使用历史更长。若 v3.1 存在影响目标场景的可复现回归，可比较 v2。未来若转到 v3，窗口、生命周期、绑定与事件调用需迁移。 [v2.17.1](https://github.com/wailsapp/wails/releases/tag/v2.17.1) · [v2 绑定](https://v2.wails.io/docs/howdoesitwork/) · [官方迁移指南](https://wails.io/migration/v2-to-v3/) |
| **v3.2 nightly** | 核查时最新预发布为 11 月 23 日的 `v3.2.0-nightly.20261123`，带 prerelease 标记。 | 用稳定发布做产品基线，预发布仅用于确认某个已知问题的修复。 [nightly 发布](https://github.com/wailsapp/wails/releases/tag/v3.2.0-nightly.20261123) |

v3 的服务注册与多窗口模型已经进入稳定线，它们分别对应当前的 IPC 和可能新增的阅读窗口。新项目直接从稳定 v3 开始，避免一次已知的跨大版本迁移。LunaBox 历史版和 YukiHub 使用 beta.24，它们验证了工程形态，所见 workaround 和故障状态仍需在 3.1.0 复核。Tauri 对照采用成熟的 2.x 接口，核查时 `tauri` crate 最新正式发布为 `2.13.0`，CLI、JS API 和插件需要各自选兼容版本。 [Wails v3 FAQ](https://wails.io/faq/) · [Tauri 2.13.0](https://github.com/tauri-apps/tauri/releases/tag/tauri-v2.13.0)

## 工程比较

| 维度 | A · Tauri 2 / Rust | B · Wails 3.1 / Go |
| --- | --- | --- |
| 开发与维护 | 业务和 Windows 适配需掌握所有权、异步状态、线程和 Win32 `unsafe`。RAII 对句柄清理有帮助。KoiPage 有完整生命周期参考。AI 代码仍需逐项检查句柄所有权、并发和错误路径。 | 现有 Go 知识可直接用于业务、`context`、`database/sql`、测试和代码审阅。需要补 Win32 句柄、进程身份、UTF-16 参数和 goroutine 退出语义。Win32 错误补偿与资源清理仍需人工验收。 [KoiPage Job 源码](https://github.com/morilove37/KoiPage/blob/2fd3d3f78248bdc1b57d574f9c92004b7afe575e/src-tauri/src/launcher/process_tree.rs#L14) · [LunaBox Win32 实现](https://github.com/Saramanda9988/LunaBox/blob/38bdde206e20fe2a7b6b18df1227fa0a13bd1b5d/packages/backend/utils/processutils/process_windows.go) |
| IPC、错误、窗口 | `#[tauri::command]` 加 `invoke<T>`，支持异步 `Result`、事件与 Channel。手写 `T` 不校验 Rust 签名，需约定 DTO 或引入可选生成器。窗口、文件选择、插件权限有官方接口。 | `NewService` 加生成的 TS Promise 绑定，Go `error` 走拒绝路径，稳定的业务错误码可放入 DTO。事件可注册类型并配合生成，窗口与文件对话框经应用管理器调用。须固定版本、让 CI 重新生成并检查绑定。两边前端都要处理事件早于回复、重连查询和订阅清理。 [Tauri 命令](https://v2.tauri.app/develop/calling-rust/) · [Tauri 权限](https://v2.tauri.app/security/capabilities/) · [Wails 前端 runtime](https://wails.io/reference/frontend-runtime/) · [Wails 事件](https://wails.io/guides/events-reference/) · [YukiHub 绑定](https://github.com/xm486/YukiHub-for-Desktop/blob/8bbbba5bbfb07b7deeed643080c1cdf60f90ec6f/frontend/bindings/yukihub/internal/service/startservice.ts#L39) |
| Win32 与平台隔离 | `windows` 或 `windows-sys`，用 `cfg(windows)` 和按目标声明依赖。可直接操作 Job、进程及窗口句柄。普通 `std::process::Child` 路径拿不到主线程句柄，KoiPage 通过线程快照恢复它，也可直接用 Win32 初始化。 | `golang.org/x/sys/windows` 配合 `*_windows.go`。本次探针直接拿 `PROCESS_INFORMATION` 的两个句柄，无需为该 API 启用 cgo。若未来 API 无现成绑定，需检查 ABI、线程模型及句柄生命周期。 [Rust for Windows](https://github.com/microsoft/windows-rs) · [Go Win32 API](https://pkg.go.dev/golang.org/x/sys@v0.49.0/windows) · [Win32 进程创建](https://learn.microsoft.com/en-us/windows/win32/procthread/process-creation-flags) |
| 游戏进程跟踪 | KoiPage 已实现挂起后入 Job，ReinaManager 走目录／前台候选；两种取舍在 Rust 均可行。 | Go 源码已有父子／目录／窗口探测和启动器接替。Go Job 探针可编译，尚无本项目实机结果。两套框架共享 Win32 的 Job 嵌套、权限、代理启动、32 位兼容和长驻辅助进程风险。 [KoiPage Job](https://github.com/morilove37/KoiPage/blob/2fd3d3f78248bdc1b57d574f9c92004b7afe575e/src-tauri/src/launcher/process_tree.rs#L14) · [ReinaManager 监控](https://github.com/huoshen80/ReinaManager/blob/2f3211ee9543cdf3ce6e2880cbc441bf94898fad/src-tauri/src/game/monitor/windows.rs#L364) · [LunaBox Windows 检测](https://github.com/Saramanda9988/LunaBox/blob/38bdde206e20fe2a7b6b18df1227fa0a13bd1b5d/packages/backend/service/launcher/detector_windows.go#L42) · [Job 约束](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects) |
| SQLite | 简单路径是后端 `rusqlite` + `bundled` + 显式 SQL 迁移，SQLite 随程序链接，构建端需要 C 工具链。SQLx 适合有异步连接等需求时再选。 | `database/sql` + `modernc.org/sqlite` 去掉 SQLite 驱动的 cgo 构建要求，覆盖 darwin/arm64、windows/amd64，需管理相关 `libc` 版本、锁文件和切实测量包体。`mattn/go-sqlite3` 是熟悉 cgo 构建时的候选。两边都用版本化 SQL、事务及迁移回归测试。 [rusqlite](https://github.com/rusqlite/rusqlite#notes-on-building-rusqlite-and-libsqlite3-sys) · [modernc 驱动](https://pkg.go.dev/modernc.org/sqlite) · [SQLite 事务](https://www.sqlite.org/lang_transaction.html) |
| 测试与可理解性 | `cargo test` 验证普通业务、时钟与 SQLite 文件，必要时测试 Tauri 命令和 Windows WebDriver。额外绑定生成器按需引入。 | `go test` 验证同一组业务规则，使用假时钟与假进程观察，Windows 跑真实 fixture，适用时用 `-race` 审查 Go 并发。两边共用 React 的组件测试，DTO 与原生命令边界另做 smoke。 [Tauri WebDriver](https://v2.tauri.app/develop/tests/webdriver/) · [Go testing](https://pkg.go.dev/testing) · [Go race detector](https://go.dev/doc/articles/race_detector) |
| macOS ARM64 / Windows x64 | macOS 用 Rust/CLT、前端工具和系统 WebKit。Windows 以 MSVC target、C++ Build Tools 和 WebView2 构建。优先使用 Windows runner 打包。 | macOS 用 Go、CLT、前端工具和系统 WebKit。Windows 用 Go、前端工具、WebView2 和 NSIS 打包。Go 原生边界已从 macOS 交叉编译，完整包优先在 Windows runner 构建。 [Tauri 环境](https://v2.tauri.app/start/prerequisites/) · [Wails 环境](https://wails.io/getting-started/installation/) · [GitHub 托管 runner](https://docs.github.com/en/actions/reference/runners/github-hosted-runners) |
| 分发、签名、更新 | 官方支持 NSIS/WiX、Windows 代码签名、Tauri Action 和签名校验更新插件。 `externalBin`、资源配置、sidecar 和对应 capability 可按目标分发。 | v3 用 NSIS 或 MSIX，可对 exe 和安装包做 Windows 代码签名。v3.1.0 有内置更新器源码，启用后需匹配签名、包形态并验证 Windows 替换；额外可执行文件需随包布局和安装脚本明确维护。首版两边均可手动下载并安装升级。 [Tauri Windows 安装程序](https://v2.tauri.app/distribute/windows-installer/) · [Tauri GitHub CI](https://v2.tauri.app/distribute/pipelines/github/) · [Tauri updater](https://v2.tauri.app/plugin/updater/) · [Tauri sidecar](https://v2.tauri.app/develop/sidecar/) · [Wails Windows 打包](https://wails.io/guides/build/windows/) · [v3.1.0 updater 源码](https://github.com/wailsapp/wails/tree/v3.1.0/v3/pkg/updater) |
| 运行资源 | 与 Go 方案都调用系统 WebView。Rust 后端运行时、依赖选项和集成工具影响成本，参考项目暂无同条件测量。 | Go 运行时、GC 和驱动会影响后端内存及包体，WebView2 子进程、封面解码与缓存、扫描频率、安装器内嵌资源也会影响产品。先记录到可操作的冷启动、空闲 CPU／内存（含 WebView）、安装包及已安装大小、同一批封面滚动和游戏运行时的监控成本。两边比较须用相同 Win x64、WebView 版本、素材、运行轨迹和发布构建模式。 [Microsoft WebView2 分发](https://learn.microsoft.com/en-us/microsoft-edge/webview2/concepts/distribution) |
| 第三方进程、DLL 与生态 | 有 sidecar、权限和发布配套，外部 C API 可走 FFI。Tauri 2 生态相对成熟，仍需维护插件兼容和依赖公告。 | 可通过 `os/exec` 管独立进程，Windows 纯 Go 动态调用或必要时 cgo 接 C ABI。v3 正式线较新，需留意生成器、WebView2 与打包变化。框架官方安全公告应纳入版本更新，两边 WebView 均只加载自有界面。 [Go exec](https://pkg.go.dev/os/exec) · [Go cgo](https://pkg.go.dev/cmd/cgo) · [Wails 公告](https://github.com/wailsapp/wails/security/advisories) · [Tauri 公告](https://github.com/tauri-apps/tauri/security/advisories) |

安装与核心离线能力分开验收。两套方案都需要 Windows WebView2 Runtime。在线 bootstrapper 仍要联网，目标设备缺运行时且离线时应配 Evergreen Standalone Installer 或先由设备方部署。首版使用同一 NSIS 安装形态比较，明确用户态安装、签名策略、升级保留数据和失败提示。CI 负责构建和测试，可视化安装和代表性游戏仍需目标 Windows 桌面。 [微软离线部署](https://learn.microsoft.com/en-us/microsoft-edge/webview2/concepts/distribution) · [Tauri Windows 签名](https://v2.tauri.app/distribute/sign/windows/) · [YukiHub Windows workflow](https://github.com/xm486/YukiHub-for-Desktop/blob/8bbbba5bbfb07b7deeed643080c1cdf60f90ec6f/.github/workflows/release.yml#L174)

## MVP 中影响成本的设计

1. **进程归属。** 普通 `.exe` 模式默认同权限，挂起创建后入 Job 再恢复，跟踪到该次启动的 Job 空。Windows 提权、外部代理放行、进程脱离 Job 或同树多长驻进程需显式判定支持范围。样本证明确有必要时才加有界接替探测，优先保留句柄与可信父子关系，候选用创建时间、规范化可执行路径和来源交叉核验。WOW64 支持运行 32 位游戏，仍要用实际样本检验权限、路径和旧组件。 [AssignProcessToJobObject](https://learn.microsoft.com/en-us/windows/win32/api/jobapi2/nf-jobapi2-assignprocesstojobobject) · [GetProcessTimes](https://learn.microsoft.com/en-us/windows/win32/api/processthreadsapi/nf-processthreadsapi-getprocesstimes) · [WOW64](https://learn.microsoft.com/en-us/windows/win32/winprog64/running-32-bit-applications)
2. **会话正确性。** 先阻止同一数据目录的多管理器实例和同一游戏并发启动。成功归属后持久化开放会话与进程身份，条目级互斥覆盖启动到结算成功。关闭会话用单条带活动条件的更新或同一事务内的条件更新，累计时长初期直接从已结算会话求和。定期提交已确认的累计秒数，管理器硬崩溃后按检查点封账，避免引入离线时段。若旧进程仍可核实，拦截重复启动；识别不确定就给出可理解的状态。进程创建和 SQLite 提交之间存在失败窗口，验证补偿与重启行为，避免误杀用户原有进程。 [KoiPage 事务和恢复](https://github.com/morilove37/KoiPage/blob/2fd3d3f78248bdc1b57d574f9c92004b7afe575e/src-tauri/src/launcher/sessions.rs#L28) · [LunaBox 心跳恢复](https://github.com/Saramanda9988/LunaBox/blob/38bdde206e20fe2a7b6b18df1227fa0a13bd1b5d/packages/backend/service/session_service.go#L313)
3. **测试边界。** 业务只依赖能启动／观察进程、读写会话和提供时间的窄入口。先覆盖失败无有效会话、重复启动、断电恢复、自然退出和重复结算，前端用查询状态持久地还原会话。SQLite、封面文件和可执行路径经后端受控访问，不暴露通用 SQL 或任意命令给 WebView。

## 沉浸式阅读的扩展成本

- **文本采集。** KoiPage 已展示独立进程部署、查重和启动，数据接入需另核 LunaTranslator 所选版本稳定可用的协议或输出方式、文本编码、退出重连和再分发许可。两栈都能管理子进程并将文本事件送到 WebView。Windows 位数、权限、旧引擎的兼容属于采集组件，若需要本机 DLL 同进程加载，宿主和 DLL 必须同位数，跨位数采用相应架构的独立进程。 [KoiPage Luna 启动](https://github.com/morilove37/KoiPage/blob/2fd3d3f78248bdc1b57d574f9c92004b7afe575e/src-tauri/src/launcher/luna.rs#L351) · [LunaTranslator 上游](https://github.com/HIllya51/LunaTranslator) · [Windows 进程互操作](https://learn.microsoft.com/en-us/windows/win32/winprog64/process-interoperability)
- **词典和注音。** 两栈都可用 WebView 渲染 React 富文本、`<ruby>` 和查词弹窗。Yomitan 格式兼容涉及 schema 版本、词条包和媒体、索引、活用还原及样式处理。需要处理外部富文本和压缩包内容，限制文件路径和资源、过滤 HTML／CSS、禁任意脚本或 IPC。词典数据和索引引擎的许可证按所选来源分别核查。本轮没有实现或加载词典。 [Yomitan 项目](https://github.com/yomidevs/yomitan) · [Yomitan 词典文档](https://yomitan.wiki/dictionaries/)
- **浮窗和文本事件。** Tauri 有多 WebviewWindow 和 Channel，Wails v3 有多窗口、置顶及事件总线。后续要实测全屏前台切换、焦点不被抢走、DPI／多显示器坐标、点击穿透，以及高频文本的丢弃／合并策略。首版无须预置插件系统或共享媒体模型。 [Tauri Window](https://v2.tauri.app/reference/javascript/api/namespacewindow/) · [Tauri Channel](https://v2.tauri.app/develop/calling-frontend/) · [Wails Window](https://wails.io/reference/window/) · [Wails 事件](https://wails.io/guides/events-reference/)

## 验证结果和进入开发前的检查

下表记录 Phase 0 初选时的证据。新增构建产物、macOS 实测和 Windows 待验收状态见 [Phase 0.5 验证报告](phase-0.5-validation.md)。

| 核查 | 本轮结果 | 仍需验证 |
| --- | --- | --- |
| 环境与源码 | macOS 26.4 ARM64，Go 1.27.1、Apple CLT，Rust 1.99.1 / Cargo 1.99.1 已安装在 `~/.cargo/bin`，当前 PATH 未包含它。Node 18.20.8 已结束维护。没有可用 Windows x64 测试会话。六个源码快照只做静态走读。 | 后续固定受支持的 Node LTS 和包含当前修复的 Go patch 版本，安装固定 Wails CLI。 [Node EOL](https://nodejs.org/en/about/eol) · [Wails v3.1.0 Go 配置](https://github.com/wailsapp/wails/blob/v3.1.0/v3/go.mod) |
| B · 原生探针 | [自建 Go 探针](../spikes/README.md)在 macOS 以 `GOOS=windows GOARCH=amd64 CGO_ENABLED=0` 交叉编译成功，产物为 Windows x86-64 PE。源码和文档已给出 Rust 路径。 | 在 Windows x64 运行正常退出、启动器先退出、路径错误三用例。在有 Job 的 CI 与普通用户桌面核验嵌套 Job 差异，随后用一个传统 32 位游戏和一个汉化启动器验证。 |
| A · 壳能力 | 官方命令、事件、对话框和窗口 API 以及竞品的调用链足以支持初选，未建双框架 demo。 | 推荐方案在 macOS 和 Windows 用最薄 smoke 验证绑定生成、事件、文件选择、SQLite 写读与错误传递。如试验窗口置顶，顺带实测焦点。 |
| C · 构建分发 | 文档和参考工作流证明工具链有对应路径，未从本工作区运行 Windows CI，也未制作安装包。 | 在 Windows x64 runner 构建固定版本的包，干净 Windows 上检查 WebView2 缺失的处理、安装／升级、库路径与封面持久化。一个额外 EXE 的资源路径可用自制 fixture 核查，第三方分发留待具体组件决定。 |
| 会话与资源 | 无产品级和等条件的 A/B 性能数据。 | 在候选壳实测双击及并发调用只生成一个进程／一条开放会话，强杀管理器后游戏继续，重开只结算已提交检查点，再开一次总时长不变。记录上述资源基线和采样条件。 |

## 代价与重评条件

- B 的主要代价是 v3 正式发布时间短，需要维护 CLI、Go 模块和 TS runtime 的配套版本。安装包步骤和 Win32 适配要在 Windows 实机上过一遍。同源 beta 项目能提供参考实现，无法代替这一轮验证。
- 若 v3 的 WebView2、签名安装、窗口或 IPC 出现可复现且难以维护的阻断，先判断是否属于框架。单窗口适配且 v2 能通过相同验收时可短暂采用 v2；需要多窗口、特定签名更新流程或 Tauri 已具备的稳定集成时，重新比较 A。切换壳通常解决不了同一批游戏的 Win32 权限、代理启动或进程身份问题。
- 若目标从约定样本扩大到大量提权、代理和早期 32 位组件，重评跟踪方案和产品支持范围。若文本采集成为近期核心，且验证显示所需 SDK／库只在 Rust 路径上可维护，再重评 A。若两栈同条件资源测量出现足以影响游戏运行的差异，拿实际 profile 重算成本。
- 待确认首版 Windows 最低版本、验收游戏／汉化启动器名单、崩溃恢复口径，以及在 Windows smoke 通过后是否接受 Wails v3.1.0 为起点。
