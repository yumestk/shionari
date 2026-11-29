# ADR 0001 · 桌面技术栈

**状态** Proposed  
**提出日期** 2026-11-29  
**验证状态** Phase 0.5 已完成构建与本机验证，Windows x64 实机验收待完成。

## 背景

首版目标是离线管理本地 Galgame，可靠启动、跟踪进程并结算时长。个人开发者熟悉 Go，Rust 经验较少。Windows x64 运行游戏并完成全功能验收。macOS ARM64 用于开发，未来可支持作品浏览和个人档案管理。沉浸式阅读为待验证的可选扩展。 [MVP 范围](../mvp-scope.md)

## 提议

- 采用 **Wails v3.1.0、Go、React/TypeScript 和 SQLite**。固定 CLI、Go 模块和前端 runtime 版本。SQLite 优先验证 `database/sql` 与 `modernc.org/sqlite`，用显式 SQL 迁移。
- 业务逻辑独立于 Wails 服务注册和事件。平台文件隔离 Win32。对普通直接启动及可归属的启动链优先验证 Windows Job Object。会话在 SQLite 内提交检查点并幂等结算，恢复时使用最近已提交的秒数。
- Windows x64 原生探针、候选壳安装与启动的 smoke，以及实际游戏样本都通过后，由项目负责人接受或调整本提议。 [验收检查](../technology-selection.md#验证结果和进入开发前的检查)

## 取舍

Go 熟悉度能持续降低编码、测试和人工审阅成本。LunaBox 和 YukiHub 的同源 Go 实现展示了 Windows 进程探测。Phase 0.5 已交叉编译 Job 探针及 x86 子程序、Wails 应用和 NSIS 安装包，并在 macOS 运行了 SQLite 重开测试。Windows 原生行为、应用交互和安装都待实机验收。v3.1.0 是正式版，具备服务绑定和多窗口。v2.17.1 有更长的使用历史，跨到 v3 涉及窗口、绑定和生命周期迁移。Tauri 2 + Rust 有 KoiPage 的 Job Object 与恢复实现以及成熟的分发工具链，保留为备选。 [Phase 0.5 报告](../phase-0.5-validation.md) · [选型比较](../technology-selection.md) · [固定提交证据](../competitive-analysis.md)

## 影响和重评

Wails v3 的正式发布历史较短，Go、绑定生成、WebView 和 Windows 打包要一并验收。SQLite 选用 Go 驱动的版本及资源成本尚待验证。Job Object 不覆盖所有提权和代理启动形态。若 Windows 实机复现难以规避的 Wails IPC、窗口或安装阻断，或后续关键原生组件接入已有明确而可验证的 Rust 优势，重开此 ADR。支持范围和恢复口径先由项目负责人确认。
