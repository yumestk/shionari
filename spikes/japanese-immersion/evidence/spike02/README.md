# Spike 02 证据

各负载目录含独立发布者发送记录、Wails 采集、进程采样和汇总。发布者 JSON 的每项发送记录带独立测试标记、时间和连接号。Wails 文件保留 Go 接收和提交时刻，以及原生 WebView 的稳定显示样本。四档短负载和复跑的长负载来自相同的最终实验版本。 [对账脚本](../../tools/stream_results.py)

- final-normal、fast、burst、extreme 分别记录 2、10、100、1,000 条/秒。两档压力用微突发。
- soak 记录复跑的分批样本与 30 分钟最后阶段快照。soak-first 保留首轮的阶段快照和发送记录。两轮均无长跑正常关窗回执，四档短负载各自保存完整关闭记录。运行期间同机也进行了窄窗、宽窗和减弱动态效果验收，使用 Caffeinate 维持显示与系统唤醒。
- live 保存查词、固定原句、切换、丢弃提示、独立发布进程退出和重启的原生实测。PID、本机回环端口及时间戳均来自这些合成测试。
- regression 保存旧离线交互和收藏的独立实测。
- go-race-tests.txt、frontend-tests.txt、evidence-tests.txt 与 ingress-benchmark.txt 保存自动化输出。build-summary.txt 保存工具链、目标格式和本地构件哈希。

图像由进程 ID 匹配 Wails 独立窗口后截取。记录里的台词均为原创样例，测试标记属于合成发布者。 [报告](../../REPORT-SPIKE02.md)
