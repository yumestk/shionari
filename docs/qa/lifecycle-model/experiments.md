# 如何复跑与质疑结果

[建议](README.md) · [原始计划](plan.md) · [审计表](decisions.tsv) · [Go 对照输出](baseline.log) · [最终模型输出](checks.log) · [干净导出复核](clean.log)

macOS arm64，Go 1.27.1，Python 3.14.6，Python SQLite 3.53.4。Go 使用项目的 modernc.org/sqlite。模型可用 Python 3.11+ 和支持 STRICT 的 SQLite 运行，用到的都是标准库。以下命令从研究分支仓库根执行。无需启动 Shionari、Windows 程序或服务。

```sh
python3 -B -m unittest discover -s spikes/lifecycle-model -v
python3 -B spikes/lifecycle-model/baseline.py
```

第一条应看到 43 项测试及最终 OK。第二条需要项目 Go 依赖，执行一次虚拟 overlay 测试，要求 7000、5000、18000 和拒绝额外表四个结果同时成立。两条都可在 git archive 生成的干净副本中运行，仅读取仓库内合成夹具。所有可写数据库在临时目录，测试结束清理。Git 检出中还能离线核算 Windows 日志。若没有指定 Git 对象，先单独取回该研究分支。

```sh
git fetch --no-tags origin codex/windows-lifecycle-research-w2-w3
python3 -B spikes/lifecycle-model/baseline.py --qa
```

