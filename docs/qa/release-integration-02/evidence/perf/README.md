# 性能证据

- [指标 CSV](metrics.csv) 由 Performance Lab 01 的 `lab/summarize.py` 汇总。分位数、样本数及场景状态均保留。
- [Go 和 Node](go-integrated) 包含逐次结果、选带及排序顺序 SHA-256。
- [原生进程和窗口](native) 中的 `run.json` 描述输入、退出及场景结果。逐条压缩事件保留 IPC、待处理图片、rAF 和 Go 堆。进程记录包含 WebKit RSS 候选进程，归类口径见前置实验。

发布版进程证据保留本轮应用进程和随本轮退出消失的 WebKit 候选。PID 已换成每轮内部编号，外部父进程编号归零。重新汇总后的指标 CSV 与原计算一致。
