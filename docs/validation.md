# Windows 验收交接

## W2 / W3 真实作品入口 · 2026-12-18

独立分支 `codex/windows-real-lifecycle-1218`，研究起点 `489da25`，产品仍为 `a86af2b`。仅测隔离副本到标题菜单。见[兼容性矩阵与建议](qa/windows-real-1218/README.md)、[方法](qa/windows-real-1218/method.md)、[逐例事件](qa/windows-real-1218/evidence/)和[离线校验](qa/windows-real-1218/verify.py)。

- D、E 在可见桌面达到标题，入口持续持有游戏窗口，正常结束分别少记 63、506 ms。未观察到独立启动器或常驻助手。现有证据支持 v0.1 暂缓通用计时目标设置。保留前轮合成反例，不推算兼容率。
- W2 在 E 复现。关窗结清 58,201 ms，重开同一游戏进程仍活，原 Job 错误 2，时长未续，游戏退出再开仍留占位。优先处理关窗与明确退出。
- W3 增补失败启动。D 私有桌面只出现 Direct3D 失败提示，拒绝重试后退出码 0，已入账 26,048 ms。F 可见桌面直启和管理器启动同码异常，后者记 766 ms。请区分进程运行与有效游玩，不以 job_empty 推断已进入游戏。

## W2 / W3 专项研究 · Windows x64 · 2026-12-17

承接 `4de09eb`，独立研究分支 `codex/windows-lifecycle-research-w2-w3`。仅研究，没有修复生产版或调整 ADR。W1 仍由 macOS 开发端处理。[判断与待决](qa/windows-lifecycle/README.md) · [平台与源码边界](qa/windows-lifecycle/mechanisms.md) · [复核步骤](qa/windows-lifecycle/reproduce.md) · [原始证据](qa/windows-lifecycle/evidence/replay.jsonl)

- W2 建议区分关窗隐藏与明确退出。已确认直启根或已登记子进程在原 Job 缺名时可从新采样点续计。缺名不能自动清占位。崩溃后才出生的后代需要额外成员证据。第二实例可接手，须明确显式退出作用域。
- W3 建议独立判断启动占位和计时资格。相同进程与窗口序列可分别表示游戏转助手、启动器转游戏。无可信角色时需要产品决定确认方式。保留原 Job 的零成员判断和唯一写权，避免其他观察者先关闭会话丢掉尾段。
- 交接复核可从仓库根目录运行 `python3 -B spikes/windows-lifecycle/verify.py`。合成实验仍需正式产品与授权样本验收，不能作为发布放行依据。

## Release Integration QA 02 · Windows x64 · 2026-12-17

**不建议发布。** 验收基线 `a86af2b5a35b53c78a37477fff0c2550d1fe297b`，独立分支 `codex/windows-release-qa-1217`。开发端请先处理 W1，再确认 W2 和 W3 的计时边界。[判断及证据](qa/windows-release-1217/README.md) · [复现和复验方法](qa/windows-release-1217/reproduce.md)

| 编号 | 交给 macOS 开发端的复现与验收条件 |
| --- | --- |
| W1 · 阻断 | LF 生成的历史 v7 和 v8 均可用 CRLF 构建打开，随后创建备份失败。当前库异源时，合法 ZIP 预检成功仍无法通过恢复前回退阶段。反向也复现。请运行 [schema_eol.py](qa/windows-release-1217/schema_eol.py)，并复核已生成的两类数据库及混合迁移库。避免放宽对真正异常 Schema 的拒绝。 |
| W2 · 高 | 单实例正常关闭或强退后，重开时 x86 后代仍在，原具名 Job 无法打开，接下来 11 秒新增 0。历史检查点未重复。第二实例提前观察则可接续。[生产脚本](qa/windows-release-1217/native.py) |
| W3 · 高 | 游戏本体 7,392 ms，助手继续 11.5 秒，生产版计入 18,608 ms。现设计统计整个 Job。请保留启动器先退的正例，用[助手反例](qa/windows-release-1217/scene.c)复核产品定义。 |

同构建 v8 归档恢复、占用保护、回退、档案与卸载保留历史的受测路径通过。私有桌面未验证系统 IME、跨屏和前台体验。没有本轮授权的真实游戏样本。未经验证的场景不继承前次结论。未修改业务源码、开发端交接或 ADR。

## Phase 0.5 实机验收

验收日期为 2026-11-29。目标机为 Windows 11 家庭中文版 x64，25H2，OS Build 26200.9974。系统级 EdgeUpdate 注册的 WebView2 Runtime 版本为 158.0.4370.45。Job Object 在普通用户 PowerShell 中完成复测。桌面交互使用普通用户会话。受限 PowerShell 的失败单独记录。交互返回值通过 Computer Use 可访问性树取得。

