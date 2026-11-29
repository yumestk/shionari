# macOS 主开发端交接

## 当前阶段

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

Job Object 六项用例均须通过，退出码为 0。然后按 [Windows 验收指南](../windows-acceptance.md) 实测 Wails 便携版、重启回读、安装与卸载。安装器未签名，保留系统防护及权限策略。Wails 依赖系统 WebView2，若运行时缺失，请记录引导行为。套件验证的是合成进程，同树辅助进程、代理启动和真实游戏样本仍是后续风险。

QA 将实际输出与失败证据提交到 [Windows 验收交接](validation.md)，注明上述源码 SHA 与 ZIP 哈希。开发端沿该提交定位缺陷，等待项目负责人决定 ADR 和下一阶段。
