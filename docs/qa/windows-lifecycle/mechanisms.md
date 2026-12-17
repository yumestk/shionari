# 现状、Windows 依据与接入边界

本页是研究建议。[ADR 0001](../../adr/0001-desktop-stack.md)、[应用架构 Phase 4A 至 4B](../../application-architecture.md)和生产实现保持原状。

## 证据链

| 问题 | 生产入口与可依赖的证据 | 限制 |
| --- | --- | --- |
| 关窗为何会停 | [main.go](../../../main.go#L80) 的 ShouldQuit 和 WindowClosing 经过同一许可判断，Run 返回后 Close 释放监视器。[closePlay](../../../internal/launch/play.go#L181) 在关闭时重查，成功时提交仍可确认的时长 | [设置关闭握手](../../../settings.go#L76)可能请求[前端刷写](../../../frontend/src/Settings.tsx#L49)。FinishAppearanceClose 置允许标志并再次关闭。照搬到隐藏会让许可留到下一次。隐藏后计时持续的前提是整个 Go 服务、数据租约和时钟仍然活着 |
| 哪些进程属于启动 | [挂起创建](../../../internal/launch/platform_windows.go#L158)在恢复前关联本次 Job，保存 PID 与创建时间。[核验](../../../internal/launch/platform_windows.go#L119)仅针对尚存根确认 Job 关系，再查活动数。[launches](../../../internal/storage/migrations/004_launches.sql)只记管理器和根 | [Windows Job](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects)一般覆盖 CreateProcess 子代。代理、已有单实例、允许脱离的链路没有普遍保证。活动数无法给出游戏角色。根已退出时继续观察后代是应保留的行为 |
| 可以重开吗 | [OpenJobObjectW](https://learn.microsoft.com/en-us/windows/win32/api/jobapi2/nf-jobapi2-openjobobjectw)按名取得既有对象。[现有命名重开测试](../../../internal/launch/platform_windows_test.go#L328)在关闭第一个句柄前已经取得第二个 | [对象销毁条件](https://learn.microsoft.com/en-us/windows/win32/api/jobapi2/nf-jobapi2-createjobobjectw)与名称仍可打开是两个命题。本机构造的最后句柄关闭组返回 2。别用同名创建替代恢复，也别把权限错误或缺名当作零成员 |
| 哪些证据可续用 | [openIdentity](../../../internal/launch/platform_windows.go#L81)打开进程，按[创建 FILETIME](https://learn.microsoft.com/en-us/windows/win32/api/processthreadsapi/nf-processthreadsapi-getprocesstimes)复核，在同一句柄上[检查存活](https://learn.microsoft.com/en-us/windows/win32/api/synchapi/nf-synchapi-waitforsingleobject)。实验再校验镜像路径 | [PID 有复用边界](https://learn.microsoft.com/en-us/windows/win32/procthread/process-handles-and-identifiers)。文件路径、父 PID、同名窗口都不单独确权。原型限同一台机器、同一用户和同次系统启动。PID 与时间本身没有跨系统启动或时钟回拨下的全局唯一保证 |
| 谁能计时 | [watch 与 Statuses](../../../internal/launch/service.go#L163)都经过 refresh。现行 [checkLaunch](../../../internal/launch/recovery.go#L33) 把 running 且有成员映射为 Running，直接送入计时。[SyncPlay](../../../internal/library/play.go#L74)在事务内复查占位、原所有人和新起点。[唯一索引](../../../internal/storage/migrations/005_play_sessions.sql#L14)限制开放会话 | [观察、认领、关闭](../../../internal/launch/play.go#L104)均需执行相同资格判断。只改定时器会让界面查询、第二实例或退出路径按旧规则续记。占位释放依赖[事务内重查](../../../internal/library/launch.go#L168)，代结算只能使用已提交证据 |
| 何时可以计一段 | [play.go](../../../internal/launch/play.go#L49)比较 uptime、awake 和 UTC，连续采样最大间隔 2 秒，睡眠偏差 5 ms，墙钟偏差 150 ms，约每 5 秒按版本写绝对量。[无偏时钟](https://learn.microsoft.com/en-us/windows/win32/api/realtimeapiset/nf-realtimeapiset-queryunbiasedinterrupttimeprecise)扣除睡眠 | 5 秒是写入目标周期。调度卡顿、I/O 错误、异常断电不能保证严格损失上限。进程寿命、作业 CPU 时长和窗口寿命都不能替代这段证据 |

## 推荐接入顺序

1. **分开窗口请求与退出意图。** 先检查维护、外观保存与退出原因。活跃跟踪期间 WM_CLOSE 取消关闭、隐藏、保留同一 Go 服务，提供可发现的恢复和明确退出入口。无活动时按产品决定退出或驻留。每轮外观提交消耗一次许可，防止旧回调误触退出。退出意图优先于隐藏，两次关闭和重入只收尾一次。备份忙保持既有保护，[恢复后要求重启](../../../maintenance.go#L235)不得退回隐藏。区分 [WM_CLOSE](https://learn.microsoft.com/en-us/windows/win32/winmsg/wm-close) 和系统 [WM_QUERYENDSESSION](https://learn.microsoft.com/en-us/windows/win32/shutdown/wm-queryendsession)、[WM_ENDSESSION](https://learn.microsoft.com/en-us/windows/win32/shutdown/wm-endsession)，不要阻塞注销或借隐藏延命。系统终止时只依赖已提交记录。
2. **独立表达占位与计时资格。** 保留启动阶段、原 Job、活动数、可信零、不可查等事实。另记指定目标的来源、是否仍可验证、是否允许本次计时。可出现“启动仍占用，计时暂停”。已确认进程暂时无窗口仍采样。更换目标、出现歧义或失去可用时钟时先关旧段，新目标从新采样开始。多个合格进程至多一份时间。助手独存不能导致时长增长，也不能伪装成 Job 已空。目标确认失败时展示暂停原因，允许重新确认。严格模式有漏计成本，不能把当前所有未配置的作品静默切为零。
3. **先在原监视器内完成一次采样与结算。** 复用现有服务锁、SQLite 写权与绝对检查点。把资格判据用于刷新、抢占前事务内重查、每次 advance、明确退出和备用实例接手。正常路径让计时者的最后可信点与零成员释放同一事务提交。跨实例可考虑对确认存活的写入者给一次有界收尾机会，超时或身份不确定只按已有记录处理，绝不抢写或无限等待。旧版本观察者仍可能提前结算，需要版本共存门禁和双实例回归。实验中的 interrupted 是复用保守接口，产品应区分目标结束、证据不明、暂停和管理器退出，保留真实历史原因。
4. **只恢复能重验的具体实例。** 对明确标注的直启目标先用现有根字段。对启动器派生目标，用 [Job 成员快照](https://learn.microsoft.com/en-us/windows/win32/api/winnt/ns-winnt-jobobject_basic_process_id_list)定位候选，处理数组不足、列表变动和嵌套，打开实际进程再以 [IsProcessInJob](https://learn.microsoft.com/en-us/windows/win32/api/jobapi/nf-jobapi-isprocessinjob) 对原 Job 复核。枚举失败或候选消失不推断退出。完成端口可触发复查，[多数通知没有送达保证](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects)。[窗口可见性](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-iswindowvisible)只宜展示候选。
5. **把恢复证据绑定到本次启动。** 角色确认来源、work、数据库代次、token、策略版本、进程创建时间和 PID 应在一次写事务内核验并关联，按用户、会话和可靠的同次系统启动证据限制作用域。没有可靠启动边界则不自动认领。已有路径只校验一致性。配置变化、备份恢复、旧确认、不可查询、身份冲突一律保守。备份不能把瞬态身份当作可恢复凭证。原 Job 缺名而有有效目标时只能按该目标续计，仍须保留占位。人工解除须把目标版本纳入恢复摘要，重查发现目标仍在或不可验证时拒绝。沿用 starting、assigned、blocked、缺根重启要求和既有删除、路径、备份、恢复限制。
6. **按需求再评估跨进程持柄。** 若要保留崩溃后才产生的成员，需在故障前就有独立存活的查询者。优先评估仅持最小查询权的同用户进程，不写账本。要求握手完成点、同用户及会话限制、显式退出联动、超时回收与空 Job 释放，处理双重崩溃、升级及重启。它仍需独立角色信息。没有证明需要持续采样时，不引入第二个写账进程。不得用关闭 Job 杀死游戏。

## 进入正式实现后的否决条件

- 对照既有原生 x86、启动器先退、同名不同作品、窗口更替、身份冲突、写失败、双实例交接、时钟断段和人工解锁。任何新增重复结算、计入间隙、助手独存增长、合格目标存活却提前释放、无证据认领、误杀进程或丢掉已提交时长均否决。
- 在正式前端连续两次修改外观后关窗、恢复、再关窗，检查维护互斥、恢复重启、托盘可达性、二次启动和主动退出。明确退出若定义为全局停计，须持久化本次启动的停止意图并使各实例遵守，不能靠关闭本地写入者表达。
- 还要用授权样本验证直启、汉化启动器、辅助常驻、外部代理、角色切换、极短启动和后台无窗形态。加测锁屏或休眠、系统注销、身份拒绝、用户误选和多实例版本差异。本研究不声明这些路径已验证。