源码基线为 `ac7fe49d2e31f3e1c4a79c81bc6a35e151b99fe9`，预发布标签 `phase-0.5-windows-validation` 指向该提交。本轮从 GitHub 重新下载 ZIP 并校验发布哈希，逐一确认 ZIP 内四个 EXE 与此前 Windows 实机使用的 EXE 具有相同 SHA-256。已有运行证据沿用。 [开发交接](development.md) · [验收指南](windows-acceptance.md) · [GitHub 预发布](https://github.com/yumestk/shionari/releases/tag/phase-0.5-windows-validation)

### 产物校验

| 文件 | 结果 | SHA-256 |
| --- | --- | --- |
| `phase-0.5-windows-x64.zip` | PASS | `b833b3962e376815041fc805b008a42f25042224a2f0881ad4f5b583027614ec` |
| `job-probe-x64.exe` | PASS | `a61e3d78cc05c36a54dfedf2cdb2c604cf89638e6517750c48361f1d831b2c7e` |
| `job-fixture-x86.exe` | PASS | `a4eb4dacf901bd63b4be29a27e9289a361efbded24ac49785f0c22592ba02e45` |
| `wails-spike.exe` | PASS | `766ab59af8894eae78c79a8b7bca4c63da20540ea587e2d1c90abaaf7955a458` |
| `wails-spike-amd64-installer.exe` | PASS | `63a41cf9f699352a8c24fc79be364e0d7e6ff7bc5266ade57043672a494dee55` |

### Job Object

| 用例 | 结果 |
| --- | --- |
| `TestJobTracking/game` | PASS |
| `TestJobTracking/launcher` | PASS |
| `TestJobTracking/missing` | PASS |
| `TestJobTracking/x86` | PASS |
| `TestManagerCrash` | PASS |
| `TestJobIsolation` | PASS |

第一次在受限 PowerShell 按指南直接传参时退出码为 `2`，未进入测试。首条错误为 `flag provided but not defined: -test`。用下方数组传参后，受限环境和沙箱外普通用户环境均运行六项并返回 `0`。六项共用探针进程退出码。

```powershell
$probeArgs = @('-test.v', '-test.run=^(TestJobTracking|TestManagerCrash|TestJobIsolation)$', '-test.count=1')
.\job-probe-x64.exe @probeArgs
$LASTEXITCODE
```

普通用户复测输出：

```text
=== RUN   TestJobTracking
=== RUN   TestJobTracking/game
PASS
=== RUN   TestJobTracking/launcher
PASS
=== RUN   TestJobTracking/missing
=== RUN   TestJobTracking/x86
PASS
--- PASS: TestJobTracking (0.20s)
    --- PASS: TestJobTracking/game (0.02s)
    --- PASS: TestJobTracking/launcher (0.05s)
    --- PASS: TestJobTracking/missing (0.01s)
    --- PASS: TestJobTracking/x86 (0.13s)
=== RUN   TestManagerCrash
PASS
--- PASS: TestManagerCrash (0.06s)
=== RUN   TestJobIsolation
PASS
--- PASS: TestJobIsolation (0.02s)
PASS
LASTEXITCODE=0
```

### Wails 便携版与 SQLite

| 检查 | 结果 | 实际证据 |
| --- | --- | --- |
| 普通用户桌面启动及窗口生命周期 | PASS | 两轮均出现窗口。最小化、还原后仍可读取 SQLite。两次关闭的进程退出码均为 `0`。 |
| Go IPC 和 SQLite 读写 | PASS | 初次读取返回 `platform: windows/amd64` 和 `records: []`。写入返回 `{"id":1,"text":"phase05 日本語"}`，随后读取只有该记录。 |
| Go 结构化错误 | PASS | 返回 `{"error":"Test text is required","cause":{"code":"EMPTY_TEXT","message":"Test text is required"}}`。复读仍只有 ID `1`。 |
| Go 事件 | PASS | 前端事件监听区域显示 `GO_EVENT_OK`。 |
| 原生文件选择成功 | PASS | 选择自建 `phase05-file-picker.txt`，返回测试文件的完整路径和 `cancelled: false`。 |
| 原生文件对话框取消 | FAIL | 点「选择文件」并按 Esc。实际返回 IPC 错误 `{"error":"cancelled by user","cause":{}}`，预期为 `{"path":"","cancelled":true}`。 |
| 关闭重开后的 SQLite 回读 | PASS | 两轮使用同一独立临时目录。第二轮读回相同数据库路径、ID `1` 及原样文本 `phase05 日本語`。 |
| 受限 PowerShell 启动 | FAIL | 创建 WebView2 环境后创建 controller 失败，进程退出码 `1`。普通用户桌面两轮启动均未复现。 |
| 实体屏幕上的结果文字可读性 | NOT TESTED | Computer Use 截图中的 WebView 内容区呈黑色，结果文字由可访问性树读取。 |

便携版受限启动的首条应用错误与堆栈首帧：

```text
2026/11/29 17:09:18 [WebView2] Environment created successfully
2026/11/29 17:09:18 [WebView2 Error] error creating controller with 8000ffff: Catastrophic failure
1: github.com/wailsapp/wails/v3/internal/webview2/pkg/edge.(*Chromium).errorCallback
   github.com/wailsapp/wails/v3@v3.1.0/internal/webview2/pkg/edge/chromium.go:206
```

### 安装、卸载及剩余覆盖

| 检查 | 结果 | 实际证据 |
| --- | --- | --- |
| NSIS 当前用户安装 | PASS | 安装器退出码 `0`。核对 `%LOCALAPPDATA%\Programs\Galgame Phase 0.5 Spike`、安装 EXE、卸载器、HKCU 注册项和快捷方式。安装后的主 EXE 哈希与便携 EXE 一致。 |
| 开始菜单快捷方式与安装版重开回读 | PASS | 开始菜单显示新入口，两次从 PowerShell 调用其 `.lnk` 均启动安装版。默认库位于 `%APPDATA%\GalgamePhase05Spike\probe.sqlite`。从空库写入 ID `1` 和 `phase05-installed 日本語`，退出重开后从相同路径读回。 |
| 开始菜单内直接点击启动 | NOT TESTED | 菜单入口已看到。Computer Use 无法直接点击该宿主窗口。 |
| 已安装应用中的卸载操作与退出码 | NOT TESTED | 设置中确认条目为 `Galgame Phase 0.5 Spike 0.1.0`。用户报告已卸载。QA 未直接观察卸载操作、向导或退出码。 |
| 卸载后状态 | PASS | 实查安装目录、应用 EXE、卸载器、开始菜单和桌面快捷方式均已移除，HKCU 匹配卸载条目为 `0`。默认测试数据库仍保留。 |
| WebView2 缺失环境的安装引导 | NOT TESTED | 目标机已有 WebView2。 |
| 真实游戏与汉化启动器 | NOT TESTED | Job 探针使用自建测试进程。真实游戏及其启动链、会话归属和计时仍需样本验收。 |

### Walking Skeleton 开发门禁判断

现有 Phase 0.5 问题**不构成当前 Walking Skeleton 的技术阻断**。普通用户桌面上的 Go IPC、结构化错误和 SQLite 重开回读已有运行证据。骨架设计使用手输可选路径，仅创建和列出作品。原生对话框取消异常会影响后续文件选择功能，接入时须验证选中、取消和非取消错误三条路径。受限 PowerShell 启动错误仍影响该环境下的 GUI 验证。真实游戏、完整卸载过程和缺少 WebView2 的安装引导仍有覆盖缺口。 [骨架范围与验收计划](application-architecture.md#walking-skeleton)

正式 Walking Skeleton 的 Windows 实机结果为 **NOT TESTED**，等待对应源码与构建交接。ADR 0001 维持 **Proposed**，是否接受 ADR 并进入正式实现由项目负责人决定。 [ADR 0001](adr/0001-desktop-stack.md)

## Phase 1 Walking Skeleton 实机验收

验收日期为 2026-11-29。目标机为 Windows 11 家庭中文版 x64，25H2，OS Build 26200.9974，系统级 WebView2 Runtime 158.0.4370.45。两次均以普通用户令牌在桌面会话 Session 1 启动同一份便携 EXE，并使用同一个新建的隔离数据目录，数据库为 `%TEMP%\Shionari-Phase1-QA-<GUID>\data\shionari.sqlite`。本轮沿用已有 Phase 0.5 记录。

源码提交为 `cddf726cfd98be2a141e0342e1c7b7e93601b5fb`，标签 `phase-1-walking-skeleton` 解析到该提交。ZIP 与开发交接给出的 SHA-256 一致，解压后的 EXE 与发布包 `SHA256SUMS.txt` 一致。 [开发交接](development.md) · [GitHub 预发布](https://github.com/yumestk/shionari/releases/tag/phase-1-walking-skeleton)

| 产物 | 结果 | 实测 SHA-256 |
| --- | --- | --- |
| `shionari-phase1-windows-x64.zip` | PASS | `d8a6c78b949d295266ce56bf81c89b81a74f508c91064d0081e0d1f6c6c663ac` |
| `shionari.exe` | PASS | `c10e06e2810ac0e77f1f1f86bfc0615e99d253f106ae1a7f7ba614614bb16865` |

### 实机用例

| 检查 | 结果 | 实际证据 |
| --- | --- | --- |
| 普通用户桌面启动和窗口关闭 | PASS | 两个独立进程均打开 `Shionari（潮鳴り）` 窗口，通过标题栏关闭。两次退出码均为 `0`。 |
| WebView 可视渲染 | **FAIL** | WebView 内容区为黑底，导航按钮、输入框和添加按钮可见，页面标题、字段标签、反馈及作品列表文字不可读。普通窗口、最大化窗口及重开后均观察到。Windows 自带截图工具的全屏采集独立确认了同样画面。 |
| 首页、游戏库、设置切换 | PASS | 点击三个导航按钮，可访问性树分别返回首页及「打开游戏库」、游戏库及表单、设置及「暂无可用设置。」。可视文字问题见上一项。 |
| 空库及空白名称拒绝 | PASS | 初始显示「游戏库暂无作品。」。空字符串和 Unicode 空白均触发「请输入有效的作品名称。」。列表仍为空，首次有效提交前只读查询 SQLite 的作品数为 `0`。 |
| 添加无路径作品 | PASS | 输入 `潮鳴り`，留空路径，返回「已添加作品。」。该作品出现在列表中，SQLite 中的启动路径为 `NULL`。 |
| 添加 Unicode 路径作品 | PASS | 输入 `同じ海` 及 `C:\作品\潮鳴り\起動 ファイル.exe`，返回「已添加作品。」。列表恰好两条，路径保留原样。 |
| 重开后回读及记录一致性 | PASS | 重开自动加载两条作品。可访问性树中的标题、路径和列表顺序与关闭前一致。同一 SQLite 文件的只读查询确认作品数、ID、标题和路径全部相同。 |
| 其他 Windows 主题或环境的渲染覆盖 | NOT TESTED | 本轮使用测试机原有的桌面设置和 WebView2 版本。 |

### 重启前后数据证据

用 Windows 系统 SQLite 库以只读方式查询 `works` 和 `launch_configs`，按新建时间倒序、ID 倒序。首轮关闭前和第二轮重开后均为 `count=2`，实际输出如下：

| 列表顺序 | ID（前 → 后） | 标题（前 → 后） | 启动路径（前 → 后） |
| --- | --- | --- | --- |
| 1 | `2` → `2` | `同じ海` → `同じ海` | `C:\作品\潮鳴り\起動 ファイル.exe`，前后一致 |
| 2 | `1` → `1` | `潮鳴り` → `潮鳴り` | `NULL` → `NULL` |

### 首个失败及退出日志

启动后定位到默认游戏库即能观察到可视渲染问题。黑底上看不到标题、表单标签和空库提示。添加作品后，列表和反馈文字仍无法从窗口画面读取，而可访问性树包含两条记录及原样路径。Windows 截图工具捕获的是相同桌面上的画面，复现了 Computer Use 单窗口截图中的表现。两次 stderr 都只有 WebView2 环境创建成功的日志，未产生相应渲染错误行。

```text
2026/11/29 21:34:40 [WebView2] Environment created successfully
ROUND=1 EXITCODE=0
2026/11/29 21:38:01 [WebView2] Environment created successfully
ROUND=2 EXITCODE=0
```

**本轮结论为 FAIL。** 骨架的导航、表单校验、写入与持久化用例已取得通过证据。普通用户桌面的页面文字可读性未达到实机验收要求。

## Phase 1 Windows 渲染复验

复验日期为 2026-11-29。使用原验收机器，Windows 11 家庭中文版 x64，25H2，Build 26200.9974，系统级 WebView2 Runtime 158.0.4370.45。三次启动均使用普通用户令牌和桌面会话 Session 1，使用同一个新建的 `SHIONARI_DATA_DIR` 临时目录。前两次启动时 Windows 和应用模式均为浅色，第三次均为深色。结束后已恢复原浅色模式，并核对两项模式值和当前主题文件均与测试前一致。

源码 `1f8285a28f10d5b7f8d5a68c14ea77137094ca5c` 与预发布标签 `phase-1-windows-render-fix` 一致。使用 GitHub 预发布便携版。 [开发交接](development.md) · [预发布](https://github.com/yumestk/shionari/releases/tag/phase-1-windows-render-fix)

| 产物 | 结果 | 实测 SHA-256 |
| --- | --- | --- |
| `shionari-phase1-windows-render-fix-x64.zip` | PASS | `750cb5cbdf1b229019103b70555e57f7b68669bb7633ff40299dda61f37687b6` |
| `shionari.exe` | PASS | `e95ab4bcffb46e87c46a10c96af148f252df4377d6927e99097877b1360347e8` |

### 实机结果

| 用例 | 结果 | 实际证据 |
| --- | --- | --- |
| 原环境下的页面可读性 | PASS | 普通窗口首屏呈白底深色文字。应用标题、游戏库标题、表单标签、按钮及「游戏库暂无作品。」直接可读。 |
| 首页、游戏库、设置 | PASS | 浅色和深色系统模式均实测切换三个页面。「首页」「打开游戏库」「暂无可用设置。」及游戏库表单均清晰可见。 |
| 空白校验 | PASS | 浅色空库提交后可见「请输入有效的作品名称。」及红色边框，SQLite 作品数为 `0`。深色下再次提交空白，仍可读同样提示，已有两条记录保持不变。 |
| 成功反馈、Unicode 标题及路径 | PASS | 浅色下两次均可见「已添加作品。」。两条标题及含日文和空格的完整路径可读。切到深色并重开后，两条标题与完整路径仍可读。 |
| 最大化、还原及重开 | PASS | 浅色下实际操作最大化及还原，深色下也观察了普通和最大化窗口。浅色重开和深色重开均无黑底不可读现象。三个进程通过标题栏关闭，退出码均为 `0`。 |
| 重开前后数据一致 | PASS | 第一次关闭前、浅色重开后、深色复验退出后均只读查询同一 SQLite。三次均为两条且 ID、标题、路径和顺序完全一致。 |
| Windows 浅色、深色及主题还原 | PASS | 系统颜色设置完成浅色到深色切换，运行中的窗口仍可读，深色新进程也正常。Windows 标题栏随主题变化，WebView 内容在两种模式下均保持白底深色文字。结束后还原浅色，应用和系统模式值均回到 `1`，当前主题文件仍为 `Custom.theme`。 |
| 原版黑底的具体触发条件 | NOT TESTED | 本轮验证修复包在原机器及两种模式下的可读性。根因仍待独立验证。 |
| 其他 Windows 构建或 WebView2 版本 | NOT TESTED | 本轮仅覆盖上述原失败机器。 |

### SQLite 和进程证据

| 列表顺序 | ID（复验前后） | 标题 | 路径 |
| --- | --- | --- | --- |
| 1 | `2` → `2` | `同じ海` | `C:\作品\潮鳴り\起動 ファイル.exe` |
| 2 | `1` → `1` | `潮鳴り` | `NULL` |

三次 stderr 均只有 `[WebView2] Environment created successfully`，时间分别为 22:37:14、22:39:19、22:40:04。进程退出码依次为 `0`、`0`、`0`。本轮未观察到新的失败日志。

### Windows 原生截图

两张图均由 Windows 自带截图工具全屏采集并保留原始 PNG，与 Computer Use 窗口画面相符。

- 浅色原环境，显示成功反馈、Unicode 标题及完整路径。 [浅色桌面原图](evidence/phase-1-windows-render-fix/windows-light.png)
- 深色重开后，显示红色边框、空白校验反馈及两条已持久化作品。 [深色桌面原图](evidence/phase-1-windows-render-fix/windows-dark.png)

**本轮渲染复验结论为 PASS。** 上方首次实机验收的 FAIL 仍对应旧产物 `cddf726`。本次结果确认修复包在所测环境的可读性，原版根因仍未确认。

## Phase 2 本地游戏库实机验收

验收日期为 2026-11-29 至 2026-11-30（UTC+8）。目标机为 Windows 11 家庭中文版 x64 25H2，Build 26200.9974，WebView2 Runtime 158.0.4370.45。所有进程均使用普通用户令牌和桌面 Session 1。用 Phase 1 实机程序从空目录创建旧库，Phase 2 使用同一 `SHIONARI_DATA_DIR`。库、封面和五个合成原始文件均在独立临时目录，数据库检查使用 Windows 自带 SQLite 的只读接口。下列结果来自 Windows 实际应用窗口、进程日志和文件检查。 [开发交接](development.md)

目标标签 `phase-2-local-library` 解析到源码 `04ea33bb56b9989e38b193c8170927dd2a057097`。Phase 1 对照使用 `phase-1-windows-render-fix`。下载两个 ZIP 并逐一计算 ZIP 与解压后 EXE 的 SHA-256，均与交接记录一致。 [Phase 1 预发布](https://github.com/yumestk/shionari/releases/tag/phase-1-windows-render-fix) · [Phase 2 预发布](https://github.com/yumestk/shionari/releases/tag/phase-2-local-library)

| 产物 | 结果 | 实测 SHA-256 |
| --- | --- | --- |
| Phase 1 `shionari-phase1-windows-render-fix-x64.zip` | PASS | `750cb5cbdf1b229019103b70555e57f7b68669bb7633ff40299dda61f37687b6` |
| Phase 1 `shionari.exe` | PASS | `e95ab4bcffb46e87c46a10c96af148f252df4377d6927e99097877b1360347e8` |
| Phase 2 `shionari-phase2-windows-x64.zip` | PASS | `9d97cf631ef5fa010d7f7f9b697a45fc6600fb56bf7f3d0903336dea11054e56` |
| Phase 2 `shionari.exe` | PASS | `20721ceae7fc261c00c03ead54bf9a0f7937f26744cc16465fe78136b6aa207f` |

### 实机用例

| 用例 | 结果 | 实际证据 |
| --- | --- | --- |
| Phase 1 旧库增量迁移 | PASS | `PRAGMA user_version` 从 `1` 升到 `2`。旧作品迁移前后 ID `1`、标题「旧库 潮鳴り」、创建时间 `1795965719871` 与完整启动路径逐项相同。首次打开详情，原路径可读，新字段为未游玩、未收藏、无封面。 |
| 新增、空白拒绝、详情及收藏 | PASS | 新增 `Alpha 10`（游玩中）、`Alpha 2`（已通关）、`同じ海`（已搁置），对后两项收藏后相应进度保持不变。空白提交显示「请输入有效的作品名称。」，新增结束后 SQLite 恰有四条。卡片和详情状态一致。 |
| 五类筛选 | PASS | 全部 4 条。未游玩只有旧库作品，游玩中只有 Alpha 10，已通关只有 Alpha 2，收藏只有 Alpha 2 和同じ海。 |
| 搜索和两种排序 | PASS | 搜索小写 `alpha` 返回两部 Alpha 作品，名称排序时 Alpha 2 在 Alpha 10 前。清空搜索恢复四条。最近添加顺序为同じ海、Alpha 2、Alpha 10、旧库 潮鳴り。 |
| 更新简介和路径 | PASS | 从卡片编辑旧作品，详情显示「Windows QA 作品简介 日本語」及新路径 `C:\作品\潮鳴り\別の 起動.exe`。再次保存空路径后详情显示「未设置」，SQLite 查询确认路径为 `NULL`，ID 仍为 `1`。删除测试前重新关联合成源 EXE。 |
| Windows 原生选图成功 | PASS | 选「蓝色封面.png」后实际显示蓝色封面和「已保存封面。」。 |
| Windows 原生选图 Esc | PASS | 再次打开原生对话框后按 Esc，对话框关闭，蓝色封面保留，界面无业务错误。 |
| 选中后图片校验失败 | PASS | 原生对话框成功选中内容为纯文本的「无效.png」，随后应用显示「请选择有效的 JPEG、PNG 或 WebP 静态图片。」。蓝色受管副本仍在，哈希与源 PNG 一致。 |
| 原生对话框本身的非取消错误 | NOT TESTED | Windows 实机未自然触发对话框 API 故障。上述无效 PNG 是选中后应用校验。开发端注入测试不计入本表。 |
| 更换封面与重开回读 | PASS | 更换「橙色封面.jpg」后显示橙色，`covers` 中仅余一个 `.jpeg` 受管副本，哈希与源 JPG 一致。临时改名源 JPG 后重开，游戏库卡片及详情仍显示橙色。源 JPG 已恢复原名。 |
| 受管副本缺失与恢复 | PASS | 仅把受管副本移出隔离库，重启后卡片和详情均显示「无封面」。重新选择原始 JPG 后显示恢复，提示「已保存封面。」。 |
| 移除封面 | PASS | 执行「移除封面」后显示「已移除封面。」和「无封面」。作品 ID `1` 仍在，`covers` 文件数由 `1` 变为 `0`。 |
| 取消与确认删除 | PASS | 重新加蓝色封面并关联源 EXE 后，选「保留作品」确认 ID `1` 和一个受管封面仍在。再次确认删除，返回列表并提示「已删除作品档案。」。SQLite 剩余 ID `2`、`3`、`4`，旧作品启动配置和受管封面均已清理。 |
| 源游戏、图片和存档保护 | PASS | 删除前作品实际关联自建 `起動 ファイル.exe`。删除落盘后，对合成 EXE、存档、蓝色 PNG、橙色 JPG 和无效 PNG 逐一复算，五个 SHA-256 全部与测试前一致。 |
| 浅色与深色渲染 | PASS | 两种 Windows 模式均实际启动过，普通与最大化窗口的标题、表单、校验、四卡网格、详情、删除确认和键盘焦点可读。系统标题栏随主题变化，WebView 保持浅底深字。测试结束恢复 `Custom.theme`，应用和系统浅色模式值均为 `1`，与测试前一致。 |

### 数据及退出证据

迁移前后旧路径均为隔离目录下的 `originals\起動 ファイル.exe`。确认删除后 SQLite 仍为 v2，`launch_configs` 计数为 `0`，`covers` 内文件计数为 `0`。剩余作品的原始 ID 和状态如下：

| ID | 标题 | 游玩进度 | 收藏 |
| --- | --- | --- | --- |
| `2` | Alpha 10 | `playing` | `0` |
| `3` | Alpha 2 | `completed` | `1` |
| `4` | 同じ海 | `on_hold` | `1` |

Phase 1 建库进程退出码为 `0`。Phase 2 的迁移首轮、检索与封面轮、源图改名重开、深色缺失复验、最终删除轮共五个进程，退出码均为 `0`。各轮 stderr 只记录 `[WebView2] Environment created successfully`。本轮未观察到产品失败日志。主动取消无业务错误，无效图片的反馈与预期一致。

### Windows 原生截图

- 浅色系统下作品详情、已保存提示和橙色封面。 [作品详情原图](evidence/phase-2-windows/windows-light-detail.png)
- 深色系统下四部作品游戏库、收藏状态、橙色封面与键盘焦点。 [游戏库原图](evidence/phase-2-windows/windows-dark-library.png)

**本轮 Phase 2 Windows 验收结论为 PASS。** 原生对话框非取消故障未在实机触发。

## Phase 3 VNDB 元数据与游戏导入实机验收

验收日期为 2026-11-30（UTC+8）。Windows 11 家庭中文版 x64 25H2，Build 26200.9974，WebView2 Runtime 158.0.4370.45。所有验收进程使用普通用户令牌和桌面 Session 1。Phase 2 实际 EXE 在独立 `SHIONARI_DATA_DIR` 建库，Phase 3 迁移并沿用该目录。导入对象为合成 PE 副本和无效文件，两个导入用 PE 均未启动。下列结论来自 Windows 实际应用窗口、应用日志与 SQLite/文件只读检查。 [开发交接](development.md)

`phase-2-local-library` 指向 `04ea33bb56b9989e38b193c8170927dd2a057097`，`phase-3-vndb-import` 指向 `4e0455eace4ba7c4c5ce342536b949534468cd85`。两个预发布 ZIP 和解压后的两个 EXE 均校验通过。 [Phase 2 预发布](https://github.com/yumestk/shionari/releases/tag/phase-2-local-library) · [Phase 3 预发布](https://github.com/yumestk/shionari/releases/tag/phase-3-vndb-import)

| 产物 | 结果 | 实测 SHA-256 |
| --- | --- | --- |
| Phase 2 `shionari-phase2-windows-x64.zip` | PASS | `9d97cf631ef5fa010d7f7f9b697a45fc6600fb56bf7f3d0903336dea11054e56` |
| Phase 2 `shionari.exe` | PASS | `20721ceae7fc261c00c03ead54bf9a0f7937f26744cc16465fe78136b6aa207f` |
| Phase 3 `shionari-phase3-windows-x64.zip` | PASS | `fae7ccfb6f1db7ae4b6301b59417e95599aa05a65517afbfc6fbb6cb810c4428` |
| Phase 3 `shionari.exe` | PASS | `be5c5ccde8e2d14c3c6bd39e8f1ba8eb8c5ed06afc99df2801ffe0e2538edc8b` |

### 实机用例

| 用例 | 结果 | 实际证据 |
| --- | --- | --- |
| 旧库增量迁移及个人字段 | PASS | `PRAGMA user_version` 为 `2 → 3`。旧作品 ID `1`、创建时间 `1796007052478`、标题「旧档案」、简介「QA 自写简介 日本語」、`completed`、收藏 `1`、`别の 安装版\起動 ファイル.exe` 完整路径和受管封面引用逐项一致。迁移后初始 VNDB ID 为 `NULL`。 |
| 原生 EXE 选择与 Esc | PASS | 原生「选择游戏 EXE」按 Esc 后路径与搜索输入保持空白，无业务错误。选择合成 PE 成功并带入路径。选择文本内容的「无效.exe」时提示「所选文件不是可识别的 Windows EXE。」。 |
| 资源管理器拖放单 EXE、多个文件和 TXT | NOT TESTED | 已准备真实资源管理器窗口和导入投放区。自动化拖动在发生投放前被工具以目标坐标越出资源管理器窗口拒绝。未取得人工拖放的可核对结果。 |
| 通用文件名及真实标题搜索 | PASS | 选择 `CLANNAD\game.exe` 后搜索词为父目录 `CLANNAD`。实际应用联网返回五条候选，首项 CLANNAD / Key / 2004，候选未显示简介。 |
| 精确 ID 与确认边界 | PASS | `v4` 只返回一项，仍需点击「选择此作品」才进入确认页。确认页有 `VNDB · v4`、Key、`2004-04-28`。候选阶段和确认阶段各取消一次，SQLite 均仍为旧档案一条，唯一受管封面哈希不变。 |
| 联网保存、封面下载及重开 | PASS | 保存编辑后的「CLANNAD QA 潮鳴り」及「QA 联网导入简介 日本語」，ID 为 `2`。详情展示 `v4`、Key、`2004-04-28` 和下载的 JPEG。关窗并在深色模式重开后，详情与库卡继续显示相同资料及封面，文件哈希一致。 |
| 直接重复路径与已有作品入口 | PASS | 重选 `game.exe` 显示重复提示，打开已有作品进入 ID `2` 的详情。重选带 Unicode 和空格的第二个 EXE 显示旧档案入口，并打开 ID `1`。 |
| Windows 路径比较及显式独立记录 | PASS | 在确认页手输 `CLANNAD\.\GAME.EXE`，识别为已登记的 `CLANNAD\game.exe`。未勾选时提示需确认，数据库仍只有两条。勾选「仍然添加独立记录」后才生成 ID `3`。同一 `v4` 在独立 ID、另一启动路径和无启动路径的记录中均可存在。 |
| 最终提交拒绝不可用 EXE | PASS | 确认页提交不存在的文件显示「EXE 不存在或无法读取。请选择可访问的本地文件。」。改为无效 EXE 显示不可识别的 Windows EXE。两次未增加作品。后来以空路径完成另一条 `v4` 导入。 |
| 旧档案关联与选择性替换 | PASS | 默认关联只增加来源元数据，原 ID、标题、简介、进度、收藏、创建时间、完整启动路径、封面引用与哈希不变。再次仅勾选「替换标题」，标题变为 CLANNAD，其他个人字段和启动配置逐项一致。 |
| 单进程不可达代理下手动添加 | PASS | 以 `HTTPS_PROXY=http://127.0.0.1:1`、空 `NO_PROXY` 启动单独进程。搜索提示「无法连接 VNDB，可以继续手动添加。」。手动保存成功，SQLite 的 ID `5` 的 VNDB ID 和路径均为 `NULL`。 |
| 单进程封面 CDN 故障下部分成功 | PASS | 单独进程使用回环代理，真实 Kana TLS 请求可通，代理对 `t.vndb.org` 返回 502。真实 `v4` 候选和确认页仍可用。保持下载封面勾选并保存后，界面提示「作品资料已保存，VNDB 封面未更新。可稍后重试或选择本地封面。」。ID `4` 保留 `v4` 与日期，封面引用为 `NULL`、显示「无封面」，重开后仍在。 |
| 宿主机真实断网及在线确认后切断出站 | NOT TESTED | 未改变宿主机网络。代理模拟覆盖启动时不可达和仅 CDN 不可达，未覆盖系统断网或联网期间改变出站状态。 |
| 浅色与深色渲染 | PASS | 两种模式均实机启动。导入页、候选、确认表单、详情和错误反馈可读；深色系统标题栏变化后，WebView 仍为浅底深字。测试结束复核 `Custom.theme`、应用及系统模式 `1/1`，已恢复。 |
| 源文件保护 | PASS | 结束后复算 `game.exe`、`起動 ファイル.exe`、`无效.exe` 及合成旧档案源 PNG，四个 SHA-256 与测试前完全一致。 |

### 退出、持久化及错误证据

Phase 2 建库进程与 Phase 3 的初次联网、深色联网重开、封面代理故障、不可达代理四个进程均以 `0` 退出。各次成功创建 WebView2 环境。完成后的 SQLite 中有五条作品（ID `1–5`），ID `1–4` 为 `v4`，ID `5` 为手动档案。两个受管封面均留存，旧 PNG 和联网下载 JPEG 的 SHA-256 分别如下：

```text
f50dca48a6f2e38278168d287882af31b91a4e60c0e36296e2c297c9de5ecf32
63c3d779b6dece534242fa7cfa4724c91f3d2f1c63ecb91572ea21401daf3e2f
```

首条应用拒绝反馈为「所选文件不是可识别的 Windows EXE。」，由故意选择无效 EXE 触发。确认页长时间停留后的提交曾返回「待确认的 VNDB 资料已过期，请重新选择候选。」。返回匹配并重新选择后保存成功。封面故障轮的首条错误日志为受控注入所得：

```text
2026/11/30 14:54:52 save VNDB cover: Get "https://t.vndb.org/cv/95/75895.jpg": QA cover fault
```

此用例的回环代理仅供测试进程使用，测试后已停止监听。已执行的用例中未观察到产品 FAIL。

### Windows 原生截图

- 导入页与 EXE 投放区。 [导入页](evidence/phase-3-windows/windows-import.png)
- 精确 ID 的真实候选结果。 [候选列表](evidence/phase-3-windows/windows-candidates.png)
- 明确选择后的确认资料及合成简介。 [确认页](evidence/phase-3-windows/windows-confirmation.png)
- 完成联网导入后的游戏库。 [游戏库](evidence/phase-3-windows/windows-library.png)

**本轮结论为已执行用例 PASS，覆盖未齐。** 资源管理器跨窗口拖放和宿主机真实断网仍为 NOT TESTED，不计为通过。

## Phase 4A · Windows 本地启动与进程归属

2026-11-30，Windows 11 家庭中文版 x64 25H2（OS Build `26200.9974`），系统 WebView2 Runtime `158.0.4370.45`。在非管理员 PowerShell 和普通桌面会话（Session 1）中先执行随包原生测试，再运行预发布包的生产窗口。所有管理器使用同一独立临时 `SHIONARI_DATA_DIR`。迁移样本来自上轮 Phase 3 QA 数据库的副本，启动目标使用带 Unicode 和空格路径的合成 fixture。 [Phase 4A 交接](development.md#当前交接--phase-4a-本地启动与进程归属)

验收源码 `e75b881905be773188e86e570a3e4520e002a478`。`phase-4a-local-launch` 标签解析为该提交，验收开始时的 `main` 为 `a5027e4d9059221d21c7d4347aeeee8eb0104328`。下载后实算 ZIP 与四个 EXE 的 SHA-256，均与交接值及相应的随包清单条目一致，清单中的 README 也校验通过。 [GitHub 预发布包](https://github.com/yumestk/shionari/releases/tag/phase-4a-local-launch)

| 产物 | Windows 实算 SHA-256 |
| --- | --- |
| `shionari-phase4a-windows-x64.zip` | `b752d939654ab56981e4cede2651338bffd1c83933ccd6ce4991a802b59c5ee2` |
| `shionari.exe` | `5ee2908b4d69a0c8679e29e4cdba6eff7f53b4b398cbc47109332c2486448da1` |
| `launch-tests-x64.exe` | `21926ef49220078dea5896fa4d1cb60110a432c0d993ef873ad64e35ab7af76b` |
| `launch-fixture-x64.exe` | `f8e69b6a8608d76dd18076b76c855c65b0d96157018222fa2a80cb7c6ac2820e` |
| `launch-fixture-x86.exe` | `4e31ba723c06b3403b0dd4a335d2c82799f04039b4543da6fcadd09e0bc7ffd0` |

### Windows 随包原生测试

执行 `launch-tests-x64.exe -test.v -test.count=1 -test.timeout=3m`。整体输出 `PASS`、退出码 `0`。八项独立测试通过。顶层 `TestNativeManagerHelper` 是子进程入口，按测试程序预期跳过。 [原生测试完整输出](evidence/phase-4a-windows/native-tests.log)

| 原生用例 | 实际结果 |
| --- | --- |
| `TestNativeTreeAndIsolation` | PASS。Unicode／空格路径、默认工作目录、两级后代、独立 Job 及同名外部进程隔离。 |
| `TestNativeX86` | PASS。 |
| `TestNativeFailureAndCleanup` | PASS。`assignment` 与 `identity_commit` 两个补偿子项均通过。 |
| `TestNativePIDIdentity` | PASS。使用 Windows 进程句柄观测身份，PID 重用为测试模拟。 |
| `TestNativeManagerExit` | PASS。测试管理器正常退出与强制退出两项均通过。 |
| `TestNativeNamedReopen` | PASS。重新打开仍可观测的原命名 Job。 |
| `TestReservationAcrossInstancesAndMutations` | PASS。在 Windows 上执行 SQLite 服务测试，以模拟 Win32 启动阶段覆盖启动占位并发以及修改与删除保护。 |
| `TestRecoveryAndFailedLaunch` | PASS。 |

### 生产窗口实机结果

| 用例 | 结果 | 实际观测 |
| --- | --- | --- |
| SQLite v3 → v4 与旧档案 | PASS | 首开迁移前后均为 11 条，其中 5 条来自 Phase 3 QA，6 条为迁移前置入的 QA 作品。逐条对照 ID、标题、简介、进度、收藏、创建时间、启动路径、VNDB 字段与封面引用，值一致。两个封面文件可读并取到 SHA-256。迁移后的 `launches` 初始为零条。 |
| 无路径、失效路径与修复 | PASS | 无路径作品显示「未配置启动路径」，缺失 EXE 显示「启动路径失效」，两者均没有启动入口。用编辑页把缺失路径改为已核验的合成 EXE，保存成功并出现「启动游戏」。 |
| x64 Unicode 路径、默认工作目录与多级跟踪 | PASS | 从卡片启动 `深海 日本語\起動 ファイル.exe`。三条 marker 均为 `amd64`，工作目录均为 EXE 所在目录。根 PID `14576` 与中间 PID `18136` 已退出，末级 PID `12652` 仍在 Job，Job 计数为活动 1、累计 3。卡片和详情均显示「游戏运行中」。 |
| x86 Unicode 路径、默认工作目录 | PASS | 从详情启动 `x86 小小の作品\起動 ファイル.exe`，marker 为 `386` 且工作目录匹配。首轮 PID `36192` 属于作品 7 的 Job，活动 1、累计 1，详情显示「游戏运行中」。 |
| 重复点击与双实例状态 | PASS | 实例 PID `16532` 在卡片快速双击 A 后，SQLite 对作品 6 只出现一个占位，实际只出现一组归属 A 的进程。共享同一隔离库的第二个实例 PID `18992` 也显示「游戏运行中」，启动入口消失。原生并发测试另外覆盖同时争抢占位。 |
| 运行中禁止改启动路径或删除 | PASS | 从第二实例看，作品 6 的删除按钮禁用，启动路径只读。只改标题后保存成功，作品 ID、启动路径、游玩进度「游玩中」和收藏保持原值。 |
| 同一个 EXE、不同作品各自归属 | PASS | 手动添加 A2 时显式确认允许重复路径。A 和 A2 分属作品 6、12，分别从两个实例启动，根 PID 为 `14576`、`39580`。两组叶进程只属于各自 Job。仅释放 A 后，作品 6 占位清除，A2 叶 PID `40164` 继续运行。 |
| 不同 EXE 并行及独立释放 | PASS | A（x64）和 B（x86）同时运行，叶 PID `6108`、`15720` 只属于各自 Job。仅释放 A 后，A 的启动入口恢复，B 仍显示「游戏运行中」，SQLite 继续保留 B 的占位。 |
| 外部同名进程排除 | PASS | 单独从相同的合成 EXE 路径启动外部 Group `44908`。其叶 PID `27632` 与 A/A2 同时运行，Win32 `IsProcessInJob` 对作品 6、12 的 Job 均返回 false。 |
| 管理器正常关闭、原 Job 可观测时重开 | PASS | 只留一个生产管理器，启动作品 8 后关窗，退出码 `0`。根 PID `42504` 已退出，叶 PID `18328` 仍活着且创建时间不变。该轮专门由只读 QA 观察器跨关窗保留原 Job HANDLE。重开显示「游戏运行中」，关闭观察器 HANDLE 后仍可追踪原成员。释放合成叶后，占位清除，启动入口恢复。 |
| 正常关闭、无额外 Job 句柄时重开 | PASS | 在另一个隔离库副本中复测作品 8。管理器 PID `51124` 关窗退出码为 `0`。未跨关窗保留任何观察器 Job HANDLE，旧 Job 返回 Win32 `2`，叶 PID `20596` 仍存活，创建 FILETIME `134405171136370384` 不变。重开后显示「跟踪中断」。按 Group 精确释放该合成叶并确认退出。 |
| 强制退出、游戏存活及失联恢复 | PASS | 核对并强制退出本轮专用管理器 PID `35736`（创建 FILETIME `134405166734401109`、Session 1、已持有进程 HANDLE、镜像路径为已校验的测试包），记录退出码 `-1`。没有额外观察器持有该 Job。作品 9 的叶 PID `49036` 继续存活且创建 FILETIME 仍为 `134405166956993620`。重开时原 Job `OpenJobObjectW` 返回 Win32 `2`，界面显示「跟踪中断」，禁用重复启动、改路径及删除。 |
| 游戏自然退出后的恢复边界 | 已知设计限制，已实测 | 让作品 9 的叶进程按 fixture 配置约 45 秒自然退出，期间未写 Group 的 release 文件。确认叶 PID `49036` 已消失后再次关闭并重开管理器。原 Job 仍不可查询，作品 9 仍显示「跟踪中断」，没有启动入口，启动路径仍只读，删除仍禁用。SQLite 同一行的 token、`phase=running`、owner/root PID 和创建时间均未变。本轮保留原占位。 |
| 合成 EXE 完整性及进程清理 | PASS | 四份启动 fixture 前后哈希完全相同。八个隔离管理器均已退出，两轮最后一次观测均没有存活的本轮 fixture。主验收 SQLite 仅剩作品 9 的预期占位。 |

### 失败、设计限制及未验证项

已执行的验收场景无产品 **FAIL**。首条恢复分支错误出现在强制退出后，作品 9 的原 Job 查询返回 `OpenJobObjectW → Win32 2 (ERROR_FILE_NOT_FOUND)`，当时叶进程仍存活。重开的生产窗口显示「无法确认完整进程归属。为避免重复启动，已保留启动占位。」。叶进程随后退出，但原 Job 仍不可查询。持久化阶段仍为 `running`，界面按当前观测显示「跟踪中断」。只有对原 Job 的可靠零成员观测才可清除占位，因此这一状态可能持续占用该作品，连带阻止再次启动、改路径和删除。本轮未观测到该设计边界之外的异常。 [启动架构](application-architecture.md#phase-4a-本地启动与进程归属) · [启动占位数据模型](data-model.md#phase-4a-启动占位)

| 未验证项 | 结果 | 覆盖边界 |
| --- | --- | --- |
| 两个生产窗口在同一瞬间发起同一作品的启动请求 | NOT TESTED | 生产窗口实际覆盖快速双击及双实例共享状态与限制。同时争抢 SQLite 占位由 Windows 随包原生测试覆盖。 |
| 真实游戏、提权启动器及进程经外部代理启动 | NOT TESTED | 本轮启动目标全部为 QA 自建 fixture。 |

### 验收证据

- 原生测试输出和八次生产管理器的 PID、FILETIME、退出码与 WebView2 日志。 [原生测试](evidence/phase-4a-windows/native-tests.log) · [管理器日志](evidence/phase-4a-windows/manager-exits.log)
- SQLite 只读占位快照、fixture 的 PID／父 PID／架构／工作目录、Job 活动成员数及 Win32 成员检查。JSONL 中只保留 token 前缀和镜像路径匹配结果。历史 marker 的 PID 有时被另一进程重用，镜像不匹配的记录未作为 fixture 存活证据。 [Job 与进程观测](evidence/phase-4a-windows/job-and-process-observations.jsonl) · [迁移、最终 SQLite 状态及复核哈希](evidence/phase-4a-windows/sqlite-and-fixtures.json)
- Windows「截图工具」全屏原始 PNG。第一张显示 A、B 并行运行及 C 可启动。第二张在 D 的叶进程自然退出并再次重开后截取，仍显示「跟踪中断」。 [并行运行](evidence/phase-4a-windows/parallel-running.png) · [自然退出后的跟踪中断](evidence/phase-4a-windows/tracking-interrupted.png)

## Phase 4A.1 · Windows 启动占位恢复复验

2026-11-30 执行实机复验，2026-12-01 核对退出与收尾。Windows 11 家庭中文版 x64 25H2（OS Build `26200.9974`），系统 WebView2 Runtime `158.0.4370.45`。普通用户 PowerShell 和桌面会话（Session 1）。先跑随包 Windows 测试，再运行生产窗口。生产窗口使用独立临时 `SHIONARI_DATA_DIR`，由上一轮 Windows QA v4 库副本和本轮合成 fixture 构成。新增合成档案是在隔离副本中预置的，启动和恢复均在生产窗口执行。验收源码 `020b2d41be281a672dd21c4054bff24297a282d8`，标签 `phase-4a1-launch-recovery` 解析至该提交，交接 `main` 为 `6182245493d7bcafd6f11a9e96eeda1d4d8d57fe`。 [开发交接](development.md#当前交接--phase-4a1-启动占位恢复) · [GitHub 预发布](https://github.com/yumestk/shionari/releases/tag/phase-4a1-launch-recovery)

| 实际校验产物 | SHA-256 |
| --- | --- |
| `shionari-phase4a1-windows-x64.zip` | `5204c7345aa8ff8d635eedbe653adc3670ac51cff3acb2134e625337faf502a2` |
| `shionari.exe` | `51c6d8adc362db489f7c4afb65cd89a1d2c02d5e3456b182e33ebddbbb1c4e9e` |
| `launch-tests-x64.exe` | `2df7935531857d8bebed9ad822cee2d93fcbcc187e1262d33be458b0310cb72f` |
| `launch-fixture-x64.exe` | `f8e69b6a8608d76dd18076b76c855c65b0d96157018222fa2a80cb7c6ac2820e` |
| `launch-fixture-x86.exe` | `4e31ba723c06b3403b0dd4a335d2c82799f04039b4543da6fcadd09e0bc7ffd0` |
| `README.txt` | `19f09327844e5dd9b05a9fb718babe578b3195c2a865678721b5f4cb4877510c` |

ZIP 匹配 GitHub 发布摘要和交接值。包内四个 EXE 匹配交接值与随包清单，README 匹配清单。

### 随包 Windows 原生测试

两轮均执行 `launch-tests-x64.exe -test.v -test.count=1 -test.timeout=3m`，第二轮为测试进程指定独立 `TEMP` 和 `TMP`。两轮都是 **FAIL，退出码 1**。各有 11 项通过、1 项失败、1 项预期跳过。 [首轮完整输出](evidence/phase-4a1-windows/native-first.log) · [复跑完整输出](evidence/phase-4a1-windows/native-retry.log)

| 用例 | 实际结果 |
| --- | --- |
| `TestNativeTreeAndIsolation`、`TestNativeX86`、`TestNativeFailureAndCleanup`、`TestNativePIDIdentity`、`TestNativeManagerExit`、`TestNativeNamedReopen` | PASS。Windows 原生进程、Job、正常／强制退出及启动补偿回归。 |
| `TestRecoveryBlockedByCurrentEvidence`、`TestRecoveryFreshEvidenceAndReasons`、`TestRecoverySerializesTwoInstancesAndRejectsLateCallbacks`、`TestReservationAcrossInstancesAndMutations`、`TestRecoveryAndFailedLaunch` | PASS。在 Windows 运行的服务测试使用模拟平台覆盖阻断条件、`job_empty` 与 `user_confirmed` 返回值、两实例并发请求和过期回调。 |
| `TestNativeLostJobRecovery` | FAIL。两轮首条失败均发生在 Go `TempDir RemoveAll` 删除合成 EXE 时，Windows 返回 `Access is denied`。日志没有业务断言失败，仍按该测试的最终退出状态记 FAIL。文件当时不可删除的原因未确认。 |
| `TestNativeManagerHelper` | 预期跳过。仅用作子进程入口。 |

首条原生失败日志（仅遮盖本机临时目录路径）如下。

```text
testing.go:1617: TempDir RemoveAll cleanup: unlinkat <TEST_TMP>\TestNativeLostJobRecovery2839584493\001\作品 日本語\起動 ファイル.exe: Access is denied.
--- FAIL: TestNativeLostJobRecovery (2.70s)
FAIL
LASTEXITCODE=1
```

### 生产窗口实机复验

首次启动 B 未留下 marker，QA 复核发现合成配置的 600 秒超出随包 fixture 上限。将本轮临时配置改为 300 秒后复验，随后 B 正常启动。产物在本轮均以交付版本运行。
| 用例 | 结果 | 实际观测 |
| --- | --- | --- |
| Phase 4A 启动及 Job 隔离回归 | PASS | D（ID 16）快速双击只产生一个占位和一个 Group。Unicode 及空格路径的 x64 D、同一 EXE 的独立作品 F（ID 18）、x86 E（ID 17，marker 为 `386`）同时运行。工作目录均匹配 EXE 所在目录。D／F 的 launcher 和中间进程退出后，叶仍各自属于原 Job，计数均为活动 1、累计 3。三个叶的成员检查只对各自 Job 为 true。释放 F、E 不影响 D。 |
| 正常关窗、叶存活、失联重新检查 | PASS | A（ID 13）原管理器 PID `46120` 以 `0` 退出。只保留叶进程的查询／等待 HANDLE，关窗期间没有外部 Job HANDLE。原 Job 返回 Win32 `2`，叶 PID `27828`、FILETIME `134405197198016521` 不变。重开显示「跟踪中断」；「重新检查」后可进入人工解除，启动入口缺失，删除禁用且启动路径只读。 |
| 点击取消与 Escape | PASS | 在 A 的同一失联记录上先点「保留占位」，再打开并按 Escape。两次都关闭对话框并保留同一 token `bdd93a530d6c`（前缀），叶 PID／FILETIME 不变，SQLite 仍锁住作品。 |
| 游戏自然退出后的 `user_confirmed` | PASS | A 的叶按 fixture 的 140 秒配置自然退出，原 HANDLE 等待返回 `WAIT_OBJECT_0`，磁盘未出现原 Group 的 release 文件。「重新检查」后启动占位仍在。确认退出并提交后，界面显示「已按你的确认解除占位」，SQLite 删除 A 的旧行，之间没有新增进程 marker。 |
| 恢复手动启动和路径修改 | PASS | 人工解除后手动启动 A 才生成新 Group `29072`、新 token `61f772261e06`，原 Group 为 `49972`。按新 Group 释放、清空启动路径并保存，界面显示「未配置启动路径」，只读查询确认已存储。 |
| 恢复删除入口 | PASS | 人工解除及新运行结束后，删除按钮已启用，生产窗口可打开「删除作品档案」最终确认，目标为本轮合成档案 A，确认删除按钮可用。 |
| 强制退出、失联和人工解除 | PASS | 精确强制退出本轮独占管理器 PID `34584`，进程镜像、Session、创建时间和原 HANDLE 已核对，退出码 `-1`。B（ID 14）的末级 PID `25076` 和 C（ID 15）的初始 PID `31384` 均持续运行；两个原 Job 均返回 Win32 `2`。放行 B 的原 Group 并等到退出后，人工解除返回 `user_confirmed` 对应的成功文案。 |
| 已知初始进程仍在时拒绝人工解除 | PASS | C 为 Depth 0，PID 与 FILETIME 均匹配数据库已知根。重开和主动重新检查均提示「已知初始进程仍存活，暂时不能解除占位」，未提供解除入口且保留 SQLite 原行。按该 Group 释放、核对句柄退出，再检查后才出现解除入口，人工解除成功。 |
| 人工解除没有启动或终止进程 | PASS | B 原 Group 已退出时，从同一 EXE 单独启动的外部 Group `4368` 仍在。提交解除前后外部叶 PID `25012`、FILETIME `134405200879464394` 均一致，且没有新增 Group。手动再次启动后，外部叶对 B 新 Job 的 `IsProcessInJob` 为 false。 |
| 双实例旧 token 及过期确认 | PASS | 两个生产窗口都打开 B 旧占位 `9e33ffcf8cab` 的确认框。第一窗口解除并手动重启，产生 token `a35203dc7436`、Group `30640`。第二窗口提交此前已打开的旧确认，实际提示「启动占位已经变化。请重新检查后再操作。」。拒绝前后，新 SQLite 行、原 Job 活动成员数及叶 PID／FILETIME 一致。 |
| 原 Job 可观测及 `job_empty` 自动解除 | PASS | 第二实例和只读 QA 观察器跨第一实例关窗持有原 Job。第三实例重开后仍显示 D 为运行中，原 token `69a53aee2bc6`、Group `1772`、叶 PID `39624` 与身份不变。精确放行该 Group 后，原 Job 的 `ActiveProcesses` 实测由 1 降为 0，累计仍为 3。两窗口无需人工确认即恢复启动入口，SQLite 移除占位。 |
| v4 数据库兼容性 | PASS | 打开 Phase 4A 的 v4 库副本，`user_version` 仍是 4。12 条已有档案的全部作品字段、启动路径、封面引用和文件哈希与源库一致。原已失联占位 ID 9 在复制库中仍可识别且显示新恢复入口，保留原行。作为复制源的上轮 QA SQLite 哈希一致。 |
| 初始进程身份缺失的恢复门槛 | PASS（部分覆盖） | 在打开应用前，仅在隔离库写入 ID 19 的 `starting` 样本，根 PID／FILETIME 均为 0，owner 取自已退出的上一轮 QA 管理器。生产窗口显示「我已重启 Windows」与退出确认两项。只勾选后者时提交仍禁用，Escape 后占位仍在。 |
| 合成 EXE 与清理 | PASS | 测试结束复算五份合成启动 EXE 哈希一致。九个 Group 的实际状态见观测日志。所有本轮生产管理器和已启动合成进程均已确认退出，最终仍保留上轮兼容性占位 ID 9 和本轮故障样本 ID 19。 |

### 结果语义与覆盖边界

- **`job_empty`** 在生产窗口以原 Job 的 Windows 零成员证据、自动移除 SQLite 占位以及两窗口恢复入口交叉确认。自动刷新不显示人工解除文案。随包 `TestRecoveryFreshEvidenceAndReasons` 另外验证了提交时重新获得零成员证据的 `job_empty` 返回值，该返回值用例使用模拟 Job。
- **`user_confirmed`** 失联时仍无法打开原 Job。A、B、C 的人工解除仅表示按操作者确认释放占位。QA 对指定合成进程的独立句柄观测记录在证据中。该文案和结果本身不代表 Windows 已确认原作业的全部进程退出。

| 未验证项 | 结果 | 实际边界 |
| --- | --- | --- |
| 初始身份未写入的真实崩溃时窗及宿主 Windows 重启后的最终解除 | NOT TESTED | 本轮用隔离库故障样本覆盖重启确认门槛。没有人为制造 Job 外的挂起进程，没有重启宿主机，也没有勾选「我已重启 Windows」。 |
| 两生产窗口同时提交恢复与启动请求 | NOT TESTED | 生产窗口覆盖两端持有同一确认及过期提交。真正交错的并发事务由随包服务测试覆盖。 |
| 生产窗口最终提交删除及数据库回读 | NOT TESTED | Computer Use 技能要求应用内删除前当场确认，未收到针对该合成档案的明确同意，本轮保留作品 13。删除入口及确认已实测。 |

### 实机证据

- 原生测试退出输出、普通桌面会话的管理器身份与退出日志。 [首轮](evidence/phase-4a1-windows/native-first.log) · [复跑](evidence/phase-4a1-windows/native-retry.log) · [管理器日志](evidence/phase-4a1-windows/manager-exits.log)
- Windows 原命名 Job 计数、进程归属和身份、每阶段 SQLite 占位快照，以及 v4 兼容性和 fixture 哈希。 [Job／进程／SQLite 观测](evidence/phase-4a1-windows/job-process-sqlite-observations.jsonl) · [数据库与文件核验](evidence/phase-4a1-windows/v4-and-fixture-integrity.json)
- Windows 截图工具的原始 PNG。 [人工解除成功](evidence/phase-4a1-windows/user-confirmed.png) · [过期确认被拒](evidence/phase-4a1-windows/stale-confirmation.png) · [缺失身份的重启门槛](evidence/phase-4a1-windows/missing-root-restart-gate.png) · [删除确认入口恢复](evidence/phase-4a1-windows/delete-entry-restored.png)

**结论。** 生产窗口已执行的恢复和回归场景符合交接预期。Windows 随包套件的临时 EXE 清理失败可复现，整轮验收保留该 FAIL。

## Phase 4A.1 · Windows 原生测试清理复验

2026-12-01，Windows 11 家庭中文版 x64 25H2（OS Build `26200.9974`），PowerShell `7.6.9`，普通用户桌面会话 Session 1（`Elevated=False`）。修复源码 `1e3211e6ae052f445b1dd9d9dd98d2a9db5e74ac`，标签 `phase-4a1-native-cleanup-retest` 解析至该提交，复验前同步至 `main` 的 `8a2b034738501742db7e843a5cf339a7895ff43e`。 [开发交接](development.md#phase-4a1-windows-原生测试清理复验) · [独立复验包](https://github.com/yumestk/shionari/releases/tag/phase-4a1-native-cleanup-retest)

| 产物 | Windows 实算 SHA-256 |
| --- | --- |
| `shionari-phase4a1-native-retest-windows-x64.zip` | `7bddb2cd1d3c464e24f0a993cce098adb3acc1a83c45942c1a11f2fbe889d941` |
| `launch-tests-x64.exe` | `1916932a0a6a4b1adec1851da5c89bf79d24e1adbbe4f50a7f2b74ca81d1018b` |
| `launch-fixture-x64.exe` | `f8e69b6a8608d76dd18076b76c855c65b0d96157018222fa2a80cb7c6ac2820e` |
| `launch-fixture-x86.exe` | `4e31ba723c06b3403b0dd4a335d2c82799f04039b4543da6fcadd09e0bc7ffd0` |
| `README.txt` | `f37258ac73c155234e0a8b8a1861755a71b33063523673a3d0406b37c915ed45` |

ZIP 匹配发布摘要和交接值，三个 EXE 同时匹配交接值和随包清单，README 匹配随包清单。两轮分别使用独立 `TEMP` 和 `TMP`，由 `SHIONARI_FIXTURES` 指定同一已校验的包目录。

| 复验 | 结果 | 实际失联恢复次数 | 原 Job 仍可观测次数 | 退出码 | 残留合成进程 | 残留临时文件或子目录 |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| `-test.run=^TestNativeLostJobRecovery$ -test.v -test.count=20 -test.timeout=5m` | PASS，20/20 | 20 | 0 | 0 | 0 | 0 |
| `-test.v -test.count=1 -test.timeout=3m` | PASS，12 项顶层测试通过，仅顶层 `TestNativeManagerHelper` 按预期跳过 | 1 | 0 | 0 | 0 | 0 |

分支计数只统计 `TestNativeLostJobRecovery`。该用例若重新打开原 Job，会输出 `original Job remained observable` 并提前返回。两轮共 21 次通过，均无此输出，因此记为失联恢复 21 次、原 Job 仍可观测 0 次。完整套件中的独立 `TestNativeNamedReopen` 通过。

每轮运行后按对应测试临时目录的可执行文件路径前缀查询 Win32 进程，并递归枚举目录内的文件和子目录。两轮结果均为零，最终复核亦为零。两份日志均无 `Access is denied`、`TempDir RemoveAll` 或新增测试失败。

**结论为 PASS。** 上一轮两次原生清理 FAIL 保留。此次仅复验原生测试 runner，沿用上一轮生产窗口结果。 [历史 Windows 验收及失败日志](#phase-4a1--windows-启动占位恢复复验)

<details>
<summary>single-20.log 完整输出</summary>

```text
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.09s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.11s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.09s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.13s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.07s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.08s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.08s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.05s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.09s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.10s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.11s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.09s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.08s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.14s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.06s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.05s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.12s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.08s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.03s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.09s)
PASS
LASTEXITCODE=0; REMAINING_PROCESSES=0; REMAINING_FILES=0
```

</details>

<details>
<summary>full-suite.log 完整输出</summary>

```text
=== RUN   TestNativeTreeAndIsolation
--- PASS: TestNativeTreeAndIsolation (1.00s)
=== RUN   TestNativeX86
--- PASS: TestNativeX86 (0.77s)
=== RUN   TestNativeFailureAndCleanup
=== RUN   TestNativeFailureAndCleanup/assignment
=== RUN   TestNativeFailureAndCleanup/identity_commit
--- PASS: TestNativeFailureAndCleanup (0.81s)
    --- PASS: TestNativeFailureAndCleanup/assignment (0.80s)
    --- PASS: TestNativeFailureAndCleanup/identity_commit (0.00s)
=== RUN   TestNativePIDIdentity
--- PASS: TestNativePIDIdentity (0.00s)
=== RUN   TestNativeManagerHelper
    platform_windows_test.go:243: helper process only
--- SKIP: TestNativeManagerHelper (0.00s)
=== RUN   TestNativeManagerExit
=== RUN   TestNativeManagerExit/normal
=== RUN   TestNativeManagerExit/crash
--- PASS: TestNativeManagerExit (1.79s)
    --- PASS: TestNativeManagerExit/normal (0.92s)
    --- PASS: TestNativeManagerExit/crash (0.87s)
=== RUN   TestNativeNamedReopen
--- PASS: TestNativeNamedReopen (0.87s)
=== RUN   TestRecoveryBlockedByCurrentEvidence
=== RUN   TestRecoveryBlockedByCurrentEvidence/owner_running
=== RUN   TestRecoveryBlockedByCurrentEvidence/owner_unknown
=== RUN   TestRecoveryBlockedByCurrentEvidence/known_root_live
=== RUN   TestRecoveryBlockedByCurrentEvidence/known_root_unknown
=== RUN   TestRecoveryBlockedByCurrentEvidence/recoverable_live_Job
=== RUN   TestRecoveryBlockedByCurrentEvidence/assigned_suspended_member
=== RUN   TestRecoveryBlockedByCurrentEvidence/unknown_root_but_Job_live
=== RUN   TestRecoveryBlockedByCurrentEvidence/access_denied
=== RUN   TestRecoveryBlockedByCurrentEvidence/query_failure
=== RUN   TestRecoveryBlockedByCurrentEvidence/zero_Job_known_root_live
--- PASS: TestRecoveryBlockedByCurrentEvidence (0.13s)
    --- PASS: TestRecoveryBlockedByCurrentEvidence/owner_running (0.01s)
    --- PASS: TestRecoveryBlockedByCurrentEvidence/owner_unknown (0.01s)
    --- PASS: TestRecoveryBlockedByCurrentEvidence/known_root_live (0.01s)
    --- PASS: TestRecoveryBlockedByCurrentEvidence/known_root_unknown (0.01s)
    --- PASS: TestRecoveryBlockedByCurrentEvidence/recoverable_live_Job (0.01s)
    --- PASS: TestRecoveryBlockedByCurrentEvidence/assigned_suspended_member (0.01s)
    --- PASS: TestRecoveryBlockedByCurrentEvidence/unknown_root_but_Job_live (0.02s)
    --- PASS: TestRecoveryBlockedByCurrentEvidence/access_denied (0.01s)
    --- PASS: TestRecoveryBlockedByCurrentEvidence/query_failure (0.01s)
    --- PASS: TestRecoveryBlockedByCurrentEvidence/zero_Job_known_root_live (0.01s)
=== RUN   TestRecoveryFreshEvidenceAndReasons
--- PASS: TestRecoveryFreshEvidenceAndReasons (0.03s)
=== RUN   TestRecoverySerializesTwoInstancesAndRejectsLateCallbacks
--- PASS: TestRecoverySerializesTwoInstancesAndRejectsLateCallbacks (0.02s)
=== RUN   TestNativeLostJobRecovery
--- PASS: TestNativeLostJobRecovery (1.14s)
=== RUN   TestReservationAcrossInstancesAndMutations
--- PASS: TestReservationAcrossInstancesAndMutations (0.02s)
=== RUN   TestRecoveryAndFailedLaunch
--- PASS: TestRecoveryAndFailedLaunch (0.02s)
PASS
LASTEXITCODE=0; REMAINING_PROCESSES=0; REMAINING_FILES=0
```

</details>

## Phase 4B · Windows 游玩会话与可靠计时验收

2026-12-01，Windows 11 家庭中文版 x64 25H2（OS Build `26200.9974`），系统 WebView2 Runtime `158.0.4370.45`，PowerShell `7.6.9`，普通用户桌面 Session 1。验收源码 `4d0cd32c6ee12f639be5890f24bf7b281ce695a3`，标签 `phase-4b-play-sessions` 解析到该提交，验收前同步的 `main` 为 `9331b50e64a487a64a48d3f6b5ce25d900031c68`。先跑完整原生套件，再用原包生产窗口在独立临时库复验。主库从上一轮关闭后的 v4 QA 库复制，额外预置三条指向已校验合成 EXE 的测试档案。历史读取和中断结算使用另一份显式预置数据的隔离副本。 [开发交接](development.md) · [预发布包](https://github.com/yumestk/shionari/releases/tag/phase-4b-play-sessions)

| 产物 | Windows 实算 SHA-256 |
| --- | --- |
| `shionari-phase4b-windows-x64.zip` | `d624bd4b906dd5156ee4b6a7230bdd87115ea5f361ffc1b19518a40cff400829` |
| `shionari.exe` | `86b13b31c393871b562d2de21f490a3c8589b3f88319346d15def469a710315f` |
| `launch-tests-x64.exe` | `1a0717c1c39b0314db4d5669ccde4948784e3b80e045a775e9c89f9b32f6ca7c` |
| `launch-fixture-x64.exe` | `f8e69b6a8608d76dd18076b76c855c65b0d96157018222fa2a80cb7c6ac2820e` |
| `launch-fixture-x86.exe` | `4e31ba723c06b3403b0dd4a335d2c82799f04039b4543da6fcadd09e0bc7ffd0` |
| `README.txt` | `c24b3892918a9420237ada3094e051483097dbb68eb685d5a1a4fa9d78a5633f` |

ZIP 匹配发布摘要及交接值。四个 EXE 匹配交接及随包清单，README 匹配随包清单。

### 原生套件与首条失败

执行 `launch-tests-x64.exe -test.v -test.count=1 -test.timeout=3m`，整体 **FAIL**，退出码 `1`。顶层 18 项通过、1 项失败、1 项预期跳过（`TestNativeManagerHelper`）。临时目录递归枚举为 0，按专用目录的镜像路径前缀查询残留进程为 0。`TestNativeLostJobRecovery` 通过，此次命中原 Job 失联分支。首条测试失败如下。 [完整原生输出](evidence/phase-4b-windows/native.log)

```text
=== RUN   TestNativePlayCheckpoint
    recovery_windows_test.go:231: Windows interrupt clocks unavailable
--- FAIL: TestNativePlayCheckpoint (0.00s)
```

生产源码从 `kernel32.dll` 读取 `QueryInterruptTimePrecise` 与 `QueryUnbiasedInterruptTimePrecise`。同一 Windows x64 会话中，独立 `GetProcAddress` 只读探测查询这两个名字均返回 `127`（`ERROR_PROC_NOT_FOUND`）。对 `kernelbase.dll` 的同名导出查询均成功。本轮使用原预发布二进制，探针只记录导出是否存在。 [系统 API 探针](evidence/phase-4b-windows/clock-probe.log)

### 主隔离库与实际进程

| 用例 | 结果 | 实际观测 |
| --- | --- | --- |
| SQLite v4 → v5 | PASS | 首次打开前后 `user_version` 为 4 → 5，19 条旧作品的全部字段、启动路径、封面引用及文件内容保持一致。既有占位 ID 9、19 的完整行不变。含 3 条本轮合成档案共 22 条。首次打开后会话与段均为零，外键检查无异常。原 v4 QA 库 SHA-256 一致。 |
| 单实例启动及子进程跟踪 | PASS | A（ID 20）的 Group `26892` 中根 PID `26892` 和中间 PID `45540` 已退出，叶 PID `37964`（FILETIME `134405881592684270`）仍属原 Job，活动成员 1、累计 3。观察期间至少一次将窗口切至后台。叶退出后占位消失。 |
| 单实例时长、检查点与正常结算 | **FAIL** | 固定叶句柄后开始 Stopwatch，较进程创建晚 `73 ms`。约 0、6、12、18 秒四次采样均确认同一叶仍活跃。发出退出信号时为 `21,004 ms`，等待该 HANDLE 确认退出时为 `21,045 ms`，叶退出码 `0`。SQLite 运行中和退出后均无 `play_sessions` 或 `play_spans`，累计已确认 `0 ms`，实测区间相差 `21,045 ms`，超出交接的 `2,000 ms` 容差。未产生 `job_empty` 会话记录。 |
| 多作品及双实例进程归属 | PASS | A、B 同时运行，独立 Group `13492`、`42280`，各叶对另一个 Job 的成员检查为 false。第二窗口也显示两者运行。正常关闭发起窗口 PID `37808`（退出码 0）后，两个 Job 和原叶仍活跃。放行 A 后其占位清除，B 继续运行。 |
| 多作品计时与双实例唯一写入所有者 | **FAIL** | 两个真实 Job 同时活动、两窗口共享库，但两部作品始终无开放会话、计时写入者或检查点。零条重复开放会话是空集结果，无法验证有效时段不重叠或只累计一份。 |
| 强制退出、原 Job 丢失与解除占位 | PASS | 只强制退出已固定 HANDLE 且已核验路径、身份的本轮隔离管理器 PID `23292`，退出码 `-1`。C（ID 22）原 Job 返回 Win32 `2`，叶 PID `39904`、FILETIME `134405883403030879` 在重开时不变。按 Group `46632` 放行并等待叶退出，重新检查仍为「跟踪中断」。用生产窗口人工解除后只移除占位，期间未创建会话或新合成进程。 |
| 运行中删除保护 | PASS | 在第二窗口打开正在运行的 A，可见「删除作品」禁用。未发生删除。 |
| 原生计时所有者切换、结算原因与崩溃持久化 | NOT TESTED | 交付版本在本机没有认领任何原生计时所有者，阻断旧所有者的 `manager_closed`、有效的新会话交接、两检查点之后异常退出及仅保留已提交量、实际记录 `interrupted` 等端到端场景。进程生存和失联已单独实测。 |

主库实际数据使用 Python SQLite `mode=ro` 查询。单实例、并行、正常关闭、强制退出、重开及人工解除的读回均无时长记录。重复开放会话查询和外键检查为空，无法据主库的空集判断有效时段、owner 切换及累计算法通过。 [主库 SQLite 与 Job 观测](evidence/phase-4b-windows/observations.jsonl) · [Stopwatch 与只读核对](evidence/phase-4b-windows/verification.json) · [迁移核对](evidence/phase-4b-windows/migration.json)

### 独立预置副本

此副本仅用于验证生产窗口的历史查询及已存在检查点的恢复语义。库内预置记录与其时长均来自 QA 构造。

| 用例 | 结果 | 实际观测 |
| --- | --- | --- |
| 已有检查点的中断结算 | PASS（预置） | 副本给已失联且原所有者死亡的 ID 9 预置一个开放会话和 `6,500 ms` 的已持久化段。重开后会话以 `interrupted` 关闭，`closed_at_utc_ms = last_confirmed_at_utc_ms = 1796114658622`，已确认时长仍为 `6,500 ms`，原占位仍在。 |
| 人工解除保留 `interrupted` | PASS（预置） | 在同一副本，从生产窗口人工解除 ID 9，SQLite 证实占位消失，会话的结束原因、时间、版本、时长和有效段保持一致。界面确认表示占位解除，无操作系统正常退出结算。 |
| 历史合计、最近游玩及重开回读 | PASS（预置） | A 的 `manager_closed` 11 秒和 `interrupted` 5 秒共 `16,000 ms`，重开仍显示 16 秒及两条不同原因。B 的 `job_empty` 段为 `9,000 ms` 且结算更晚，C 无历史。「最近添加」顺序 C、B、A，切换「最近游玩」后为 B、A、C。只读段求和与 A 的显示一致，跨会话重叠查询为空。 |
| 结算后的删除语义 | PASS（提示）／ NOT TESTED（实际级联） | 已结算的预置档案可打开删除确认，明确提示游玩历史和累计时长会删除、游戏本体与存档保留。应用内最终删除需要当场确认，未取得针对该合成档案的同意，未提交。 |

[预置副本快照](evidence/phase-4b-windows/history-observations.jsonl) · [Windows 原生截图：人工解除](evidence/phase-4b-windows/manual-release.png) · [Windows 原生截图：最近游玩排序](evidence/phase-4b-windows/seeded-recent-sort.png)

### 覆盖边界与交接结论

- **NOT TESTED**　宿主机真实休眠及恢复。本轮未改变电源状态，也没有可用的原生计时检查点供休眠前后对比。实机运行的确定性 `TestPlayClockAndJobLifetime` 通过，模拟了休眠、UTC 正反跳变及超过观测阈值的间隔。所有者与检查点失败的确定性测试也通过。以上均不代替生产真实 Windows 时钟验收。
- **FAIL**　原生测试和生产窗口在当前 Windows 环境均无法进行计时。本次 Windows 计时验收未通过。独立样本的进程、SQLite 迁移和已持久化历史验证结果如上。合成 EXE 前后哈希一致，清理后没有本轮生产管理器或合成进程残留。 [管理器身份与退出日志](evidence/phase-4b-windows/manager-exits.log)

## Phase 4B · Windows 原生时钟兼容性复验

2026-12-01，在 Windows 11 家庭中文版 x64 25H2（OS Build `26200.9974`）、WebView2 Runtime `158.0.4370.45`、PowerShell `7.6.9` 的非管理员桌面会话（Session 1）执行。验收源码 `0770d8680e2a46a70516192221ad17ee213d88b4`，标签 `phase-4b-windows-clock-fix` 解析至该提交，开始时 `main` 为 `040d37186e6cc5d8d065538cfe395821a74df21c`。生产窗口使用上轮主 QA v5 库的独立副本，初始无会话及有效时段，只将 A、B、C 的启动路径指向本轮合成 EXE。全部历史和时长均由本轮真实运行生成。迁移、进程跟踪和既有恢复门槛沿用历史证据。 [开发交接](development.md) · [预发布包](https://github.com/yumestk/shionari/releases/tag/phase-4b-windows-clock-fix) · [上轮 FAIL 与证据](#phase-4b--windows-游玩会话与可靠计时验收)

| 产物 | Windows 实算 SHA-256 |
| --- | --- |
| `shionari-phase4b-clock-fix-windows-x64.zip` | `22b770b92315a80f5512a61c488248524430c4fc90273739262ba6592bd797e0` |
| `shionari.exe` | `fef0a46898d96950f150771191515ff2180af2527d159d3d0053fe4f58a60a6f` |
| `launch-tests-x64.exe` | `5a1de9f6f623b4766d4d94c9f946346bff03bbd6eb9a45384e3e673a393637fe` |
| `launch-fixture-x64.exe` | `f8e69b6a8608d76dd18076b76c855c65b0d96157018222fa2a80cb7c6ac2820e` |
| `launch-fixture-x86.exe` | `4e31ba723c06b3403b0dd4a335d2c82799f04039b4543da6fcadd09e0bc7ffd0` |
| `README.txt` | `5b5f9600206d517191cf6fe8748d2d450295011770ffc1a92ea2d80b058fd2c4` |

ZIP 与发布摘要及交接值一致，四个 EXE 和 README 与交接及随包清单一致。

### 原生时钟与测试套件

| 顺序与用例 | 结果 | 退出码 | 残留进程 | 残留临时文件或子目录 |
| --- | --- | ---: | ---: | ---: |
| `TestNativePlayClockSmoke` | PASS，API Set 解析成功并选中 | 0 | 0 | 0 |
| `TestNativePlayCheckpoint` | PASS，运行 6.60 秒，原检查点与 `job_empty` 时长断言通过 | 0 | 0 | 0 |
| 完整原生套件 | PASS，22 项顶层通过，仅 `TestNativeManagerHelper` 按预期跳过，含 `TestNativeLostJobRecovery` 和完整套件内的计时检查点 | 0 | 0 | 0 |

Smoke 的进程日志选中 `api-ms-win-core-realtime-l1-1-1.dll`。独立地址归属探针确认两项函数都解析到 `KERNELBASE.dll`。以下读数为单独 Smoke 的实际输出，原始单位为 100 ns。完整套件的第二组读数保留在日志内。五个生产窗口的独立标准错误日志均记录选用同一个 API Set，未记录时钟不可用。 [Smoke](evidence/phase-4b-clock-fix-windows/clock-smoke.log) · [检查点](evidence/phase-4b-clock-fix-windows/checkpoint.log) · [完整套件](evidence/phase-4b-clock-fix-windows/native-full.log) · [宿主 DLL 探针](evidence/phase-4b-clock-fix-windows/clock-host.log) · [应用时钟与进程退出](evidence/phase-4b-clock-fix-windows/manager-clock-and-exits.log)

| 时钟 | 第一次原始值 | 第二次原始值 | 原始增量 | 换算增量 |
| --- | ---: | ---: | ---: | ---: |
| uptime | 16048779055859 | 16048780061651 | 1005792 | 100.5792 ms |
| awake | 12833784744472 | 12833785750273 | 1005801 | 100.5801 ms |

Smoke 的参考间隔为 `100.6738 ms`。三个原生阶段结束后均按隔离目录镜像路径前缀查询进程，并递归枚举测试临时目录。

### 生产窗口计时与恢复

持有本轮合成叶进程的原 HANDLE，从 marker 识别后开始 Stopwatch，直到该 HANDLE 确认退出。两次观察均比叶创建晚 `100 ms`，分别给出直接差与补入该偏移后的差。SQLite 使用只读模式读取 `play_sessions` 与 `play_spans`。 [Stopwatch、累计与重叠核对](evidence/phase-4b-clock-fix-windows/verification.json) · [SQLite、Job 与进程身份快照](evidence/phase-4b-clock-fix-windows/observations.jsonl)

| 实测样本 | Group／叶 PID | Stopwatch 至确认退出 | SQLite 结算 | 直接差 | 补入 100 ms 偏移后 | 结果 |
| --- | --- | ---: | ---: | ---: | ---: | --- |
| A 单实例 | 36612／20612 | 21,081 ms | 20,843 ms | 238 ms | 338 ms | PASS，低于 2,000 ms |
| B 双实例观测 | 44828／16012 | 28,066 ms | 25,938 ms | 2,128 ms | 2,228 ms | PASS，低于 8,000 ms |

B 结算时两个实例均在，应用没有记录实际执行 `job_empty` 提交的进程，误差按双实例场景标准评估。

| 用例 | 结果 | 实际观测 |
| --- | --- | --- |
| 首次检查点提示、周期性写入、`job_empty` | PASS | 实际详情先显示「等待首次检查点」，SQLite 同期版本 0、有效时长 0。A 后续三次采样录得 `5,243 → 10,443 → 15,643 ms`，版本 `1 → 2 → 3`。运行中详情显示当前已确认 10 秒、累计已结算 0 秒。根退出后叶持续属于原 Job，叶退出时计至 `20,843 ms`，原因 `job_empty`，占位随结算清除。 |
| 多作品并行和双实例唯一计时 | PASS | A、B 同时有独立 Job（Group `31764`、`44828`）。两窗口均见运行中。SQLite 各有一个开放会话，均由 PID `39704` 写入，当时已确认分别为 `20,682`、`10,339 ms`。交叉 Job 成员为 false。B 结算后 A 的原 Job 仍有一个活动成员。A 的第一次并行 Group 到达 fixture 自然截止时间，随后用新的 Group 验证接续。 |
| 正常关闭计时所有者与接续 | PASS | 新 A Group `43680` 始终为同一叶 PID `27680`、FILETIME `134405928448741878`。PID `39704` 正常退出（0），原会话 `324d58bb…` 以 `manager_closed` 结算 `21,763 ms`。第二实例 PID `47560` 保留原 Job，用同一 token `d992b550f2fc…` 和新会话 `a105f3d9…` 从 0 开始；新起点比前一会话最后确认晚 `190 ms`。 |
| 异常退出计时所有者与接续 | PASS | PID `47560` 已提交版本 5、`25,999 ms` 后，按精确进程身份强制结束（-1）。原会话以 `interrupted` 关闭，关闭时间等于最后确认时间 `1796119292800`，段和版本保持不变。第三实例 PID `38488` 仍能观察同一叶，新会话 `740bff08…` 从 0 开始，起点距旧确认 `4,056 ms`，没有补算这段时间。新会话先确认 `5,197 ms`，放行叶后以 `job_empty` 结算 `11,046 ms`。 |
| 原 Job 丢失与人工解除 | PASS | 唯一窗口 PID `38488` 启动 C 后提交版本 3、`15,489 ms`，再精确强制退出（-1）。原 Job 返回 Win32 `2`，重开时叶 PID `47224`、FILETIME `134405929249360410` 均不变。会话 `4cd45524…` 以 `interrupted` 关闭，关闭时间等于最后确认 `1796119340404`。按 Group `27692` 放行叶并人工解除后，仅占位被移除，原会话、结束原因、时长与段逐项相同。 |
| 实际历史、累计、排序、重开回读 | PASS | 重开后共有 7 条已关闭会话与 7 个有效段。A 五条合计 `375,932 ms`，详情显示 6 分 15 秒，三类标签分别可读。B 为 `25,938 ms`，C 为 `15,489 ms`。默认最近添加顺序 C、B、A，改为最近游玩后 C、A、B，匹配有效会话的最后确认时间。最终只读查询没有重复开放会话、同作品有效段重叠或外键异常。 |
| 真实休眠和最终删除 | NOT TESTED | 本轮未取得执行这两项的明确授权。套件中的确定性时钟测试覆盖模拟休眠及观测中断。 |

Windows 截图工具保留了人工解除反馈与真实历史的最近游玩排序。所有本轮隔离窗口及合成进程均已退出，三个合成 EXE 哈希前后一致。 [Windows 原生截图](evidence/phase-4b-clock-fix-windows/actual-recent-play.png)

**复验结论为 PASS。** 上轮缺失时钟导致的原生与生产计时 FAIL 原样保留。修复包已通过规定的 Windows 原生计时、检查点、双实例所有权和生产结算场景。


## Phase 4C · Windows 真实本地 Galgame 兼容性验收

2026-12-01，Windows 11 家庭中文版 x64 25H2（OS Build `26200.9974`），WebView2 Runtime `158.0.4370.45`，非管理员桌面会话（Session 1）。同步 `main` 到 `7dda5c48437fbb57b7bf6831e2d61c25cd5f47f7`。使用已通过 Phase 4B 的 `phase-4b-windows-clock-fix`，源码 `0770d8680e2a46a70516192221ad17ee213d88b4`。复算 ZIP SHA-256 为 `22b770b92315a80f5512a61c488248524430c4fc90273739262ba6592bd797e0`，解压后四个 EXE 及 README 匹配随包清单。管理器使用独立 `SHIONARI_DATA_DIR`，启动后空库已实际渲染。 [Phase 4C 验收标准](windows-acceptance.md#phase-4c--真实本地-galgame-兼容性验收) · [发布包](https://github.com/yumestk/shionari/releases/tag/phase-4b-windows-clock-fix)

只读扫描授权游戏库，按游戏样本建立本地隔离副本，保留中日文和空格等路径特征，排除候选样本的已知原存档。在资源管理器基线测试中，从副本目录直接双击指定 EXE。报告使用样本代号。未测试原安装位置的启动行为。

| 样本 | 入口架构与特征 | 资源管理器直接启动 | Shionari 实测 |
| --- | --- | --- | --- |
| S1 | x86 PE（`0x014c`），Ethornell 1.69，普通游戏 EXE，路径含中文、日文字符与空格 | PASS。实际进入可交互标题菜单。点击游戏自带 Exit 并确认后，所观测进程正常退出。 | NOT TESTED |
| S2 | x86 PE（`0x014c`），已安装中文入口，文件版本字段为空 | FAIL。直接启动即出现 `_inmm.dll` 错误，确认后窗口未响应，未进入主菜单。 | NOT TESTED。直接启动基线失败。 |
| S3 | x86 PE（`0x014c`），Ethornell 1.614.1，兼容版本 1.72，日文与空格路径，汉化版游戏 EXE | NOT TESTED。已准备隔离副本，桌面输入中断时还未双击其入口。 | NOT TESTED |

### 实際进程与最小复现

- S1 资源管理器基线观测到 PID `49912`、创建 FILETIME `134405944685348602`。实时镜像匹配副本中的 x86 入口，读取的进程当前工作目录等于 EXE 所在目录。游戏内选择 Exit 并确认后，同一 PID 与 FILETIME 组合消失。基线期间只观测到同一入口活动，未观察到已确认身份的游戏子进程接续。
- S2 最小复现为从本地隔离副本的资源管理器目录双击已安装中文 EXE，随后对错误框按「确定」。首条错误是 `Registry information is invalid. Quit the program and execute _inmmcnf.exe.`，然后 Windows 将窗口标记为未响应。PID `29596`、创建 FILETIME `134405945294554017`，镜像和工作目录匹配副本。`Get-Process.Responding` 返回 false。错误发生在 Shionari 外，归类为该样本在当前隔离基线中的环境兼容问题。是否与副本路径变化有关尚未复核。未执行配置工具或注册表恢复。
- 该错误的 Windows 未响应代理窗口占据前台，Computer Use 对隔离 Shionari 及第三样本的资源管理器窗口重复返回 `failed to activate captured window`。隔离管理器 PID `44756` 仍响应，窗口实际已渲染。S2 当时仍未响应，未强制终止。已请求用户正常关闭或手动切回隔离管理器。只读 SQLite 快照显示没有启动占位、会话或有效段。

### 尚未覆盖

| 用例 | 结果 | 边界 |
| --- | --- | --- |
| Shionari 普通 EXE、x86 旧游戏、Unicode 带空格路径 | NOT TESTED | S1 已取得直接启动基线和实际进程身份，Shionari 的路径保存、重开回读和启动尚未执行。 |
| 汉化启动器退出后实际游戏子进程继续运行 | NOT TESTED | 已扫描汉化入口，尚无可安全执行且实测确认的真实派生样本。需要命令脚本、重新配置注册表或使用现有存档的候选未运行。 |
| 真实计时、SQLite 检查点、`job_empty`、重复启动及关窗重开恢复 | NOT TESTED | 未取得真实游戏的 Shionari Job，无法对照 Stopwatch 或评估计时误差。 |

**Phase 4C 尚未完成。** S1 的直接启动基线通过，S2 的直接启动基线失败。隔离管理器与 S2 进程在本次核查结束时仍存在。未提交私人路径、游戏文件、存档或截图。
