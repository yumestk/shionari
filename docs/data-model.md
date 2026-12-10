# Shionari 核心数据模型

Phase 4A 使用同一个 SQLite 文件中的作品表与可选 EXE 配置表。后续表与字段按各自业务闭环迁移。

## 身份与状态

```text
works 1 ───── 0..1 launch_configs
works 1 ───── 0..* play_sessions        v5
play_sessions 1 ── 0..* play_spans      v5
```

- 作品的本地 ID 为 SQLite `INTEGER PRIMARY KEY AUTOINCREMENT`。同库内删除后不会把旧 ID 分配给下一部作品，前端 ID 用字符串表示。VNDB ID 可空、可重复，用于关联外部资料。路径、标题和 VNDB ID 变化时保持本地 ID 与历史。
- 一条记录可以没有启动配置。同一 VNDB 作品可因不同安装而有多条记录，每条独立保存自己的配置和会话。

| 概念 | 取值 | 来源 |
| --- | --- | --- |
| 游玩进度 | 未游玩、游玩中、已通关、已搁置 | 作品上的用户档案字段，有效会话和游玩进度各自维护。 |
| 安装状态 | 已安装、未安装、路径失效。 | 由配置和目标平台检查得出。无配置为未安装。Windows 检查已配置 EXE，报告文件缺失或不可访问的原因。macOS 保留 Windows 路径并提示未检查。 |
| 运行状态 | 未运行、启动中、运行中、跟踪中断（结算中留到 4B） | 由持久化启动占位与 Windows Job 观察推导。游玩进度和收藏与运行状态独立。 |

## Walking Skeleton 的 Schema

以下是已实施的 `001_create_works.sql` 设计。添加只有标题的作品无需创建配置行。v0.1 启动配置只存本地 EXE 路径。

```sql
CREATE TABLE works (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    title             TEXT NOT NULL CHECK (length(trim(title)) > 0 AND instr(title, char(0)) = 0),
    created_at_utc_ms INTEGER NOT NULL CHECK (created_at_utc_ms >= 0)
) STRICT;

CREATE TABLE launch_configs (
    work_id  INTEGER NOT NULL PRIMARY KEY
             REFERENCES works(id) ON DELETE CASCADE,
    exe_path TEXT NOT NULL CHECK (length(trim(exe_path)) > 0 AND instr(exe_path, char(0)) = 0)
) STRICT;
```

