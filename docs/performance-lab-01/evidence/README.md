# 原始证据

- [逐轮指标 CSV](metrics.csv) 使用 [summarize.py](../../../lab/summarize.py) 复算。行保留层级、样本数、分位数、最大值和运行状态。
- [合成库清单](fixtures) 保留输入规模、Schema、资源数量、尺寸、格式、逻辑字节数和完整性结果。
- [Go 基线及查询计划](go-baseline)、[SQL 行读取](go-sql)、[优化端 Go 基准](go-optimized)、[Go／Node A/B/A](go-paired) 与 [Node 堆采样](go-catalog-heap)。
- [真实窗口原始事件和进程采样](native)。每轮附 `run.json`，压缩 JSONL 解开后可逐行解析。包括成功轮、试跑失败、压力重复、截图专轮、手动增删改、内存持续负载和恢复首启。
- [早期试跑](initial-pilots) 来自修正时间分布门槛之前的输入，供探针诊断。
- [备份阶段、磁盘采样与 CPU profile](backup)。`recheck-*` 为 `wait4` 资源复测。首次阶段日志保留系统资源命令报错。 `first-window-early-resolution-*` 保留脚本提前求值错误，首次真实 Wails 恢复以 `native/backup-pending-first-window` 为准。
- [回归命令输出](regression) 包含沙盒限制与有环回权限的重试、前端构建和 Windows 目标结果。
- 真实 macOS 窗口截图采用 Medium 合成库，图像为同一窗口截取得到的缩放 JPEG。 [首页](home.jpg) · [游戏库](library.jpg) · [游玩历史](history.jpg) · [个人档案](profile.jpg)
