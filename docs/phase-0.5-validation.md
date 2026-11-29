# Phase 0.5 · 关键技术风险验证

测试环境为 macOS 26.4 ARM64、Go 1.27.1、Node 24.22.1、Wails CLI／Go module／npm runtime 3.1.0、modernc.org/sqlite 1.56.0 和 NSIS 3.13。Windows x64 为下一步人工验收环境。报告中的 Windows 状态只来自构建及静态检查。

## 结果

| 检查 | 状态 | 证据与选型影响 |
| --- | --- | --- |
| Job Object 的正常退出、启动器接替、启动失败、强杀管理器、Job 隔离和 x86 子进程 | **仅交叉编译通过** | Go 测试主程序为 Windows x64，fixture 为 x86，两个 PE 仅静态导入系统 `kernel32.dll`。六项原生行为待 Windows 执行。 |
| React／TypeScript 与 Wails 生成绑定 | **构建通过** | CLI 生成 1 个服务、4 个方法、3 个数据模型和 1 个事件。`npm ci` 后 `tsc` 与 Vite 发布构建成功。 |
| macOS SQLite | **已实际运行并通过** | `TestSQLiteReopen` 使用独立临时库，断言拒绝空值、保存 Unicode 文本、关闭并重新打开后按相同 ID 回读。 |
| macOS 桌面 IPC、事件与窗口 | **已实际运行并通过** | 实际点击后收到 Go 的结构化记录、`EMPTY_TEXT` 错误与 `GO_EVENT_OK` 事件。窗口最小化、还原和关闭通过。进程退出后以同一目录重开，从界面读回 ID 1 和 `mac-phase05-full`。 |
| macOS 原生文件对话框 | **取消路径通过，选中路径尚未验证** | 原生对话框打开，按 Esc 返回 `{"path":"","cancelled":true}`。自动化未取得所选文件的非空路径，Windows 指南要求验收选择成功和取消两条路径。 |
| Wails Windows x64 便携产物 | **仅交叉编译通过** | `CGO_ENABLED=0` 生成 x64 GUI PE，`TestSQLiteReopen` 的 Windows 测试二进制也能链接。应用静态导入只有 `kernel32.dll`，仍动态使用系统 Win32/WebView2。 |
| Windows 分发 | **安装包构建通过，安装执行尚未验证** | NSIS 3.13 生成当前用户安装包，x86 安装器外壳封装 x64 应用，包中含 WebView2 在线引导。安装、WebView2 缺失时的行为、快捷方式、重启持久化和卸载待人工运行。 |
| Windows Wails 交互 | **尚未验证** | WebView2 启动、Go IPC 数据和错误、推送事件、文件选择、窗口生命周期、SQLite 写读和重启持久化均由目标机验收。 |

安装产物仅供验收，未做 Authenticode 签名。构建在 macOS 完成，未运行 Windows CI。直接从受限 shell 启动 Mac GUI 时，Cocoa 初始化曾以 `SIGABRT` 退出。在桌面会话复测后已通过启动和上述端到端用例。Mac 应用包采用临时签名，目标版本设为 macOS 26.0，用于匹配本轮环境。

## 选型判断

保留 **Wails v3.1.0 + Go + React/TypeScript + SQLite** 条件性推荐。构建证据明确了两个工程点：SQLite 可随 Windows 可执行文件交叉链接，无须额外分发 SQLite DLL；NSIS 可从当前开发机产出安装测试包。决定是否接受 ADR 的依据仍是 Windows 运行记录，特别是启动器接替、强杀管理器后的进程存活和带 WebView2 的安装路径。若根进程归属或 x86 失败，先检查 Win32、外层 Job 和样本权限；若 Windows 端 IPC 或安装路径有可复现阻断，再重评框架。

本次只使用自建进程和测试数据库。Windows 文件和命令见 [人工验收指南](windows-acceptance.md)。相关产品边界已更新至 [MVP 范围](mvp-scope.md)。[ADR 0001](adr/0001-desktop-stack.md) 维持 Proposed。

## 交接产物与源码

- Phase 0.5 交接提供的 Windows 测试包含两种架构的 Job 测试、Wails 便携应用、NSIS 安装器和 SHA-256 清单。
- [Wails Spike 源码目录](../spikes/wails/README.md)含生成绑定、锁文件、SQLite 测试和重建说明。

## Windows 回填

| 项目 | 记录 |
| --- | --- |
| Windows 版本、WebView2 版本 | 待填 |
| Job 六项用例及退出码 | 待填 |
| Wails 便携 EXE 的交互与重启持久化 | 待填 |
| NSIS 安装、开始菜单启动及卸载 | 待填 |
| 首条失败日志及文件哈希 | 待填 |
