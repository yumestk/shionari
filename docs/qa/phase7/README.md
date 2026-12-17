# Phase 7 集成候选

目标是保留 Job 的启动归属，让已确认游戏独立计时，在关闭窗口时仍可安全跟踪。开发端交接 [1e59e49](https://github.com/yumestk/shionari/commit/1e59e49d07d0c2c64623205eb239169dab05028e)。**Windows 待验，发布 NO-GO**。负责人已批准七表 v9 方案，要求全部门槛通过再启用。默认构建保留 v8 和原关窗策略。只有 `phase7qa` 候选可在带标记的合成目录打开 v9，只有 Windows 候选使用托盘。

[Windows 可执行步骤](windows.md) · [开发验证输出](checks.log) · [技术决定](decisions.tsv) · [Schema 与回退](schema-proposal.md) · [旧连接实验](writer.md) · [窗口场景](window.md)

## 当前状态与接口

主控以 `c8005a7` 创建独立集成分支。A、B、C 和独立复核各有一个持久 Codex 会话和独立工作树。首轮分别实现监视器拆分、旧连接实验和模拟控制器。主控确认授权字段和退出握手后接入迁移、Windows 适配和真实服务。逐批检查差异后拣选提交。复核会话和其他未参与实现的会话交叉检查并复验修复。

| 阶段 | 已交付 | 证据与未验边界 |
| --- | --- | --- |
| 7A | [目标](../../../internal/launch/target.go) 与 [Job](../../../internal/launch/recovery.go) 分开观察。只有本次直启且唯一的成员、路径匹配、一个合格窗口才尝试自动绑定。重验使用 PID、创建时间、镜像、机器与启动、登录和会话作用域。 | [候选回归](../../../internal/launch/candidate_test.go)覆盖接手、改目标、暂停和时钟。首个可见的非对话框客户区至少 480×270 是候选筛选条件，无法证明作品已到标题。暂不自动跟随未经登记的子进程。 |
| 7B | [迁移](../../../internal/backup/open.go)要求独占、无占位或开放行、严格结构、可信文件和可恢复 ZIP。[协议](../../../internal/library/authority.go)用 token、epoch、会话、写者和修订号保护认领、写点与结算。 | [写者回归](../../../internal/library/authority_test.go)及[跨进程重开](../../../internal/backup/phase7_candidate_test.go)。旧固定 SQL 隔离已在 SQLite 双连接验证，Windows 文件共享和真实跨版本进程仍待实测。 |
| 7C | [控制器](../../../internal/windowlife/controller.go)串行处理保存、隐藏、唤回、停计与维护，托盘不可确认则保留窗口。隐藏期间仍运行原监视器，空闲时封闭本地启动并退出。 | [桌面适配](../../../internal/windowlife/desktop/host_windows.go)完成交编。模拟 IPC 与控制器通过，托盘、WebView2、系统退出和多进程唤回未实测。 |
| 7D | 已准备带普通窗口的合成入口、x86/x64 夹具、原生必跑项、历史库与真实样本矩阵。 | Windows QA 在独立分支按[固定 SHA](windows.md)执行，开发端不代填验收结果。 |

## 不变量与取舍

- 服务正常每 650 ms 观察一次，每约 5 秒落检查点。时钟异常、过长间隔和缺失身份都不能产生补记。恢复从重验后的新样本开始。窗口暂时消失不会单独终止已确认目标。已确认目标退出后只留助手时保留占位，停止累计。
- 明确退出先等待本实例已受理启动，再在立即事务中按同库当时的 token 集合停止已有任务。重放已提交的请求只处理原集合。保留进程和占位。停计以已确认值为准，允许丢失未提交尾段。没有独立守护进程。
- 原 Job 名丢失时，已登记且身份全部匹配的目标才可能恢复。已知进程还活着时禁止解除。未观察到的后代可能仍存活，缺少退出证据时保留占位、提示人工核实。未知角色可能少计，满足窗口条件的启动器或自绘错误界面可能误计。未验证场景不得宣称支持。
- 拒绝带链接的数据库、SQLite 旁文件及不可信目录，默认构建也有文件检查。测试覆盖静态别名和多个切换时点。未证明可抵挡任意外部进程在文件检查间隙并发替换路径。旧的全库 ZIP 只恢复至升级前，须另存新库保留新增数据。

## 复核与复现

```sh
npm --prefix frontend ci
scripts/verify.sh --release
node scripts/verify-phase7.mjs
node scripts/verify-schema.mjs --phase7
go test -race -count=1 -tags phase7qa ./...
npm --prefix frontend run test:native -- --phase7
```

以上是 macOS 开发机入口，环境见[指南](../../verification.md)。测试仅使用临时合成数据和历史夹具。从 `git archive` 解出的干净目录重跑。Windows 请使用[专用步骤](windows.md)。

- 在 [6874323](https://github.com/yumestk/shionari/commit/6874323) 拒绝旧会话和 token 单独结算后，又复现外部停计或换目标后 Job 立即清空卡住。改为丢弃陈旧尾段，按最新观察释放。半毫秒尾差不再提交相同 uptime，休眠与 UTC 校正需要新可信基点。
- 外观写入持续失败曾挡住退出。保留当前票据的原操作，允许一次跳过保存。仍须停计成功。备份复核在两个合成目录复现硬链接、符号链接和旁文件越库写入，修正后原库、记录与版本未变。
- 独立复核在 `7e85597` 用临时构建同步点，在 DDL 后提交前、提交后放开租约前分别终止子进程。两种 v8 行尾共四组，首次重开依次为 v8、v9。重试后均为 v9，原回退包可恢复。最终源码还内置 ZIP 发布后、开库成功后直接退出重开测试。
- 从干净目录的逻辑路径运行时，Go 与 Node 可能分别使用 `/var` 和 `/private/var`。首次行尾检查因替换未生效而失败。修正子进程 PWD 后，三种实际嵌入的摘要各不相同。Windows 无测试文件的夹具包会发出包级 skip，脚本单独处理并仍拒绝跳过真实场景。
- 临时 Go overlay 分别删去会话比对、停计请求快照、尾段 uptime 下界和跳过保存后的停计调用。四种变体都在[对应行为用例](checks.log)失败。未提交临时探针。

## 已核对的基线

- 开发线为 `a86af2b`、`c78eceb`、`c8005a7`。W1 已含验证体系。
- 从 `a86af2b` 分出的 [发布复验](https://github.com/yumestk/shionari/tree/4de09eb/docs/qa/windows-release-1217)、[合成进程](https://github.com/yumestk/shionari/tree/489da25/docs/qa/windows-lifecycle)、[真实入口](https://github.com/yumestk/shionari/tree/b2327a3/docs/qa/windows-real-1218) 依次相承。[生命周期模型](https://github.com/yumestk/shionari/tree/876c3af/docs/qa/lifecycle-model) 基于 W1。研究线只读。
- 在两份独立的 git archive 副本核对原始事件。在 b2327a3 运行 `python3 -B docs/qa/windows-real-1218/verify.py` 和 `python3 -B spikes/windows-lifecycle/verify.py`。在 876c3af 运行 `python3 -B -m unittest discover -s spikes/lifecycle-model` 和 `python3 -B spikes/lifecycle-model/baseline.py`。后者在合成 v8 SQLite 库复现同一游戏观测 7 秒，写者先结算保留 7 秒，旁观者先到保留 5 秒，助手独存 11 秒时全 Job 入账 18 秒。均未在本轮运行 Windows 游戏。