`--qa` 固定读取 489da25d4925a342e386669e4072b20c01099345 的 [复核器](https://github.com/yumestk/shionari/blob/489da25d4925a342e386669e4072b20c01099345/spikes/windows-lifecycle/verify.py) 和 [14 行回放](https://github.com/yumestk/shionari/blob/489da25d4925a342e386669e4072b20c01099345/docs/qa/windows-lifecycle/evidence/replay.jsonl)。执行它对补记、重复、区间偏移的三项变异检查，再由本轮脚本直接从 scene.jsonl 的进程时间和账本算误差，并核算抢先结算短缺。只核对入库数据内部一致性。没有在 macOS 重放原生事件或用合成输入冒充 Windows 结果。

## 实验单位与独立判据

- [Go 对照](../../../spikes/lifecycle-model/baseline.go.txt) 给正式 internal/launch 增加仅测试进程可见的虚拟文件。复用 [历史测试替身](../../../internal/launch/play_test.go) 和两个独立库连接，真实执行 Start、Statuses、refresh、PlayHistory 和 SQLite 事务。合成 Job 和时钟每秒前进一步，目标观测至第 7 秒，已提交第 5 秒。角色是夹具约定，旧代码只收到活动数。夹具来自 v8-lf.zip。另在副本上用真实 MatchesSchema 先接受再拒绝额外表，参考 Schema 仅在内存构造。
- [资格判断](../../../spikes/lifecycle-model/model.py) 和 [对照实验](../../../spikes/lifecycle-model/test_model.py) 将合成进程按 PID、创建时间和镜像表示。可见窗口策略只在相邻两端都有可见窗口时计时。相同输入下 A 在 0–7 秒，B 在 7–14 秒，分别指定谁是游戏。全组 14 秒，追根 7 秒，窗口 4 秒，指定 A 或 B 各 7 秒，无角色 0。用目标出现前和退出后的断言识别“总数正确但对象错误”。即使指纹一致，业务角色反转仍会错选，这是保留的负例。
- **有界枚举**　五种帧为原成员 A、缺名但原 A 可重验、只剩 B、拒绝查询、不同 token。长度 6，间隔 650 ms，共 5⁶ = 15,625 条。独立预期直接统计相邻标签都在前两类的边数。它检验资格与断段，不遍历进程空间，不使用数据库。
- [SQLite 原型](../../../spikes/lifecycle-model/ledger.py) 复用旧数据库副本中的 launches、play_sessions、play_spans、约束和触发器。只增加实验表，不改变 user_version。control 保存停止意图、授权版本和本次启动的单调时间下界，pin 保存实例，删占位时一并删除。外部读连接按 SID 聚合绝对段值，核对基点、确认点、原因、时长和占位。[双连接测试](../../../spikes/lifecycle-model/test_ledger.py) 有两个线程在屏障后实际争抢。其余指定顺序用独立连接串行安排，未声称覆盖所有调度。
- [故障实验](../../../spikes/lifecycle-model/test_faults.py) 把已采到 9 秒、写至 5 秒的同一初态分别交给第 10 秒检查点、选择 B、重选 A、另一实例停计，穷举 4! 个顺序。只有检查点排首的 6 种能保留 10 秒，其余 18 种保留 5 秒。核对胜出次数、原因和停计位。触发器分别在更新段、删占位、提交停计意图时中止。丢应答由 SQLite 成功 commit 后抛错模拟。模拟崩溃只丢弃实例内存并关闭连接，未杀真实进程，未测断电。
- [反例回归](../../../spikes/lifecycle-model/test_review.py) 还逐列比较 v7/v8 × LF/CRLF 历史作品、启动配置、原会话和分段、v8 手动记录，查外键、完整性与维护查询。在原型中建表期间用第二连接插入旧占位须返回 SQLITE_BUSY。建表完成后旧 SQL 依然可以绕过新逻辑。两者共同限定“必须隔离旧版”的结论。

## 被淘汰的假设与保留的代价

| 假设 | 最小反例或观测 | 选择 |
| --- | --- | --- |
| 全组或只追根就够 | 助手延长时长，追根可能把末级整个区间换成启动器 | 可信实例持续复核，歧义时暂停。角色不明无法保证首次全自动 |
| 观测到零就由任意实例关账 | 同一次 7 秒采样，观察者先到仅保存 5 秒 | 写者优先。合作时两种顺序均 7 秒，失联仍只有 5 秒 |
| 每个样本落库就能解决归属 | 650 ms 步长至 7,150 ms，五秒周期 1 次更新保留 5,200；每次写 11 次保留 7,150。两者都需要先知道目标 | 无严格尾损目标时保留现有周期。更新数不代表磁盘写次数或实测资源代价 |
| 把控制元数据放进旁路文件即可 | 切换目标需要同一提交撤销写权、封账、更新授权。独立文件缺少该原子点，还需对齐库代和恢复 | 权威事实入同一事务。偏好只提供建议，可独立失效。旁路文件风险为设计推论，未跑文件双写 |
| 持柄进程或独立计时服务能解决所有场景 | [Windows 持柄对照](https://github.com/yumestk/shionari/blob/489da25d4925a342e386669e4072b20c01099345/docs/qa/windows-lifecycle/evidence/replay.jsonl#L5-L9)只恢复成员可查性。未观察的时间、未知成员角色没有证据 | 首版复用管理器。若必须跨崩溃发现后生成员，单独评估只持查询权方案。独立采样者另需升级、退出和双重崩溃协议，未做部署验证 |

## 原型自身被推翻的地方

| 可复现版本与失败记录 | 触发方式与修正 |
| --- | --- |
| 826e7ec + 后续 test_rebind_cannot_block_quit，[退出失败](quit-red.log) | W 采至 7 秒，O 改绑定并认领，W 退出仍提交旧尾段，被版本检查拒绝。退出前按开放 SID 和身份过滤，只丢失无权提交的部分 |
| 96d2e13，[过期死亡通知和时钟](review-red.log) | W→O→第三观察者，第三方传入 W 的死亡判断误关 O。改成核对 SID 与进程二元组。重放 0、1、2、1、2 秒曾结算 3 秒。拒绝旧 uptime。单独回拨 UTC 曾产生 10000 开始、6000 结束的行，改为中断旧会话 |
| d4e228a，[切换写者](handoff-red.log) | 已提交 5 秒后，在 2 秒旧基点接手并采到 5 秒再多记 3 秒。增加同一 token 的持久时间下界。旧占位没有控制行会在 JOIN 中消失，改为拒绝带占位升级 |
| feb8071，[独立复查](guard-red.log) | 缺计时时钟或倒序样本绕过等候，改用独立调度时间。30 秒恢复时重放 7–9 秒缓存，改用授权时刻和认领时刻下界。禁止在空闲检查与建表中间插入旧占位，两个操作放进立即事务 |

全部修正后的断言以 [checks.log](checks.log) 为准。原型中 `control_ms` 是测试驱动推进的调度时间，和 uptime 使用同一启动时间域，独立于可缺失的游玩样本。Win32 适配器仍须在锁内现场采集，禁止重放 UI、通知或缓存中的进程事实。控制时钟本身若不可信须停止自动接手。模型不能替代对真实采样延迟、锁占用、身份来源、操作系统终止和窗口许可顺序的验证。

审阅者在两个隔离导出上独立挑战 826e7ec 和 feb8071。后者独立跑过 40 项及 Go 基线，最后三项修正由主会话复跑。可用模型均来自同一供应商，未做跨供应商复核。环境未提供独立会话转录文件，审计依据是本次操作、Git 历史、红绿日志和可执行断言。早期排列测试误把元组当字符串，初始异常未归档，修正后的排列结果和独立失败保留在 quit-red.log。
