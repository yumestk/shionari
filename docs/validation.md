# Windows 验收交接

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