- Go 服务先以 Unicode 空白规则校验并修剪标题。空白路径视为缺省，非空路径按输入原样存储，拒绝 NUL。保存路径只表示写入了一条配置。骨架不尝试访问路径，macOS 可录入并回读 Windows 路径。
- 同一次添加用一个事务写作品及可选路径。按 `created_at_utc_ms DESC, id DESC` 稳定列出。标题可重复，未安装作品也不因同名而合并。骨架只需两张表的主键索引。
- 使用 `PRAGMA user_version` 作为 schema 版本。启动时在启用外键的连接上拿到 SQLite 写事务，重新读版本，按编号执行缺失的 SQL，最后在同一事务内推进版本。失败回滚，向用户报告并保留原库。版本较新时停止打开，避免旧版写入。重复打开已迁移版本时跳过已执行迁移。`modernc.org/sqlite` 连接串可用 `_pragma=foreign_keys(1)` 为每次新连接设置外键。 [SQLite 外键](https://www.sqlite.org/foreignkeys.html#fk_enable) · [事务](https://www.sqlite.org/lang_transaction.html) · [SQLite user_version](https://www.sqlite.org/pragma.html#pragma_user_version) · [modernc.org/sqlite v1.56.0](https://pkg.go.dev/modernc.org/sqlite@v1.56.0)

## Phase 2 本地游戏库

迁移 `002_library_details.sql` 增加以下字段。旧记录、ID、自增序列、创建时间和 EXE 路径原样保留。

| 字段 | 约束 |
| --- | --- |
| `synopsis` | 非空 TEXT，默认空字符串。 |
| `progress` | 默认 `unplayed`，仅接受 `unplayed`、`playing`、`completed`、`on_hold`。 |
| `favorite` | 默认 0，只允许 0 或 1，独立于进度。 |
| `cover_ref` | 可空、非空时唯一，为应用管理的 `covers/<随机 ID>-<SHA-256>.<格式>` 相对引用。 |

封面接收实际可解码的 JPEG、PNG、WebP，最多 10 MiB、每边 4096 像素且总像素最多 1200 万。应用读取选中的文件，将原字节写入受管目录的临时文件、同步并移动到新文件，再提交 SQLite 引用。相同数据目录并发写入和清理都通过 SQLite 写事务串行化。写入失败时保留旧引用，替换、移除和删除提交后只清理已无引用的受管副本。提交报错时在新事务检查新副本是否被引用，再决定清理。启动时重试清理符合命名约束的孤立副本和临时文件。缺失或内容哈希不符时显示占位。游戏、存档和源图片不参与清理。

## Phase 3 VNDB 元数据与导入

`003_vndb_metadata.sql` 仅在 `works` 增加以下字段。Phase 2 的 ID、创建时间、启动路径、进度、收藏、封面引用和原文件保持原样。

| 新字段 | 约束 |
| --- | --- |
| `vndb_id` | 可空 TEXT，保存形如 `v4` 的标识，允许多条本地记录使用同一 ID。 |
| `vndb_original_title` | TEXT，未提供时为空。 |
| `vndb_aliases`、`vndb_developers` | JSON 字符串数组，空列表以 `[]` 表示。 |
| `vndb_released` | TEXT，可为 `YYYY`、`YYYY-MM`、`YYYY-MM-DD`、`TBA` 或空。 |

导入时将确认过的元数据、可编辑标题与简介、可选启动配置一起提交。关联已有作品只更新元数据和明确选择的文本。启动路径和个人字段不参与关联写入。Windows 优先用文件身份比较，经路径分隔符、绝对路径形式及不区分大小写的文本比较后仍只给出重复提示。macOS 对 Windows 路径仅比较原文本。相同标题或 VNDB ID 不作为重复依据。

封面下载发生在资料保存之后。下载、解码或封面事务失败时返回已保存的作品及部分成功提示。封面事务比较下载开始时的元数据与封面引用，减少覆盖并发修改的可能。文件的同步、引用切换、提交失败后的清理沿用 Phase 2 路径。没有保存动作的候选不会创建记录或受管封面。

## Phase 4A 启动占位

`004_launches.sql` 新增 `launches`，每个作品最多一条占位。字段为作品 ID、随机 Job token、阶段、发起管理器与初始游戏进程各自的 PID 与创建 FILETIME。既有作品、路径、VNDB 资料和封面维持原样。未启动的作品没有占位。占位的外键禁止删除作品，业务事务检查同一占位以拦截路径变更。占位可跨同一 Windows 主机上的应用进程访问，共用同一个 SQLite 数据目录。

持久化阶段为 `starting`（已占位）、`assigned`（已加入 Job 且身份已提交）、`running`（恢复线程已确认）或 `blocked`（启动/补偿结果不确定）。Go 结合原 Job 查询和身份产生前端运行状态。成功确认无活动成员后删除占位。原 Job 不可访问时保留「跟踪中断」。4A.1 在用户确认且通过当前占位与进程复核时允许人工解除，使用现有 v4 表。人工解除与 Job 零成员分别返回不同原因，前者没有正常退出证据。计时数据由 v5 的会话与段表维护。 [启动与进程归属](application-architecture.md#phase-4a-本地启动与进程归属)

## MVP 数据演进

| 表 | 建议字段与约束 |
| --- | --- |
| `works` | 保留首个闭环字段，个人评分和感想延期，现阶段保留现有作品字段。 |
| `launch_configs` | v0.1 沿用 `work_id` 主键与外键及 `exe_path`。工作目录默认取 EXE 所在目录。 |
| `play_sessions` | v5 新增，包含随机稳定文本 ID、作品外键、启动 token、所有者 PID／FILETIME、UTC 开始／最近确认／关闭时间、结束原因和检查点版本。按作品和开始时间索引查询历史。部分唯一索引保证每作品最多一个开放会话。一个 token 可对应多次会话。 |
| `play_spans` | `session_id TEXT` 外键、`sequence INTEGER`、`start_utc_ms INTEGER`、`credited_ms INTEGER`，`(session_id, sequence)` 为主键，仅持久化有正时长的段。连续观测按相同 sequence 更新绝对毫秒值，间断后另开 sequence。作品删除时级联删除会话和时间段。 |

EXE 原始路径用于展示和直接启动。路径比较值仅服务重复提示，除作品内唯一配置外没有全库路径唯一约束。[SQLite 唯一部分索引](https://www.sqlite.org/partialindex.html#unique_partial_indexes)

Windows 启动前先锁定本次作品，防止并发请求在写开放会话之前重复启动。只对可确认归属的进程进行补偿或跟踪，恢复遇到仍活跃的候选时利用可信进程身份避免重复启动。

## 时长与日期统计

- 用 UTC Unix 毫秒记录事件时间和每个有效时间段的起点。会话起止或封账时间用于展示与审计，累计时长以已确认的 `credited_ms` 为准。运行中的单调时钟用于累计当前连续段的增量。已知休眠、观测失联或时钟跳变时，从最后可信检查点断开，重新确认后开新段，间隔不自动补计。
- 检查点在一个事务内用预期版本写入段内的绝对已确认时长及最近确认时间。正常退出补齐最后一个可确认增量，重复结算通过开放条件保持已提交结果。异常重开以最近已提交的段与确认时间收尾，标注中断。启动占位删除的同一事务先结算该 token 的开放会话，触发器阻止遗漏。结束原因包括 `job_empty`、`manager_closed`、`interrupted` 和 `user_confirmed`。
- 作品累计时长由已结算会话的段求和，最近游玩按已结算且含有效时长的会话排列。热力图对当前选定本地时区的自然日累计，每段视为半开区间 `[start_utc_ms, start_utc_ms + credited_ms)`，按当地午夜切开。日界线使用该时区的日期规则计算，夏令时切换不能用固定 24 小时近似。跨年按首尾自然年边界取交集。按毫秒累计、展示时再取整。
- 例子按同一时区计算。23:58 开始可信计时 5 分钟，前一日 2 分钟，后一日 3 分钟。若只在午夜前成功提交 1 分钟，崩溃后只计这一分钟。时区变更后按当前显示时区重算自然日，保留 UTC 原记录。详情使用宿主本地时区显示。

## Phase 5C 自定义高清背景

迁移 v6 为 `works` 添加可空 `background_ref`，v5 作品、已有封面和游玩记录保留。背景与封面共享 `covers/` 受管文件目录和同一相对引用格式，各自占用独立的列。替换时先校验与写入副本，再以 SQLite 事务更新引用。更新失败时保留旧引用并回收未被引用的新文件。移除和删除只回收两列均无引用的受管图片。资源请求同时核对数据库引用、文件名和内容摘要。

首次游玩取最早有效时间段的起始时间。详情最近游玩取有正有效时长会话的最近确认时间，已结算累计与当前会话时长分别显示。首页和游戏库最近游玩排序沿用既有已结算口径。

## Phase 5D 个人档案

`GetProfile` 在同一个 SQLite 只读事务中读取当前作品数、已通关数和已结算历史，沿用 v6 表结构。全历史累计把符合条件的 `play_spans.credited_ms` 相加。最近五条取含有效段的已结算会话，按最后确认时间倒序，同时间按会话插入顺序倒序。作品日期显示最后确认时间。开放会话在结算后进入统计，异常中断会话保留此前已持久化的有效段。

WebView 每次查询传入当前本地时区，Go 使用 IANA 规则沿时区转换点及自然日边界切分 UTC 半开区间。年度查询仅显示落在该当地年度的交集，按毫秒聚合到日期和作品。年度活跃天数为有正时长的自然日数。可选年份来自当地日期上的有效时长，另加入当前年。时区重算使用同一份 UTC 段，遇到缩短、延长或跳过的自然日仍按实际日期分配。多作品同时运行时各计入自己的有效时长，档案显示的是累计作品游玩时长。

本进程成功提交结算或修改档案后通过 Wails 事件刷新。重新进入档案、切换年份或窗口重新取得焦点时重新查询。页面留在前台时只定期检查本地日期和时区，变化后才重查。查询结果仅在内存中展示。

## 删除、封面与备份

- 删除作品前明确提示关联的会话和时长一并删除，运行或结算期间先阻止删除。确认后在一个事务内删除作品、配置、会话及段，关联通过外键级联。若要保留历史，先确认归档与删除的产品语义再实施。始终保持用户原始游戏和存档原位。
- VNDB 封面与本地源图都沿用受管文件和数据库引用约束。
- Phase 6B 手动备份保存一致的 SQLite v7 快照、受管封面与高清背景和 ZIP 清单。完整恢复切换数据根下的活动库代，原库与回退 ZIP 保留。游戏、存档、孤儿资源以及 SQLite 运行时文件不入包。启动路径与已结算的游玩历史原样保存，启动占位和开放会话会阻止维护。[格式与恢复协议](backup-restore.md)

## Phase 6A 应用外观偏好

v7 通过 `007_appearance.sql` 增加 `appearance_preferences`，以固定键 `id = 1` 保存一行。外观偏好属于应用级数据，独立于作品、启动及游玩表。与作品共用 SQLite 可让后续的数据库快照覆盖外观设置，避免单独协调配置文件。

- 无偏好行时读取默认值 50% 模糊、70% 亮度、跟随系统。旧库迁移同样使用该读时默认值。
- 模糊与亮度使用 5% 整数档位。模糊范围为 0–100%，亮度为 20–100%。动效取 `system`、`on` 或 `off`。
- IPC 缺少字段或提交无效值时拒绝更新，SQLite 的严格表与约束提供同样的写入校验。读到异常字段时仅该字段采用默认值。数据库读写错误返回给界面。
- 每次保存以一条原子 UPSERT 写入完整偏好。恢复默认执行同一保存路径，相当于把默认值写入外观行。已确认的偏好随数据库快照备份。Phase 6B 沿用 Schema v7。
