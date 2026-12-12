# 原始证据

- `eval-dev-first.json`、`eval-dev.json` 是开发集调参过程。保留集第一次在排序固定后运行，见 `eval-holdout.json`。
- `eval-{dev,holdout}-reviewed.json` 是独立审查修复和同音词身份复核后的回归结果。
- `bench-*.json` 包含 2,000 次实际查询及分阶段样本。对应 `*-time.txt` 是 macOS time 的进程统计。
- `index-*.json` 是同一 gzip 的构建与复建。SQLite 产物哈希为 `096a6ac192f396f2e285b006021ffe8145fdb1df5227f025c3b8bf520b5103fc`。
- `mac-*.png/.json/.log/.network.txt` 分别为同 PID 窗口截图、原生测试记录、Wails 本地日志和该 sandbox 内的外连对照。四次测试使用同一真词典。
- `yomitan-holdout.json` 是扩展原生查词组件的对照。原文、标签和生成对照词典的方法见实验目录。

证据中只有原创输入、匹配词条标识、聚合数据及少量界面释义。原始词典、转换 ZIP、两份索引、收藏库、浏览器 profile 和所有二进制留在实验目录之外。
