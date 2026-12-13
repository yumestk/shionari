# 复验输入与时序

使用独立物理目录，启动应用前把绝对路径设为 `SHIONARI_DATA_DIR`。目录快照只含合成数据。使用未被应用打开的原始副本进行比较。

## 历史数据库

- v7 原始输入为仓库 [Phase 6B 归档](../../../internal/backup/testdata/phase6b-v7.zip)，其 SQLite 条目 SHA-256 为 `d44128b896346fb7a355e1a115299417c87bb66f6288711df60e9325585bea1f`。解出后，用历史源码 `db65bc4a87d55de0f3a19b428bf9d26394923521` 的 `storage.Open`、`SetCover` 和 `SetBackground` 在第一部作品写入合成图，得到 [v7 目录快照](evidence/fixtures/phase6b-v7-directory.zip)。
- 在该库的副本上，用历史源码 `a9d42af1d7559496c32a0a1ec6b8994b9248e02f` 自己执行迁移和设置图片。用 `SavePersonal` 写入作品 1 的 0.0 分、2024-02 通关日期和无日期 90 分钟，用 `SaveManualPlay` 写入作品 2 的 2026-07-07、150 分钟。得到 [v8 目录快照](evidence/fixtures/phase6b1-v8-directory.zip)。历史 v7 没有这些个人字段。
- 快照用于解压后直接启动。先复制一份目录作为只读预期值，再用当前二进制分别首启和重启。各自创建应用 ZIP，修改恢复前库的亮度，再经应用预检、确认完整替换、退出重启。运行 `python3 compare-legacy.py 原始目录 当前数据目录` 逐列对账，并检查图片文件哈希。应用 ZIP 的兼容性另由 `TestRealPhase6BV7BackupMigration` 和 `TestV8BackupRoundTripsAllPersonalData` 覆盖。

## 异步回归

在临时构建目录修改 Wails 绑定，仅对 IPC 的发出或回包增加屏障。保存、查询和事务继续经真实 Go 服务。用空库重复两个用例。

1. 挂起作品 A 的 `SaveImport` 发出动作。切到设置再回游戏库，填第二份草稿，取消时捕获真实 `ListWorks` 的空响应并暂不交付。放行 A，随后释放空响应。游戏库必须显示 A，SQLite 必须只存在一个 A。
2. 挂起作品 A 的 `SaveImport`，切到首页并等空库标题出现。放行 A。当前首页必须直接显示 A。
3. 用已有一部作品的库重复前一场景。在导入完成后使首页刷新请求返回失败。游戏库可能在同一时段独立发出刷新，需要按请求发出顺序只拦截首页。旧榜保留且出现重试。解除故障并点击重试，榜中必须包含新作品。
4. 使用 QA 01 的原生步骤再次确认迟到提交不会覆盖第二份未保存草稿，个人档案作品数能自动更新。参见 [QA 01 原始步骤](https://github.com/yumestk/shionari/blob/dbc9132274dd63b340b6eb071ceac76c37d3bc63/docs/qa/release-readiness-01/reproduce-ipc.md)。

## 性能

使用 [Performance Lab 01](https://github.com/yumestk/shionari/tree/59b4b2a5bf22bff1f4aceac114e02bd699870728/docs/performance-lab-01) 的 50、500、2,000 档合成输入。复制 `lab`、`performance_enabled.go`、`performance_disabled.go` 和基准文件到另一个源码副本，应用该分支 `main.go` 的插桩。按其 README 执行 Go 10 次单次样本、Node 30 次样本和 Wails `native.py`，2,000 档另测 100 秒持续操作。运行 `lab/summarize.py` 汇总原值。生产文件清单不含实验探针。
