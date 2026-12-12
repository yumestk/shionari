# Shionari 应用架构

当前覆盖 Phase 1 骨架、Phase 2 本地游戏库和 Phase 3 VNDB 导入和 Phase 4A 本地启动及恢复。`ADR 0001` 已接受。采用 Wails 3.1.0、Go、React/TypeScript、SQLite 与 modernc.org/sqlite。Phase 0.5 的 `spikes/` 供对照和独立验收。 [MVP 需求](mvp-scope.md) · [ADR 0001](adr/0001-desktop-stack.md)

## 进程与依赖边界

Shionari 是单进程、单窗口的模块化单体。Wails 承载本地打包的 React 界面。Go 是应用数据和系统操作的入口，SQLite 是作品与会话的持久化来源。

```text
React UI
    │ Wails 生成的 TypeScript 绑定
    ▼
Go 应用入口与绑定服务 ── 生命周期 ── SQLite 打开与迁移
    │ 作品 CRUD、收藏、封面
    ▼
作品业务（校验、事务、查询） ─────────► SQLite
    └── 受管封面 ──────────────────────► 数据目录
```

| 边界 | 职责 |
| --- | --- |
| Wails 入口与生命周期 | 解析应用数据目录，打开 SQLite，完成迁移后注册服务和创建窗口。崩溃或初始化失败给出启动错误，保留文件。退出时停止新操作并关闭数据库。正式库与探针库使用不同目录。 |
| 绑定服务 | 只注册明确的 Go 业务方法，生成 TypeScript DTO 和调用绑定。校验请求类型，映射领域错误，限制本地能力。 |
| 作品业务 | 校验作品名称、解释可选启动路径，协调保存、查询和关联约束。业务和存储测试直接调用 Go，均不依赖 Wails runtime。 |
| SQLite | 用 `database/sql` 和 `modernc.org/sqlite` 打开库。使用参数化 SQL、事务、显式迁移及外键。作品字段、启动配置和历史按[数据模型](data-model.md)演进。 |
| 文件和封面 | Go 只从原生选图对话框取得待校验的封面源路径。UI 交付作品 ID，通过 Wails 资源入口读取受管副本。游戏目录与存档由用户和游戏维护。 |
| Windows 原生能力 | 后续的 EXE 启动、Job Object、进程句柄和窗口相关代码放在对应的 Go `*_windows.go` 文件中。按业务需求定义很窄的边界，把测试用的进程观察与计时替换放在实际接入时完成。通用模块不调用 Win32。 |

前端只收发 DTO。路径、SQL 和 Win32 句柄保留在各自的边界，前端没有通用 SQL、命令执行或文件系统接口。EXE 路径仅用于本机识别线索、比较和保存。对 VNDB 只发送作品名称搜索词或 ID。

## 建议目录

```text
main.go                    Wails 桌面入口、服务组装与退出
app.go                     Go 绑定服务、请求和响应
internal/
  library/                 作品业务、SQL 读写和受管封面
  exe/                     导入线索及目标平台路径校验
  vndb/                    Kana 查询、临时候选和图片请求
  storage/
    migrations/            嵌入的版本化 SQL
frontend/
  src/                     导航、游戏库、表单和显示状态
  bindings/                Wails 生成的 TypeScript 绑定
docs/                      需求、架构、数据设计和交接
spikes/                    Phase 0.5 的独立实验
```

`storage` 负责连接和应用迁移，作品查询与写入放在 `library`，避免把业务拆成通用 Repository、接口包和多层 DTO。封面文件与作品事务都由 `library` 协调。

## Walking Skeleton

| IPC | 输入与输出 |
| --- | --- |
| `CreateWork` | 请求为 `title` 和可空 `launchPath`。Go 校验后在一个事务内写作品及可选启动配置。提交成功后返回正式 `WorkSummary`。 |
| `ListWorks` | 返回稳定排序的 `WorkSummary[]`，供首次打开、重新加载和重启后恢复。默认按添加时间降序，以 ID 打破同时间的并列。 |
| `WorkSummary` | 含字符串形式的 `id`、`title`、可空 `launchPath` 和 UTC Unix 毫秒 `createdAtUtcMs`。按 Wails 生成的类型消费，不手写出入参的第二套类型。 |

