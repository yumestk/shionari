# Shionari v0.1 合并前验证

2026-12-17。建议将 `codex/verification-harness-01` 合入远端 `main`。直接合入 `a86af2b` 会保留一个可复现的空白页问题。当前证据支持开发主线集成，Windows 发布验收仍待完成。

[执行指南](../../verification.md) · [复验输出摘录](checks.log) · [决策记录](decisions.tsv) · [集成 QA](../release-integration-02/README.md)

## 基线和完成条件

`origin/main` 为 `c5c76e7`。[QA 01](https://github.com/yumestk/shionari/tree/dbc9132274dd63b340b6eb071ceac76c37d3bc63/docs/qa/release-readiness-01) 的事务、活动指针和异步修复以及 [Lab 01](https://github.com/yumestk/shionari/tree/59b4b2a5bf22bff1f4aceac114e02bd699870728/docs/performance-lab-01) 的启动查询和排序优化已进入 `a86af2b`。本分支从该提交派生。产品修改止于 `cc2061c`，完整验证代码为 `e246423d64724fcbff26ad5973257055ff64d1bb`。未改数据库版本、归档格式、Go 服务、生成绑定或样式。

1. 先盘点当前源码能自动拒绝的错误。历史实验仅作线索。
2. 在隔离目录里用旧版或定向故障让新检查失败。确认失败来自目标断言。
3. 在修复版保留最新可见数据、编辑草稿和返回路径。历史库首开和重开必须保留个人记录与图片。
4. 从干净归档运行全部检查。独立验证者另行复建，并用旧代码挑战结论。原生与替身分别记录。

## 集成分支的新增阻塞项已修复

在窗口 A 挂起新作品的导入。切到首页，打开原有作品 X。模拟窗口 B 已删除 X，再允许导入成功。旧实现按正确的最新列表刷新，但视图仍按 X 的 ID 查找。详情不再渲染，编辑表单和关联页失去返回入口，来回切换导航也无法恢复。

[Library](../../../frontend/src/Library.tsx) 的编辑状态现在持有进入时的作品。当前列表缺少目标时，三个视图都有移除提示和返回入口。编辑器保留未提交的输入，[WorkForm](../../../frontend/src/WorkForm.tsx) 禁用写入。返回游戏库会重读列表，已删除的作品不会被编辑快照重新加入。只有编辑页保留这份快照。此修复未引入跨实例实时同步或合并编辑功能。

## 验证能力审查

| 业务行为 | 集成基线已有的可执行约束 | 本轮处置与证据边界 |
| --- | --- | --- |
| 作品事务和导入 | [双连接与固定账本](../../../internal/library/release_qa_test.go)、[导入及关联](../../../imports_test.go)、[迁移](../../../internal/storage/storage_test.go)覆盖事务、失败回滚、重复提示、封面下载失败和重开 | 保留这些检查。新增实际 Wails 导入及档案刷新。在线 VNDB、同时导入同一路径的去重仍未验 |
| 备份、恢复和租约 | [Store](../../../internal/backup/store_test.go) 覆盖强退、损坏代、缺活动指针、ZIP 失败。[维护](../../../maintenance_test.go) 验证排空与拒写 | 不重复写归档用例。[历史目录测试](../../../internal/library/legacy_directory_test.go) 从已提交的两个目录 ZIP 解出原库，直接调用 storage.Open 和 CleanCovers 两次，独立核对作品、自动时长、评分空值与零分、年月、历史累计、补录和两张图片的 HTTP 状态及 SHA-256 |
| 进程和统计 | [启动及计时](../../../internal/launch/play_test.go)、[日历](../../../internal/library/profile_test.go)、[启动投影](../../../internal/library/library_test.go) 覆盖采样、归属、结算、日期拆分和投影一致性 | 保留。新增跨年 UTC 时刻在上海与纽约的手动日期排序对照。Windows 的 Job、Precise 时钟和文件占用依赖实机 |
| 前端类型和状态 | Node 用例覆盖纯函数、旧请求取消、外观写入、恢复确认和键盘日期计算。原 tsconfig 只检查 src 和 bindings，旧测试中 WorkSummary、Status 已缺字段 | [测试类型检查](../../../frontend/tsconfig.tests.json) 与 npm test 同步运行。移除生产配置对隐式 any 的豁免。用生成类型约束共享样本 |
| 跨页面行为 | QA 曾临时修改绑定并操作原生窗口，仓库未提供日常可执行的时序检查 | [Chrome 场景](../../../frontend/tests/ui/catalog.spec.ts) 驱动实际 React 主入口和 CSS。用[合成 IPC](../../../frontend/tests/ui/native.ts) 控制读写顺序。覆盖草稿、两类列表竞态、空首页、失败保榜和重试、键盘焦点、档案、三处删除。模拟删除不能证明两进程的真实 IPC 时序 |
| 桌面集成 | 先前依赖一次性 Wails 实验和界面记录 | [运行器](../../../frontend/tests/run-native.ts) 向临时构建注入[验收入口](../../../frontend/tests/native.ts)。实际 WebKit 打开个人档案，调用生产 SaveImport，等待 profile:changed 和作品总数从 0 到 1。随后设置收藏并关闭，重开见同名首页标题并读回收藏后清除。每次退出用只读 SQLite 对照唯一记录与收藏位。正常构建不载入探针 |
| UX 和性能 | [历史功能矩阵](../release-integration-02/matrix.md) 和[性能复测](../release-integration-02/performance.md) | 语义和焦点已有部分自动化。布局、文字可读性、文件面板、IME、高 DPI、长期内存和大库性能仍需专项验收。本轮未设未经校准的性能阈值 |

## 反例和复验

每项在一次性副本中执行。保留本轮测试与依赖，只换表中的源码。旧代码必须能启动并在指定行为上失败。构建失败不计入反例。

| 对照 | 观察到的失败 |
| --- | --- |
| `c5c76e7` 的 frontend/src | A 返回后找不到第二份草稿的输入框 |
| `2f9fc70` 的 frontend/src | 旧列表覆盖、空首页不更新、刷新失败缺少提示分别被捕获 |
| `a86af2b` 的 frontend/src | 详情、编辑、关联在并发删除时均缺少可恢复状态。独立验证者也从页面快照确认空白或只剩标题 |
| 移除 Library 的旧请求返回判断 | 放行旧列表后无法找到新作品 |
| 单独取消 listRevision 不一致时重读 | 第一版八个场景全过。独立验证者补充了旧列表覆盖新版详情的反例，第九项捕获该错误 |
| 将本地日期键换成 UTC 日期，搜索误含简介 | 上海跨年顺序和仅按标题搜索的断言分别失败 |
| 从 imports.go 移除 `defer app.profileChanged()` | 原生进程未完成事件确认，20 秒超时，运行器非零退出。恢复后两次启动均成功 |
| 清理时只查询 cover_ref，忽略 background_ref | 两个历史目录的背景图请求均为 404 |
| 迁移 008 将 personal_rating 默认设为 0 | v7 的未评分断言失败，已迁移 v8 仍通过 |
| 启动投影改成 INNER JOIN | 既有 TestLaunchWorksMatchesListProjection 检出缺失无路径作品 |
| 恢复 `c5c76e7` 的 internal/backup/store.go | 独立审查确认既有 TestMissingPointerAfterVerifiedRestoreDoesNotOpenOldLibrary 检出错误选择旧库 |

从仓库根目录可重放最关键的一组。保留临时目录以便检查失败 trace。第一个测试命令应成功，最后一个应报告三个失败。

```sh
case_dir="$(mktemp -d)"
git archive e246423 | tar -x -C "$case_dir"
(cd "$case_dir" && npm --prefix frontend ci)
(cd "$case_dir" && npm --prefix frontend run test:ui -- -g 'concurrent removal')
git archive a86af2b frontend/src | tar -x -C "$case_dir"
(cd "$case_dir" && npm --prefix frontend run test:ui -- -g 'concurrent removal')
```

## 合并与发布

独立审查、实现和复验分别使用隔离副本。独立验证者对 `8991a0f` 重跑日常入口，复现三处删除问题并验证第九个场景。主控对只追加该测试的 `e246423` 从干净归档重跑完整入口。未启用自动化服务或新增托管 CI。当前检查由本地命令触发，不会在远端强制拦截合并。工具链仍提示部分对象的最低 macOS 版本高于链接目标，宿主结果限 macOS 26.4 arm64。

合并目标为远端 `main` 的 `c5c76e7`。它是候选祖先。本地 main 有独立提交，保持不变。若远端推进，重新检查差异和合并后的验证结果。正式发布前按 [Windows 清单](../../windows-acceptance.md) 验收 WebView2、启动路径、进程树、休眠、崩溃恢复、租约与备份恢复。此前 [Phase 4C](../../validation.md) 未完成。恢复提交后首次启动前丢失指针与仅余 pending 的复合故障仍沿用[集成 QA 的边界](../release-integration-02/README.md)。

## 工作原则与审查边界

Separate Before Serializing Shared State 用于隔离 worktree、临时库与验收产物。Foundational Thinking 和 Model the Domain 用于让编辑状态持有原值。Type System Discipline 将生成类型约束扩展至测试。Fix Root Causes 将修复放在选中项失效处。Laziness Protocol 复用了已有启动投影和崩溃恢复测试。Build the Lever 与 Encode Lessons in Structure 将临时验收改成可运行入口。Test Behavior, Not Implementation 对照可见内容与持久化结果。Sequence Work into Verifiable Units 和 Prove It Works 分别落实为分段验证、反例及干净复建。

独立审查使用当前宿主提供的 GPT Agent。未能调用跨厂商模型和 Cursor 专用 deslop、comment-sicko 工具，改用独立代码审查、类型检查和 diff 检查。审查发现的简介样本、档案计数误匹配及重读缺口均已修正。
