# Windows x64 复验

目标为 Windows 11 x64 普通用户会话，记录系统版本、WebView2 Runtime、CPU、内存、显示缩放、电源模式及同机后台负载。实验程序集和命令从本分支本地构建，前端依赖与 macOS 基线一致。

1. 在两个独立目录构建基线与优化版本，使用相同 Node、Go 和前端 lockfile。仅从本轮生成器建立 `SHIONARI_DATA_DIR`，每种写入场景使用独立副本。Windows 合成游戏使用仓库的 `cmd/launch-fixture`。将单个合成作品的启动路径指向该 EXE，检查运行状态、结算和最近游玩顺序。
2. 对 50／500／2,000／10,000 作品重复记录进程到窗口、首张背景和可交互代理。比较首次空库、重启和有库重开。记录 WebView2 browser、renderer、GPU 及网络进程的 PID 和退出对应关系。
3. 重放游戏库搜索及四种排序、筛选组合、快速输入、连续滚动、作品详情与返回。覆盖 Windows IME 输入、长标题和高 DPI。以同样的事件完成口径记录尾延迟，与磁盘冷启动口径分别记录。
4. 重放首页方向键与快速选择、JPEG／PNG 和高清图、缺图与坏图、历史密集的作品。实测跨页时的正确最终背景、可见空白和持续操作内存。WebView2 的 rAF 与真正呈现帧分别记录。
5. 切换个人档案年度，核对跨年分段、总时长、年度天数、日明细和手动写入后刷新。始终与同一份数据的独立对账值比较。
6. 在独立副本中重复 ZIP 创建和恢复，检查目标确认、文件占用、跨进程锁、待重启状态、提交点、回退 ZIP、重启及拒绝超容量。按既有 Windows 验收清单补进程终止和恢复用例。 [原 Windows 验收清单](../windows-acceptance.md)
7. 保留全部失败与重试。交叉编译可证明 PE 产物，实际窗口、启动路径 I/O 和性能结论由这轮 Windows 实机证据确认。

本轮交叉构建使用 Go 1.27.1、`GOOS=windows GOARCH=amd64 CGO_ENABLED=0` 及 `-tags production -ldflags='-s -w -H windowsgui'`，产物经 `file` 核对为 GUI PE32+ x86-64，SHA-256 为 `a3933f3a1785725bc0275fb12f8335389a26da16eae2f1380355c2dc6c1d8b13`。目标 `go vet` 通过。 [构建日志](evidence/regression/windows-build.txt)
