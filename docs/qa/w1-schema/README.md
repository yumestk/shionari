# W1 · 历史数据库的跨构建备份与恢复

目标是让已有的 v7、v8 库在迁移文件行尾不同的构建之间仍可备份、预检、恢复、重启和回退，同时拒绝真正的结构变化。**开发端通过，待 Windows 实机复验。发布维持 NO-GO。** 本次不处理 W2、W3。

- 开发基线为 `codex/verification-harness-01` 的 `c78eceb307d609d0a90638af2932f0be1c88a524`。待验版本为 `codex/w1-schema-compat` 的 `4b12ff5a671d42390d723f41f5051dfa3f8fa959`。
- [Windows 原始记录及脚本](https://github.com/yumestk/shionari/tree/4de09eb0b95abedd1c939f3be99510debee60245/docs/qa/windows-release-1217) 来自 `codex/windows-release-qa-1217`。核对了 `schema.log`、`go-windows.log`、`go-lf-backup.log`、`legacy.jsonl` 和 `cross.jsonl`。原始记录保留在验收分支。
- [本轮输出摘录](checks.log) · [决策与实验顺序](decisions.tsv) · [验证入口](../../../scripts/verify-schema.mjs)

## Windows 复验

在仓库根目录使用 PowerShell、Go 1.26+ 和 Node 24。以下步骤无需安装前端依赖。用新的独立工作树，不复用已有的产品目录或 EXE。

```powershell
$sha = '4b12ff5a671d42390d723f41f5051dfa3f8fa959'
$tree = Join-Path $env:TEMP ("shionari-w1-" + [guid]::NewGuid())
git fetch origin codex/w1-schema-compat
if ($LASTEXITCODE) { throw 'fetch failed' }
git worktree add --detach $tree $sha
if ($LASTEXITCODE) { throw 'checkout failed' }
Set-Location $tree
if ((git rev-parse HEAD) -ne $sha) { throw 'wrong revision' }
git ls-files --eol internal/storage/migrations
node scripts/verify-schema.mjs
if ($LASTEXITCODE) { throw 'W1 matrix failed' }
go test -count=1 -v ./internal/backup ./internal/storage
if ($LASTEXITCODE) { throw 'backup or storage failed' }
```

1. 要求 `lf`、`crlf`、`mixed` 三个不同摘要均为 PASS，两个包通过。原版 v7 的 `forced-exit-after-commit-from-v7` 必须到达提交点并通过。四个来源各自的 import、create、rollback 均须执行。改 CHECK、改同名索引、额外触发器、未来版本必须在安装前拒绝。字符串和标识符中的行尾差异必须判为不同。
2. 按[Windows 原复验步骤的第 1、2 节](https://github.com/yumestk/shionari/blob/4de09eb0b95abedd1c939f3be99510debee60245/docs/qa/windows-release-1217/reproduce.md) 从上述固定提交构建两份 EXE。仅在临时副本转换迁移 SQL 行尾。用进程级 `SHIONARI_DATA_DIR` 和隔离的 `APPDATA`，每次使用新解压的[历史目录](../release-integration-02/evidence/fixtures)副本。LF 与 CRLF 构建均应能从 v7 升级、打开 v8、重启、创建外部 ZIP 并重新导入。原版 `internal/backup/testdata/phase6b-v7.zip` 也应能预检及恢复。
3. 重点复验曾出现的“预检成功、确认失败”。在 LF 历史库上用 CRLF 构建恢复该构建新建的可区分 ZIP，反向再做一次。确认后须生成回退包，换另一构建首次重启应看到新库。再从回退包恢复并重启，核对旧库作品、图片、评分、日期和时长。记录活动指针及原件、输入 ZIP 和回退包使用前后的 SHA-256。原件不变，只有工作副本按正常流程迁移。用只读 SQLite 核对行、完整性和外键。
4. 记录 SHA、构建行尾、系统与 WebView2 版本、实际结果及失败日志。任一方向出现合法库被拒、数据漂移、非法结构通过、缺测或跳过，都不能关闭 W1。Windows 端按协作规范更新验收记录。

## 如何定位

开发基线上复跑 Windows 的 `schema_eol.py`，只将脚本的仓库根指向待测工作树。脚本从 HEAD 归档后在临时目录实际改写 SQL。LF 四组通过。CRLF 下原版 v7 在预检即被拒，子进程没有到达提交后退出点。同构建 v8 往返仍通过。候选提交两组均通过。单独的验证者也在物理 CRLF 副本复现旧错误、验证修复，并确认被改过的字面量和额外视图被拒。

[迁移加载](../../../internal/storage/storage.go)嵌入检出的 SQL 字节。SQLite 将部分换行保留在 `sqlite_schema.sql`，后续 ALTER 可将两种行尾写入同一对象。独立用 SQLite 在内存执行迁移，再对照历史目录。v7 的 13 个非空定义中有 7 个、v8 的 16 个中有 8 个随 LF/CRLF 改变。诊断时仅去掉 CRLF 中的 CR 后差异归零。交替迁移时两个版本的 works 都含两种行尾。

[MatchesSchema](../../../internal/storage/schema.go)按声明版本建内存参考库，旧实现逐字节对比对象类型、名称、所属表和 SQL。[databaseCatalog](../../../internal/backup/catalog.go)在读取业务表前调用它。[备份与恢复](../../../internal/backup/store.go)创建时校验快照，预检时校验解包库并在需要时迁移副本再校验。确认恢复还要验证待安装库并为当前库创建回退快照。因此即使待安装库通过预检，当前库仍可能在创建回退包时被拒。提交后首启也要验证新代。

| 方案 | 可证伪的观察与取舍 |
| --- | --- |
| 只统一以后检出的行尾 | 旧实现用 LF 构建仍拒绝已存在的 CRLF 库。混合历史也无法靠单一检出方式消除。 |
| 对 SQL 全局替换 CRLF | SQLite 实际插入的默认字符串、实际列名可以不同。全局替换误判相同。 |
| 只比较对象身份 | 同名 CHECK 放宽或索引排序改变的 ZIP 会通过。 |
| 仅在可信定义允许的位置比较 LF 与 CRLF | 保留对象集合、顺序、类型、名称、所属表和其他字节的精确比较。只在普通 SQL 和注释中允许这对行尾互换。 |

生产改动只在比较函数。以可信迁移的 SQL 为扫描依据，识别单引号、双引号、反引号、方括号与注释，成对引号保持后续内容仍在引号内。裸 CR、多余换行和空格仍有区别。没有改写 SQL、数据库、ZIP、Git 配置或版本号。不尝试判定任意 SQL 的语义等价性。

## 可复现的红绿对照

在独立的旧提交 `246f362b645468e4c06426ac2627adfddcc9e97c` 运行下列命令。此提交已加入历史样本和测试，生产代码仍是开发基线。在候选提交重复同一命令。

```sh
go test -count=1 -v ./internal/backup -run '^TestHistoricalSchemaLineEndings$'
```

| 迁移输入 | 旧实现通过的历史操作 | 修复后通过的历史操作 |
| --- | --- | --- |
| LF | 6/12，仅 LF 来源 | 12/12 |
| CRLF | 6/12，仅 CRLF 来源 | 12/12 |
| 奇数迁移 LF，偶数 CRLF | 0/12 | 12/12 |

单次 Go 命令使用本地检出的行尾。三组对照由临时 Go overlay 切换各迁移文件。候选版本的 `node scripts/verify-schema.mjs` 将三组固定为发布检查，并在 Go 端核对实际嵌入的 SQL 摘要。日常 `go test` 保留当前检出对全部历史来源的检查。每组 12 项来自四种来源各三条独立路径，见[回归测试](../../../internal/backup/schema_eol_test.go)。

- **import** 直接预检旧 ZIP，确认恢复、关库、重开并读取业务数据。
- **create** 解出历史库副本，按生产流程打开，创建新 ZIP，再导入另一库并重启。
- **rollback** 在历史库上恢复当前构建生成的 ZIP，重开确认已换库，再实际恢复自动生成的回退 ZIP 并重开。

[四份 ZIP](../../../internal/backup/testdata)由历史版本 `db65bc4` 和 `a9d42af` 的 storage.Open 与 Store.Create 生成。分别控制迁移 SQL 的行尾，复制 QA 02 合成图片，以只读方式附加对应历史库并逐表复制行。独立核对所有表含 sqlite_sequence、媒体、清单长度和摘要、完整性与外键。原版 Phase 6B ZIP 仍独立保留。v7 的创建由旧版完成，当前应用打开 v7 工作副本后按既有规则升级并新建 v8 ZIP。

测试核对作品、收藏和图片引用，v7 未评分且已结算 3,600,000 ms，v8 的 0 分、2024-02、合计 9,000,000 ms 和另一作品 2026-07-07 的手动记录。按文件核对输入 ZIP、生成后再导入的 ZIP、回退包以及打开并完成迁移后的旧库摘要。另用三种构建分别启动独立进程，在恢复与首次重启之间换构建，双向对账原有列、图片和哈希。此换进程实验单列于日志，常规矩阵在同一构建内重开，另有原版强退测试。

## 验证约束本身

在临时副本中换回精确比较，跨行尾用例失败。全局替换能通过归档往返，却被[字面量和标识符反例](../../../internal/storage/schema_test.go)检出。跳过 SQL 比较则[同名 CHECK 和索引反例](../../../internal/backup/store_test.go)均报告 `invalid ZIP accepted`。这些反例在修改测试库后更新归档清单，避免只测到摘要错误。

错填嵌入摘要会失败。独立验证者发现外部过滤可令父测试通过却漏掉回退，现按 Go JSON 事件核对必要子项。可在 POSIX shell 单次设置 `GOFLAGS='-skip=^TestHistoricalSchemaLineEndings$/./^rollback$' node scripts/verify-schema.mjs`，应退出非零并逐组列出四个遗漏。去掉过滤后重跑应全绿。

固定提交在 macOS arm64 的干净归档执行 `npm --prefix frontend ci` 和 `scripts/verify.sh --release` 通过。链接器仍有 macOS 目标版本警告。Windows amd64 仅完成 vet 与交叉编译，未在开发端运行 Windows 应用。