1. 启动后显示首页、游戏库和设置的朴素导航，进入游戏库时查询列表。列表用加载、空库、加载失败和成功四种可识别状态。
2. 表单提交期间禁用再次提交。后端将 Unicode 空白标题判为错误。未填路径时只建立作品记录，已填路径以 Unicode 文本原样持久化。
3. 事务成功后用返回记录更新列表。字段错误保留用户输入并显示反馈。存储失败提示可重试，日志保留技术原因，面向用户的响应避免输出敏感路径或 SQL。
4. IPC 响应中断时重新查询 SQLite，以真实列表判断是否已有记录。关闭和重开时再次调用 `ListWorks`，无需前端缓存参与恢复。
5. 本轮骨架只写入与列出作品并保留可选路径。详情编辑、封面与 VNDB、实际启动、会话和热力图、评分感想、备份恢复按验收闭环逐步接入。

错误契约使用稳定错误码和字段信息，例如 `INVALID_TITLE` 关联 `title`，`INVALID_LAUNCH_PATH` 关联 `launchPath`，`STORAGE_UNAVAILABLE` 代表存储失败。前端根据错误码映射文案，并为未识别错误提供通用反馈。

## Phase 2 本地游戏库

- 新增 `GetWork`、`UpdateWork`、`SetFavorite` 和 `DeleteWork`。作品及启动配置同事务写入。清空路径删除配置行，字段更新保留 ID 和创建时间。
- 游戏库在前端按名称搜索，筛选进度或独立收藏，按添加时间或作品名称排序。详情通过 `GetWork` 读取。删除先经过原生 HTML 确认模态框。
- 封面通过 `ChooseCover` 和 `RemoveCover` 操作，IPC 不接收任意封面文件路径。Wails 资源中间件只响应指向当前 SQLite 引用的封面，只读且无目录索引。读取时核对命名和内容哈希，前端请求失败时显示占位。 [数据模型](data-model.md#phase-2-本地游戏库)

## Phase 3 VNDB 导入

- 独立导入视图使用 `ChooseEXE` 和 Wails v3.1.0 原生 `WindowFilesDropped`。仅接收 `data-file-drop-target` 指定的导入区事件。EXE 线索优先取有辨识度的父目录，其次取文件名主干。用户可改搜索词。Windows 对选择与保存的 EXE 检查本机绝对路径、普通文件和 MZ／PE 签名。macOS 保留手输的 Windows 路径文本，不按本机规则解释。 [Wails v3.1.0 原生拖放示例](https://github.com/wailsapp/wails/blob/4b454e443f6f11ccb64679c5c3d3f3bf5e6fb440/v3/examples/drag-n-drop/main.go)
- `SearchVNDB` 向官方 Kana `POST /vn` 用 `searchrank` 取得最多 5 个候选，形如 `v4` 的 ID 走精确查询。候选没有简介、角色和标签。用户主动选中后才精确查询完整资料。前端同时取消上一轮 IPC 并检查请求代次。搜索、候选和确认资料留在内存，确认句柄在 20 分钟后过期，用户需要时可重新查询或手动添加。
- HTTP 客户端请求超时 9 秒，查询串行且启动间隔至少 2 秒，收到 429 后遵守 `Retry-After`，缺少该响应头时暂停一分钟。当前官方限额为每五分钟 200 请求和每分钟一秒服务器执行时间，单请求执行上限三秒。应用使用有限字段和结果、接受服务器限流并避免自动重试。API 无需账号，按非商业使用条款接入。VNDB 数据库采用 ODbL，部分数据库内容采用 DbCL，简介与图片可能另有权利。本仓库和发布包不附送真实元数据或封面，界面标注来源及 VNDB ID。 [Kana 契约与使用条款](https://api.vndb.org/kana) · [VNDB 数据许可](https://vndb.org/d17) · [VNDB 上游数据库许可说明](https://g.blicky.net/vndb.git/plain/util/dump/README.txt?h=2.29)
- 缩略图使用短期本机资源句柄，HTTP 响应禁止缓存。只有有投票且 `image.sexual` 小于 1 的封面可预览或下载。Go 只接受 Kana 返回的 `https://t.vndb.org` 封面路径，拒绝重定向、异常主机与任意前端 URL，限制并发和字节，复用本地封面校验。简介移除常见格式标记和剧透块，剩余内容以纯文本渲染。
- `SaveImport` 提交作品、VNDB 元数据及可选 EXE。路径疑似重复时可打开已有作品或确认继续独立保存。详情页 `LinkVNDB` 只更新资料元数据与用户勾选的标题、简介。封面在资料提交后独立下载并经原有事务置换，失败返回部分成功和明确提示。 [数据模型](data-model.md#phase-3-vndb-元数据与导入)

## Phase 4A 本地启动与进程归属

1. 卡片或详情发起 `StartGame`。Go 在 SQLite 立即写事务内重读作品和 EXE，为该作品写入唯一启动占位并提交。更新路径和删除在各自事务内检查同一占位，另一 Shionari 实例也受约束。保存其他资料仍可进行。相同 EXE 的不同作品分别占位、创建独立 Job，Shionari 不合并记录。游戏自行实施的单实例行为超出此边界。
2. Windows 层再次校验已锁定的路径，以 EXE 目录为工作目录。传入明确的应用路径和 Windows 转义后的命令行，挂起创建进程，将它分配给本次随机命名的 Job。成功分配后在恢复线程前记录初始进程的 PID 和创建 FILETIME，然后恢复线程。确认恢复后标记为运行。
3. 创建线程和初始进程 HANDLE 由启动代码关闭。恢复前失败只补偿刚创建且由原始 HANDLE 确认归属的进程，等待终止确认后才解除占位。补偿或提交结果不确定时保留占位。Job HANDLE 移交给 Go 监视器，观察到 Job 活动进程为零或应用关闭时释放。Job 关闭不会终止游戏。启动器退出且 Job 仍有活动进程时，作品继续运行。
4. 初始进程身份由 PID 与创建 FILETIME 共同确认。重开可只按持久化的随机 Job 名尝试打开原 Job，验证尚存的初始进程确在 Job 中。已退出或被复用的初始 PID 不影响对已打开原 Job 内子进程的观察。自动清除占位要求原 Job 的零活动成员证据。打不开或无法查询原 Job 时显示跟踪中断并阻止再次启动，符合下文条件时可人工解除。Windows 可能在最后一个用户 HANDLE 关闭后无法再按名称打开该对象。不会扫描或按名称认领外部进程。已有启动器可将工作交给外部代理，提权或离开 Job 的链路不在本轮跟踪承诺内。
5. 进程创建无法和 SQLite 原子提交。创建进程到保存身份之间崩溃，可能遗留未恢复的挂起进程。已分配到恢复结果写库之间崩溃，也可能无法确认是否执行过。两种情况保留不确定占位，不自行认定退出、终止或重启。监控用单循环采样并通知前端重读 Go 状态。安装状态、运行状态和游玩进度分别维护。

[Microsoft Job Objects](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects) · [Windows 内核对象命名空间](https://learn.microsoft.com/en-us/windows/win32/termserv/kernel-object-namespaces)

## Phase 4A.1 启动占位恢复

Windows 验收记录 `6ff1fb5` 中最后一个 Job HANDLE 关闭后，按名称打开原 Job 返回 Win32 2，当时末级子进程仍然存活。通过同一 Job HANDLE 查询到活动成员为零才能作为所有可归属成员退出的证据。PID 与创建时间只识别初始进程。它已退出或 PID 已被复用时，后代仍可能继续运行。 [Windows 实机证据](validation.md#phase-4a--windows-本地启动与进程归属) · [Microsoft Job Objects](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects)

- `starting` 与 `assigned` 阶段仍可能创建进程或恢复线程。只有可靠确认原启动者已退出才继续评估恢复；启动者身份不可读时保留占位。已分配但未确认恢复的活跃 Job 仍显示跟踪中断，进程可能处于挂起状态。已确认恢复的活跃 Job 正常跟踪。对身份完整的占位，可靠零成员且已知初始进程退出时可自动解除。
- 原 Job 名称不存在且已知初始进程已退出或 PID 已复用时提供人工确认。原 Job 权限或查询异常、原 Job 有活跃成员，或已知初始进程仍存活、身份不可确认时拒绝解除。若崩溃发生在写入进程身份之前，缺失 Job 或零成员无法排除 Job 外的挂起进程。若用户需要解除，先重启 Windows，再明确确认没有游戏及启动器在运行。这里的重启由用户确认，应用没有用重启次数或时间推断进程退出。
- 主动重新检查直接请求 Go 的最新状态。人工确认绑定当时的完整占位快照摘要。提交时采用 SQLite 立即写事务，重读占位，比较 token、阶段及双方进程身份，重新进行只读的 Win32 观测，再按同一行的完整条件删除。监视器的自动删除也匹配完整快照。旧操作不能清除后来的新占位。跨进程数据库写入可以串行化，外部进程和名称空间观测无法与数据库原子化。权限异常持续阻止解除。名称丢失时完全不可见的后代仍需用户核实。
- 解除 IPC 区分 `job_empty` 和 `user_confirmed`。后者只释放应用的占位，始终保留中断语义，可以作为未来 4B 的显式恢复输入。两个分支都不会关闭游戏进程或立即启动游戏。

## 文件选择取消

封面选择和 EXE 选择共用 Phase 2 适配，将 macOS 空选和 Wails v3.1.0 在 Windows 返回的内部取消错误统一为 `null`。Windows 只按固定版本直接返回的精确错误文本识别取消。空选保留已有封面，真正的对话框错误返回 `FILE_DIALOG_FAILED`，选中文件后发生的读取或图片校验错误保留独立反馈。 [Wails HRESULT 映射](https://github.com/wailsapp/wails/blob/4b454e443f6f11ccb64679c5c3d3f3bf5e6fb440/v3/internal/go-common-file-dialog/cfd/hresult.go#L5) · [Windows 单选返回](https://github.com/wailsapp/wails/blob/4b454e443f6f11ccb64679c5c3d3f3bf5e6fb440/v3/pkg/application/dialogs_windows.go#L411)

## 验收计划

- Go 测试使用临时数据库。覆盖有效写入、Unicode 空白标题拒绝、可选启动路径、Unicode 标题和 Windows 路径、事务失败时无半条记录、关闭重开回读、迁移重复执行后旧数据保留。
- macOS 验证绑定生成、TypeScript 类型检查、前端构建和实际界面的结构化错误及重开回读，再交叉编译 Windows x64。区分构建和实际运行记录。
- Windows QA 使用后续待验收源码对应的构建产物，在独立测试数据目录以普通权限运行。确认空库、拒绝空白标题、成功添加无路径和带 Unicode 路径的作品、关闭重开后使用同一 ID 回读，并在 `docs/validation.md` 记录版本、源码提交和实际结果。

## Phase 4B 游玩会话与计时

- 复用 650 ms Job 观测。只有持久化阶段为 `running`、且原 Job 返回至少一个活动成员时，才能取得计时权或延续计时。挂起、启动失败和无归属观测均不产生时长。一个 Job 每次只算一份，启动器退出不影响仍活跃的后代。后台运行计入时长，用户的游玩进度独立。
- 观测者可以有多个。SQLite 立即事务、每作品唯一开放会话和进程 PID／FILETIME 决定谁能写。每次取得所有权使用新会话 ID。活着或无法辨认的所有者不得被抢占，已确认死亡的所有者仅按已保存的检查点中断结算。在认领事务内重新确认 Job 后才取新会话的起始采样，避免与前一所有者的最终检查点重叠。
- Windows 用含休眠和不含休眠的两种单调中断计数比较，UTC 只记录日期并用于检测跳时。相邻可信活跃观测之间累计，退出到零成员的尾段不猜测。超过 2 秒的间隔、两种单调计数相差超过 5 ms、UTC 与单调计数相差超过 150 ms，均开始新段，不跨间隔补计。前端只显示读取结果。 [含休眠的中断时间](https://learn.microsoft.com/en-us/windows/win32/api/realtimeapiset/nf-realtimeapiset-queryinterrupttimeprecise) · [不含休眠的中断时间](https://learn.microsoft.com/en-us/windows/win32/api/realtimeapiset/nf-realtimeapiset-queryunbiasedinterrupttimeprecise)
- Windows 时钟按 API Set 契约 `api-ms-win-core-realtime-l1-1-1.dll`、`kernel32.dll`、`kernelbase.dll` 的顺序从系统模块解析两项 Precise API。同一进程缓存首个完整组合或解析失败，并记录一次诊断。若不可用，界面保留进程运行状态并提示无法记录时长。 [API Set 加载](https://learn.microsoft.com/en-us/windows/win32/apiindex/windows-apisets) · [契约中的两个 Precise API](https://learn.microsoft.com/en-us/uwp/win32-and-com/win32-apis#apis-from-api-ms-win-core-realtime-l1-1-1dll)
- 约 5 秒写一个检查点，以会话 ID、所有者和版本校验当前段的绝对时长。写失败或结果不确定时停止旧连续段，回到数据库已提交的证据，不重放旧增量。正常关闭管理器时最后检查原 Job，保存仍能确认的时长并关闭自己的会话，游戏继续运行。Job 观测中断时关闭本端会话，后续可信观测另开会话。
- 原 Job 零成员、人工解除和启动补偿均在移除占位的同一事务中结算相同 token 的开放会话。可信零成员通常记正常退出。若进程身份已确认计时所有者死亡，旧会话仍以中断关闭。人工解除与启动补偿只可记为中断。观测者代结算只使用已提交时长。退出与崩溃时的观测误差以采样／检查点为限。Phase 4B 不改变原生启动、归属和人工恢复判断。

## Phase 6A 设置与应用偏好

外观状态由顶层 React 应用持有，首次通过 `GetAppearance` 从 SQLite 读取偏好与默认值。滑块先更新共享的 CSS 参数，停止输入约 280 ms 后写入。写入队列同一时间只提交一份完整快照，旧响应只确认其对应版本，无法覆盖更新的预览。发生存储错误时保留草稿，并提供重试。

首次成功读取偏好后，正常关闭窗口或从系统菜单退出时，Wails 先要求 WebView 提交当前草稿。收到 SQLite 提交确认才继续关闭。保存失败时窗口保留，用户可以重试或主动放弃未保存的调整。强制结束进程只能保证此前已确认的提交。该流程沿用原有应用关闭与游戏生命周期。

`GetAppDetails` 返回启动时解析的实际数据目录及从仓库 `VERSION` 嵌入的应用版本。目录相关 IPC 不接收调用者指定的路径。Go 校验目录后，macOS 使用系统 `open`，Windows 使用 ShellExecute 的 `open` 动作，路径作为独立参数。复制使用系统剪贴板。关于页只允许打开预设的仓库、许可证及组件声明 URL。

外观的模糊、亮度只作用在预览和作品背景图像本身。全局动效由应用根节点的 `data-motion` 和 CSS 变量控制，跟随系统时由媒体查询即时响应系统偏好。「关闭」使用零时长控件过渡并移除背景淡入和封面缩放，保留选中边框和键盘焦点。

## Phase 6B 备份与恢复

设置页通过 Wails 原生对话框选定位置，先等待外观队列提交，再调用 Go 维护操作。Go 在数据库读取、写入、启动及本地图片入口协调维护。跨实例的共享与独占由数据目录文件锁决定。任意启动占位或开放会话均阻止维护。备份使用 SQLite 一致性快照及同一持锁区间内引用的受管资源。

恢复经隔离预检、令牌确认、回退 ZIP 和新库验证后，以单个活动指针提交。提交后关闭旧连接并要求退出重启。启动只打开指针指定的整套库，无法校验时保留现场并报告错误。设置仍显示实际数据根，受管资源与 SQLite 使用同一活动库位置。[设计与故障边界](backup-restore.md)

## Phase 6B.1 个人游玩档案

作品详情复用既有导航与样式。个人档案表单与按日补录表单通过独立 IPC 保存，后端校验输入并沿用维护门禁。提交后发出既有 `profile:changed` 事件，由详情和个人档案重新读取持久化快照，取消已过期查询。游戏库评分排序使用十分位整数，未评分排最后。同分按创建时间和 ID。

按日补录以日历日期参与最近游玩排序。首页未配置安装路径时提供作品详情入口。启动、Checkpoint、结算和退出逻辑由原有服务继续负责。恢复旧版 ZIP 在隔离库中迁移后重算数据库哈希，沿用此前活动库指针提交协议。[数据模型](data-model.md#phase-6b1-个人游玩档案) · [备份兼容](backup-restore.md#phase-6b1-旧归档升级)
