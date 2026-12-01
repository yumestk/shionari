# ADR 0001 · 桌面技术栈

**状态** Accepted  
**提出日期** 2026-11-29  
**接受日期** 2026-11-29

## 背景

Shionari 是本地优先的 Galgame 管理器和个人作品档案馆。Windows x64 运行并完整验收，macOS ARM64 为主开发平台。早期调研及 Phase 0.5 探针用于确定正式工程的桌面、IPC、存储和原生进程边界。 [MVP 范围](../mvp-scope.md) · [Phase 0.5 报告](../phase-0.5-validation.md)

## 决定与依据

项目负责人接受 **Wails v3.1.0、Go、React/TypeScript 和 SQLite**。Windows 与 macOS 使用相同 Go 业务逻辑，IPC 使用生成的 Wails 绑定，持久化使用 `database/sql`、`modernc.org/sqlite v1.56.0` 及显式版本迁移。未来本地 EXE 的进程跟踪沿用 Windows Job Object 路径。

Windows QA 提交 `7b6da686f282a5e3e30909c126497c3d9d9b45be` 的普通用户实测确认了 Wails 启动、结构化 Go 错误、SQLite 重启回读、NSIS 当前用户安装及六项合成进程 Job Object 用例。QA 判断现有问题不阻塞手输路径、添加作品及读回的 Walking Skeleton。 [Windows QA 证据](https://github.com/yumestk/shionari/blob/7b6da686f282a5e3e30909c126497c3d9d9b45be/docs/validation.md) · [应用架构](../application-architecture.md)

## 遗留风险及后续验收

| 事项 | 实际状态与后续验收 |
| --- | --- |
| 原生文件对话框取消 | Phase 0.5 在 Windows 按 Esc 会返回 IPC 错误。移到游戏导入阶段修复。实机验收成功选择、取消和非取消失败三条路径，取消时保留原输入且不报错。 |
| 真实 Galgame 兼容性 | Phase 4C 待人工验收。用普通 EXE、32 位旧游戏、Unicode 路径与汉化启动器派生子进程样本核对进程归属、重复启动、管理器退出、计时与恢复。 [验收清单](../windows-acceptance.md#phase-4c--真实本地-galgame-兼容性验收) |
| WebView2 运行边界 | 普通用户桌面通过。受限 PowerShell 的 controller 初始化失败仍保留为失败，实体屏幕文字可读性和缺少 WebView2 时的安装引导尚未验证。正式产品 QA 使用普通用户桌面。 |
| 安装及卸载 | 探针的 NSIS 安装和卸载后状态通过。开始菜单直接点击和实际卸载操作及退出码仍待覆盖。 |

若正常权限的 Windows 环境出现影响核心能力、无法规避的 IPC、数据库或发行问题，再重新评审此决定。 [技术选型记录](../technology-selection.md)
