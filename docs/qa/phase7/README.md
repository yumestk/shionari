# Phase 7 开发状态

以 `codex/phase7-integration` 为集成分支。Windows 验收和正式发布尚未放行。交接由开发端维护 [development.md](../../development.md)，验收端另记结果。

## 工作顺序与验收条件

| 阶段 | 责任与接口 | 放行条件 | 进度 |
| --- | --- | --- | --- |
| 7A | launch 监视器保留原 Job。启动快照包含作品、token、阶段、启动者和根身份。计时另验本次目标。 | 角色反例、陈旧事件、时钟、关停尾段和既有回归通过。默认不切策略。 | 独立开发 |
| 7B | SQLite 按 token、会话、写者身份和版本做事务裁决。停计覆盖提交时同库已有任务，后续启动独立。 | 旧连接不能绕过，切换和停止撤销旧授权。迁移须另有备份、回退实证和负责人批准。 | 独立实验 |
| 7C | 窗口控制器请求保存、询问任务状态和请求停计。服务负责拒绝新启动与等待已受理操作。 | 迟到确认无效，失败可恢复。托盘可达、协议与资格经验证前不启用隐藏续计。 | 模拟服务 |
| 7D | 主控审查各分支差异，安排独立复核，按固定提交交接。 | 通过全套开发端检查，单列未验 Windows 行为。 | 待集成 |

[决策和证据](decisions.tsv)记录每一步的结论。重跑入口见[验证指南](../../verification.md)。测试只使用合成数据和仓库历史夹具。

## 已核对的基线

- 开发线为 `a86af2b`、`c78eceb`、`c8005a7`。W1 已含验证体系。
- 从 `a86af2b` 分出的 [发布复验](https://github.com/yumestk/shionari/tree/4de09eb/docs/qa/windows-release-1217)、[合成进程](https://github.com/yumestk/shionari/tree/489da25/docs/qa/windows-lifecycle)、[真实入口](https://github.com/yumestk/shionari/tree/b2327a3/docs/qa/windows-real-1218) 依次相承。[生命周期模型](https://github.com/yumestk/shionari/tree/876c3af/docs/qa/lifecycle-model) 基于 W1。研究线只读。
- 在两份独立的 git archive 副本核对原始事件。于 b2327a3 运行 `python3 -B docs/qa/windows-real-1218/verify.py` 和 `python3 -B spikes/windows-lifecycle/verify.py`。于 876c3af 运行 `python3 -B -m unittest discover -s spikes/lifecycle-model` 和 `python3 -B spikes/lifecycle-model/baseline.py`。后者在真实 v8 库复现同一游戏观测 7 秒，写者先结算保留 7 秒，旁观者先到保留 5 秒，助手独存 11 秒时全 Job 入账 18 秒。均未在本轮运行 Windows 游戏。
