# Shionari Release Integration QA 02

**CONDITIONAL PASS** · 2026-12-13 · macOS 26.4 arm64

独立集成分支 `codex/release-integration-qa-02`。开始时从 GitHub 核对 `main` 为 `c5c76e733be8d89fd1c1572c077eeadc56ddc8d5`，两条输入分支分别为 `dbc9132274dd63b340b6eb071ceac76c37d3bc63` 与 `59b4b2a5bf22bff1f4aceac114e02bd699870728`。现有 v0.1 技术基线可进入负责人审阅，Windows x64 原生运行和文件面板仍需按验收清单确认。

[测试矩阵](matrix.md) · [性能对照](performance.md) · [复验输入与时序](reproduce.md)

## 集成

| 输入 | 集成提交 | 复审结果 |
| --- | --- | --- |
| QA 01 统计、并发和事务回归 | `05ce6d1` | 验证固定账本、SQLite 双连接、未来库拒绝与迁移回滚 |
| QA 01 活动指针修复 | `ed8b35c` | 已验证恢复代存在时拒绝静默打开旧库，提交前强退仍走原活动库 |
| QA 01 迟到导入与个人档案刷新 | `bea03a5` | 真实 Wails 重放保留第二份草稿，个人档案作品数自动由 0 变 1 |
| Lab 01 启动状态薄查询 | `c5579a8` | 保留 LEFT JOIN、核实自动会话取值、返回顺序和 Windows 路径校验分支 |
| Lab 01 最近游玩与首页排序 | `2f9fc70` | 单次计算本地日期键，首页 memo 含时区。独立审查在三个时区的 189 组差分下保持完整排序和首页前十顺序 |
| 本轮异步状态修复 | `f9f8c14` | 见下表 |

两个前置分支没有文本冲突。独立 Agent 复核五个输入提交的 13 个文件与相关调用链，随后复核三份补丁文件。此次历史保留五个适用的上游提交及本轮独立修复提交。前置报告与探针可从原分支访问，集成源码树仅纳入产品修复、优化及回归测试。 [QA 01](https://github.com/yumestk/shionari/tree/dbc9132274dd63b340b6eb071ceac76c37d3bc63/docs/qa/release-readiness-01) · [Performance Lab 01](https://github.com/yumestk/shionari/tree/59b4b2a5bf22bff1f4aceac114e02bd699870728/docs/performance-lab-01)

## 本轮确认并修复

| 触发与影响 | 修复及证据 |
| --- | --- |
| 已提交的作品可被早先完成查询的旧库列表从界面移除 | 仅当前列表请求可写入结果，读取期间有作品更新则重读。离开编辑器后返回的导入结果触发一次真实库刷新。 [修复前](evidence/native/stale-before.jsonl) · [修复后](evidence/native/stale-list-after.jsonl) |
| 导入过程中进入首页，作品已入库但首页停在空库 | 导入成功后使已打开的首页更新作品快照。 [修复前](evidence/native/home-before.jsonl) · [修复后](evidence/native/home-refresh-after.jsonl) |
| 首页已有作品时，导入触发的刷新失败缺少反馈 | 保留已有榜单并显示读取失败和重试入口。用同一 Wails 进程在失败后重试并读到新作品。 [红灯](evidence/native/fault-targeted-red.jsonl) · [绿灯](evidence/native/fault-retry-green.jsonl) |

独立审查另指出迟到的关联回包可能将已删除的作品重新放回界面。失活导入现在读取当前库，因此移除了直接合入旧 DTO 的入口。关联服务的该具体时序留待原生定点验证。

## 遗留验收

- Windows x64 实机验证仍待执行。重点为 WebView2 的文件面板、IME 和高 DPI，真实 EXE 路径状态，Windows 32 位游戏、进程树和 Job Object，Precise 时钟与休眠强退恢复，同库租约、占用文件和跨重启恢复。对照 50／500／2,000 档复测性能。 [Windows 验收清单](../../windows-acceptance.md)
- 本轮原生文件面板自动化在图片选择步骤未完成。完整旅程通过真实原生窗口和生产 IPC，文件选择函数在临时构建中直接返回合成文件路径。原生选图和备份面板可查 QA 01 证据。
- 恢复已提交且尚未首启时，如果活动指针随后丢失，单独的 `.pending` 无法与提交前中断区分。物理断电的组合故障仍待验证。
- 同一作品跨实例整表单按最后提交生效。两实例同时导入同一 EXE 路径的重复检测、在线 VNDB 和长时间 WebKit 内存回落仍是开放项。
- 当前 macOS 生产构建通过。链接器提示依赖对象的最低 macOS 版本与链接目标不同，宿主运行证据适用于 macOS 26.4。
