# macOS 主开发端交接

## 当前交接 · Phase 1 设计

设计提交为 `593857dfe795f66f2a73854dd879bb6840742b9a`，包含 [MVP 需求](mvp-scope.md)、[应用架构](application-architecture.md)和[核心数据模型](data-model.md)。这个 SHA 用于评审设计。当前没有正式 Walking Skeleton 源码或新的 Windows 构建待验收。

- **前置检查。** 开始本轮时本地与远端 `main` 同为 `7fe5c5752d76b32b24f992f4dbba92f1a8c86b4b`，工作区干净。任务书提到 Phase 0.5 已完成 Windows 实机验收，GitHub 的 [QA 记录](validation.md)仍是待回填，也未发现相关分支、Issue 或 PR。ADR 0001 保持 Proposed，由项目负责人决定是否接受。
- **已验证。** 在 macOS 用 Phase 0.5 的 Go 依赖锁定和 `modernc.org/sqlite v1.56.0`，在独立临时库运行文档中的 Schema 草案。验证 Unicode 标题和路径、无配置作品、SQL 约束、外键、每条作品最多一份配置、闭库重开后回读、版本迁移重复执行、级联删除及新版本拦截。临时验证通过，仓库中未生成正式迁移、产品测试或二进制。
- **已知问题。** 从固定版本的 Wails v3.1.0 源码核对到 Windows 取消会向上传递错误，Phase 0.5 探针没有归一化这一路径。此前 macOS 已验证取消结果。Windows 的实际表现及是否有其他影响选型的阻断仍待 QA 回填。手输路径的骨架无需原生对话框。 [源码核对与适配边界](application-architecture.md#文件选择取消)

### Windows 端下一步

拉取 `main`，优先把已有实测结果、版本、源码 SHA 和首条失败日志提交到 [QA 交接](validation.md)。已有通过记录可直接引用。缺少取消用例证据时，使用下方 Phase 0.5 预发布的 Wails 便携应用，点「选择文件」，先选自建文本文件确认能取得路径，再点「选择文件」并取消，记录收到的是 `cancelled: true` 还是 IPC 错误。完整的成功及错误处理标准见 [Windows 验收指南](windows-acceptance.md)。

待 ADR 正式接受且关键阻断收尾后，再按设计实现和构建正式骨架。新增作品、空白拒绝、无路径、Unicode、退出重开回读及 Windows 构建的标准见 [Walking Skeleton 验收计划](application-architecture.md#验收计划)。届时另行交接待验收源码 SHA、构建产物和实际测试结果。

## 上一轮 · Phase 0.5 验收基线

Phase 0.5 Windows x64 实机验收。ADR 0001 为 Proposed。验收基线源码提交为 `ac7fe49d2e31f3e1c4a79c81bc6a35e151b99fe9`。[基线提交](https://github.com/yumestk/shionari/commit/ac7fe49d2e31f3e1c4a79c81bc6a35e151b99fe9)

已交付 Phase 0 调研与选型文档、Windows Job Object 探针、Wails v3.1.0 Spike、Windows x64 便携应用和当前用户 NSIS 安装包。Windows ZIP 由 macOS 构建，是同一份源码的 Phase 0.5 测试产物。原生测试只操作自建测试进程。

## 开发端记录

| 项目 | 结果 |
| --- | --- |
| Job Object x64／x86 测试程序 | macOS 交叉编译成功，PE 架构、静态导入和哈希已核对。Windows 原生行为待验收。 |
| Wails 发布构建 | 已在 macOS 重新通过 TypeScript、Vite、SQLite 单测及 Windows x64 交叉编译。预发布安装器在 Phase 0.5 构建完成。 |
| macOS Wails 运行 | IPC、结构化错误、事件、窗口生命周期和重启 SQLite 回读通过。文件对话框打开与取消通过。选中文件后的路径回传未验证。 |
| Windows 实机 | 远端仓库尚无 QA 验收记录。Job Object、Wails 界面操作和安装卸载全部待回填。 |

## Windows 验收

从 [GitHub 预发布](https://github.com/yumestk/shionari/releases/tag/phase-0.5-windows-validation) 下载 `phase-0.5-windows-x64.zip`。`Get-FileHash -Algorithm SHA256 .\phase-0.5-windows-x64.zip` 应返回以下哈希。

```text
b833b3962e376815041fc805b008a42f25042224a2f0881ad4f5b583027614ec
```

完整解压，从解压目录用普通权限 PowerShell 执行。

```powershell
.\job-probe-x64.exe -test.v '-test.run=^(TestJobTracking|TestManagerCrash|TestJobIsolation)$' -test.count=1
$LASTEXITCODE
```

Job Object 六项用例均须通过，退出码为 0。然后按 [Windows 验收指南](windows-acceptance.md) 实测 Wails 便携版、重启回读、安装与卸载。安装器未签名，保留系统防护及权限策略。Wails 依赖系统 WebView2，若运行时缺失，请记录引导行为。套件验证的是合成进程，同树辅助进程、代理启动和真实游戏样本仍是后续风险。

QA 将实际输出与失败证据提交到 [Windows 验收交接](validation.md)，注明上述源码 SHA 与 ZIP 哈希。开发端沿该提交定位缺陷，等待项目负责人决定 ADR 和下一阶段。
