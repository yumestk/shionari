# Shionari Release Readiness QA 01

**CONDITIONAL PASS** · 2026-12-13 · macOS 26.4 ARM64

GitHub main 基线为 `c5c76e733be8d89fd1c1572c077eeadc56ddc8d5`。验收覆盖应用 v0.1.0-dev、SQLite v8 和 ZIP v1。实验分支 `codex/release-readiness-qa-01` 使用独立 worktree。开始时主工作区没有未提交修改，独有日语研究提交 `54852eca285ade829cfc4a482a85d344317ab4e3` 保留。性能正式采样期间以源码分析和用例开发为主，最终回归前核对性能进程。读写实验使用隔离数据库、合成文件或仓库中的 v7 合成归档。

[功能与测试覆盖矩阵](matrix.md) · [Windows 待验收](#windows-待验收) · [异步场景复现步骤](reproduce-ipc.md)

## 已确认缺陷

| 优先级与源码 | 复现和影响 | 修复与证据 |
| --- | --- | --- |
| **P1** · [ActiveDirectory](../../../internal/backup/store.go) | 完整恢复后启动一次，移除活动指针文件，保留有效新代及原库。以前启动成功并静默选中旧库，导致恢复内容和新库变更在界面中消失。两份库仍在磁盘上。 | 检查已有的 .ready 记录，缺指针时阻止打开并提示检查库或回退备份。提交前进程强退仍使用原活动库。 [基线红灯](evidence/pointer-before.log) · [修复后](evidence/pointer-after.log) · [回归用例](../../../internal/backup/store_test.go) |
| **P1** · [ImportView.persist](../../../frontend/src/ImportView.tsx) 与 [Library.imported](../../../frontend/src/Library.tsx) | 保存 A 期间离开，再进游戏库填写 B。A 的旧响应抢走当前视图，销毁 B 的草稿。 | 结果仍更新作品库，发起操作的视图仍挂载时才自动切到详情并显示保存反馈。受控 Wails 复验保留 B，取消 B 后可找到已经提交的 A。 [修复前](evidence/race-before.jsonl) · [修复后](evidence/race-after.jsonl) |
| **P2** · [SaveImport／LinkVNDB](../../../imports.go) | 导入提交前切到个人档案，作品数先读取为 0。导入成功后仍显示 0，直至重新打开或收到其他刷新事件。 | 成功的导入或关联完成时发送已有的 profile:changed。受控 Wails 验证当前个人档案作品数从 0 更新为 1。 [修复前](evidence/profile-before.jsonl) · [修复后](evidence/profile-after.jsonl) |

本轮未发现已确认的 P0。上述缺陷已修复。

## 回归

[全量回归日志摘要](evidence/regression.log) · [双连接用例重复 10 轮](evidence/concurrency-repeat.log)

| 检查 | 结果 |
| --- | --- |
| 主应用 Go 模块 `go test -count=1 ./...` | PASS，含本机 VNDB HTTP fixture、事务、迁移、备份子进程和计时。首轮沙箱禁止绑定本机端口，允许局部使用本机端口后完整重跑通过。 |
| `go test -race -count=1 ./...` | PASS，检测 Go 内存竞态；双连接与独立进程用例另验证 SQLite 和文件租约。 |
| `go vet ./...` 与 Windows 目标 vet | PASS。 |
| 前端测试、`tsc --noEmit`、Vite 生产构建 | PASS，21 项测试，Node 24.22.1，lockfile 的 Vite 8.4.0。 |
| Windows x64 交叉编译 | PASS，GOOS=windows、GOARCH=amd64、CGO_ENABLED=0 与 production 标签，PE32+ GUI x86-64。SHA-256 `154ada208c6f98b130eb6b1ef094af7dac9826b6ca9a32d2656b14255e12a839`。另交叉编译了 backup、launch、library、storage 的测试可执行文件。本次应用产物未附图标资源，留在临时目录。 |
| macOS 生产构建 | PASS，Go 1.27.1。Wails 对象文件的最低 macOS 版本和链接目标存在工具链警告，本轮宿主为 macOS 26.4。 |

主应用是上述全量检查的模块边界。Phase 0 的 Windows Job Object 探针及 Wails spike 是独立历史模块。

## 独立复审

独立 Agent 复核基线、修改和红绿灯。确认 .ready 有发布后首启证据，遗留 .pending 仍可来自提交前中断。固定账本的跨年、闰日、夏令时与最近顺序可由 fixture 独立计算。双连接验证完整事务和删后迟到更新拒绝。受控 Wails 屏障在实际导入调用前，放行后使用真实 Go 服务和 SQLite。新的强退注入点在临时文件创建后、ZIP 内容写入前。独立复审本身未开 GUI 或运行 Windows。

## macOS 原生窗口

**PASS**。使用 macOS 26.4 ARM64 的 Wails production 标签构建，真实 WKWebView 和系统 Open／Save 面板。临时测试入口驱动表单、等待可见结果并采集日志；文件选择与关闭窗口通过 macOS Accessibility 操作，图片和备份仍经真实 IPC 及文件系统保存。初轮键盘驱动未选中封面；随后改用面板的路径字段和 Open／Save 按钮，并核对持久化结果。

1. 从空库新增并编辑混合标题作品，设置启动路径、已通关和收藏，取消一次编辑。用原生对话框添加封面和高清背景。
2. 保存评分 8.3、年月精度的通关日期 2025-08 和无日期的 40 小时。新增 2025-08-06 的手动 2 小时，改为 3 小时，取消一次删除，再确认删除并补回 2 小时。个人档案显示总计 42 小时、1 部已通关及 2025 年 1 个活跃日。 [作品档案](evidence/personal.jpg) · [年度热力图](evidence/profile.jpg)
3. 设定模糊 75% 与动效关闭，使用系统保存面板创建 ZIP。改名后打开恢复预览，先取消，再重新预览并确认完整替换。退出码 0。 [恢复预览](evidence/restore-preview.jpg) · [操作日志](evidence/journey-05.jsonl)
4. 退出后、删除前只读校验活动库、SQLite 完整性与外键。作品 ID、标题、评分、日期、启动路径、两个图片哈希、两种补录与外观值匹配。旧库和回退 ZIP 保留恢复前标题。重开后从界面读取评分、42 小时、图片引用和外观。取消一次删除，再确认删除。UI 作品数为零，SQLite 作品、手动记录和受管图片均为零。四个外部合成文件的 SHA-256 保持一致。 [恢复对账](evidence/db-restored-05.jsonl) · [重启与删除日志](evidence/reopened-05.jsonl) · [删除后对账](evidence/db-deleted-05.jsonl)
5. 用另一个有合成哨兵的 Schema 999 库启动，设置显示打不开数据，退出后版本号和哨兵仍在。另对新库快速切换亮度并操作原生关闭钮，正常退出后 SQLite 为最后的 55%。 [未来库错误日志](evidence/startup-failure.jsonl) · [关窗日志](evidence/close-appearance.jsonl)

本轮原生旅程使用手动记录，计时业务逻辑使用模拟时钟和合成数据库验证，Windows 原生测试仅完成交叉编译。原生保存取消及同名覆盖取消未在本轮重跑，Phase 6B 既有 macOS 证据仍可查。 [Phase 6B 交接](../../development.md#前一轮--phase-6b-备份与恢复)

## 已知限制

- 若首次完成恢复后、首启前再发生指针丢失，只有 .pending 时无法与提交前中断区分。普通提交前后强退均已验证，物理断电未模拟。
- 同一作品跨实例整表单修改以最后成功提交为准。冲突反馈及字段合并需要产品判断。
- 源码复审提出三个未定点复现的时序。旧的全库列表响应可能覆盖较新的作品快照，非当前导入回包可能覆盖随后修改的同作品快照，以及两实例各自通过重复启动路径检查后同时写入。当前结论限于已复现情形。
- 实际时区切换以自动化的时区输入验证。在线 VNDB、完整多窗口交互和其他标为待验证的用例见矩阵。

## Windows 待验收

使用 Windows x64、现有 WebView2 Runtime 和独立 SHIONARI_DATA_DIR，沿用[现有清单](../../windows-acceptance.md)记录宿主版本、用例、实际结果和截图或日志。

1. Phase 4C 原生启动、旧版 32 位样本、Unicode 路径、启动器转交子进程，以及 Job Object、关闭管理器后游戏继续运行和重开后占位恢复。
2. Precise 时钟、实际休眠恢复、强退后已确认时长、跨实例重新认领和最终结算。
3. WebView2 原生选图和取消、保存覆盖、文件被占用、日期控件、快速切页和关闭时外观保存。
4. v7／v8 恢复的文件锁、预检和回退，提交两侧的强退，重开取正确活动代。已验证恢复后指针缺失有明确反馈。
5. 同库多实例正常读写、同时保存或备份、编辑遇到删除、另一实例存在时拒绝维护，以及退出后其余实例继续工作。

## UX 阶段参考

- 编辑页提示切页对未提交草稿的影响，保存已提交时有可回看的反馈。
- 在跨实例编辑中明确最后提交规则，遇到维护占用时给出能从当前页面复试的指引。
- 为备份恢复的选址失败、已提交待重启和需要人工检查的活动指针异常分别设计操作指引。恢复预览当前的会话计数为自动会话，可单独展示按日期手动记录数。

## 提交

| 范围 | 完整 SHA |
| --- | --- |
| 并发、统计与 SQLite 测试 | `0a2fd5bf3d1d4268be0279998beacfabe53b11f1` |
| 活动指针修复与备份回归 | `b1c5ab16d6935c3671f3318ac4e079ad7bd684d8` |
| 导入异步与档案刷新 | `b9546fffa345d5fece9ec736692889b04d627a0d` |

实验分支留待负责人审查。
