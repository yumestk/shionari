# macOS 主开发端交接

## 2026-12-19 · Windows 便携版 0.1.0-beta.1

`codex/coast-v8` 的 Beta 产品源码为 `f2ec80c317d2457cbc4c7dcf330863438d17cb61`。升级及恢复在 `e592e05`，样本筛选在 `40f2c99`，计时保护在 `f2ec80c`。延续 v8、W1 和 ZIP v1。Windows x64 使用 PowerShell 7，准备好 npm 依赖后运行 `./scripts/build-coast-beta.ps1 -Destination <全新输出路径>`。本地测试包 SHA-256 为 `A5256DAB5741796473C3855EBDCC032D18B04DB6042C7F5485C69F362565DBAA`。见[日用与升级说明](windows-beta.md)。

- 首次启动前，关闭游戏与旧程序。仅在隔离目录复制上一版合成库，用新版程序核对旧手记、启动路径、封面和偏好。在 Beta 里续写后换构建，检查第二次快照、重启回读、手动备份和恢复副本。Windows 实测三份快照逐文件比对通过，文件数分别为 208、217、220。原体验库保留旧手记，新增一段只出现在 Beta 及后续副本。恢复库与日用测试库的表数据和受管图片一致。
- 最终包在含中文的独立目录解压。拒绝创建空库后没有生成 ShionariData。添加 361 部原体验样本与 1 部模拟导入的 v8 库后再启动，迁移前后和自动快照均为 362 部、1,554 条补录，主库与手记完整性及表内容一致。个人足迹只显示模拟导入的 90 分钟。另一组 360 部样本中，配过路径的作品保留在个人视图，切换全部能还原完整统计。旧管理视图显示全量数据。
- `go vet ./...`、Go 全仓测试、23 项前端单测、21 项 Edge 回归、双次原生启动与重读通过。回归覆盖升级中锁冲突、活动代缺失、损坏手记、结构异常、v9 拒绝、WAL、错误恢复及旧库缺失时防止回退至过期体验数据。仅启动自编译的 launch-fixture，关窗询问后最小化，计时由 15,570 ms 增至 25,970 ms，最后以 job_empty 结清 27,270 ms。
- 限制仍包括完全退出后不能保证续计、启动等待及后台助手可能计时。仅做本机便携分发，未验证真实游戏、硬件断电、跨电脑 WebView2 偏好迁移。未访问个人库或发起公开发布。每次升级须保留独立回退路径，复验新增手记与图片回读及损坏数据拒绝发布。

## 2026-12-19 · 海岸线作品编辑与启动路径

在 `codex/coast-v8` 的 `db4c6c7`，首页和手记在原处打开作品编辑器，管理作品里的编辑入口共用这一组件。Windows 上用隔离样本验证两套主题、文件选择、路径粘贴、未保存关闭保护和保存后回到原书。新增的原生回归会编译测试 EXE 供路径校验，重启后检查路径和零启动记录。详见[验收记录](qa/coast-windows.md#作品编辑与启动路径)。沿用 v8 和 W1，未改动启动、计时、备份接口。

## 2026-12-19 · 海岸线 Windows 独立体验版

`codex/coast-v8` 的待验代码为 `663c3edebb010766a2ec16b09373f74ce4934445`。由 `c8005a7` 分出，包含 W1 的 `da3d0c4` 与复验脚本修订 `4b12ff5`。按负责人指示在 Windows 开发并实测。保留 Schema v8 和 ZIP v1，未启用 Phase 7 或 v9。现有发布判断不变。

验收时只启动[独立体验构建](qa/coast-windows.md)。手动添加没有图片和路径的作品，补录时长，查看当日明信片，切换两套主题和两种首页。写手记、合书、重启，按手记片段找回原书并核对进度。手记文件不在 v8 备份里。待确认开合书节奏、实际音响效果和长历史性能。

## 上一轮 · W1 历史数据库与备份

待 Windows 实机复验的源码和验证脚本固定为 `codex/w1-schema-compat` 的 `4b12ff5a671d42390d723f41f5051dfa3f8fa959`。基线为 `codex/verification-harness-01` 的 `c78eceb`。Windows 报告 `4de09eb` 的发布判断仍为 **NO-GO**。本次只处理 W1，未改动 W2、W3、计时、迁移或归档格式。

- 按 [W1 复验步骤](qa/w1-schema/README.md#windows-复验) 在独立工作树运行 `node scripts/verify-schema.mjs` 和备份、存储包测试。三组迁移都须通过，原版 v7 提交后强退用例不得跳过。
- 复测 Windows 历史库创建备份、跨构建预检、确认替换、重启与回退。核对原件摘要、作品、图片、评分和游玩记录。检查同名约束或索引被改的归档在安装前被拒绝。请在 Windows 端记录实际 SHA、环境、结果和遗留项。
- [根因与实验](qa/w1-schema/README.md) · [开发端输出](qa/w1-schema/checks.log) · [日常验证](verification.md)

## 上一轮 · v0.1 自动验证与合并复审

分支 `codex/verification-harness-01` 基于 `a86af2b`。待验源码及测试为 `e246423d64724fcbff26ad5973257055ff64d1bb`。建议合入远端 main，发布继续等待 Windows 实机验收。应用版本、Schema v8 和 ZIP v1 均未改动。

- 先读[执行指南](verification.md)和[审查记录](qa/verification-01/README.md)。在独立检出执行 `npm --prefix frontend ci` 与 `scripts/verify.sh --release`。macOS 26.4 arm64 的干净归档通过，含 22 个 Node 用例、9 个 Chrome 场景、Go 全仓测试与 race、双目标 vet、生产构建和原生导入重启。[输出](qa/verification-01/checks.log)
- 本轮修复迟到导入刷新时，另一实例已移除当前作品导致的空白页。Windows 复验用独立合成库，两个窗口共享该测试库。A 的导入未返回时打开已有作品 X 的详情、编辑或关联，B 删除 X，再让 A 导入完成。要求移除提示可见、可返回、编辑草稿仍在且不可保存。返回后只见已提交的作品。自动化通过受控 IPC 保证该顺序。
- 另验导入期间切页保留新草稿、首页更新与重试、个人档案作品数更新、重开回读。按[清单](windows-acceptance.md)继续原生文件面板、进程和计时、历史库、备份恢复及多实例检查。Windows 当前只有交叉编译和 vet 结果。开发端未修改验收端记录。

## 上一轮 · Release Integration QA 02

产品基线 `f9f8c146184a4cd4cd0222318aa062ea8156c159` 位于 `codex/release-integration-qa-02`。阶段结论为 CONDITIONAL PASS，停在负责人审阅点。Windows x64 已交叉编译，按 [Windows 清单](windows-acceptance.md) 补齐 WebView2、启动与时钟、同库多实例及备份恢复实机验证。运行证据、待验证事项和相同规模的性能复验见 [集成报告](qa/release-integration-02/README.md)。

## 当前交接 · Phase 6B.1 个人游玩档案

源码 `a9d42af1d7559496c32a0a1ec6b8994b9248e02f`。应用版本 `0.1.0-dev`，SQLite Schema v8，ZIP v1。未安装作品可保存 0.0–10.0 的个人评分、按精度填写通关日期、补录无日期累计和新增带日期的记录。自动计时仍只读。三种来源相加得到累计，只有自动计时和按日补录进入足迹与最近游玩。[数据模型](data-model.md#phase-6b1-个人游玩档案) · [归档迁移](backup-restore.md#phase-6b1-旧归档升级)

| 验证 | 结果 |
| --- | --- |
| 自动化 | Go 全仓测试、race detector、go vet、21 项前端测试、TypeScript 与 Vite 生产构建通过。测试覆盖评分边界和清除、日期精度及闰日、三种时长、跨年和时区、写入失败保护、维护门禁、旧库迁移及 v7／v8 恢复。使用真实 Phase 6B 归档，验证迁移后提交与异常退出重开。 |
| macOS Wails | 在约 859 × 671 与 645 × 515 pt 窗口操作。手动添加无路径作品并通关，保存 8.3、仅年月的通关日期及 40 小时无日期累计。新增同日两条记录，隔离种子自动时长 2 小时使累计达到 45 小时，热力图只显示当天 5 小时（自动 2、手动 3），活跃天数为 1。实测键盘改日期、改时长、取消与确认删除、评分清除、8.3／0.0／未评分排序、首页详情入口、保存失败反馈及重启回读。 |
| macOS 备份 | 原生保存 v8 ZIP，清除评分后恢复，重启读回 8.3、2025-08、40 小时无日期累计和自动、手动各 2 小时。原生恢复 Phase 6B 实际生成的 v7 ZIP 后重开，作品、受管图片引用、历史与非默认外观保持，个人字段和手动记录为空。原 v7 ZIP 哈希不变。 |
| NOT TESTED | Windows 实机运行、原生日期控件和文件级恢复仍待按清单执行。macOS 未修改系统时区，日期与 DST 行为由自动化覆盖。真实游戏兼容性和 Phase 6B 的 Windows 占用、实际断电等既有待办继续保留。 |

隔离 Wails 截图。[作品个人档案](design/phase6b1/work-profile.jpg) · [补录表单](design/phase6b1/manual-record.jpg) · [游玩记录](design/phase6b1/play-history.jpg) · [热力图来源](design/phase6b1/profile-heatmap.jpg) · [小窗口](design/phase6b1/compact.jpg)

Windows x64 便携验收包在开发端 `bin/phase6b1/shionari-phase6b1-windows-x64.zip`。交叉编译、目标 go vet 和独立解包校验通过。包内的 `backup.test.exe` 嵌入旧版合成 ZIP，可脱离源码运行。运行要求与复建命令沿用 Phase 6B。[综合 Windows 验收清单](windows-acceptance.md#phase-6b1--个人游玩档案)

| 产物 | SHA-256 |
| --- | --- |
| `shionari-phase6b1-windows-x64.zip` | `a93497e9bca67e51f1718f031eaa52a27d97e5150043c13656011ca025718ed3` |
| `shionari.exe` | `4260edada49b934196112d9bf8fbf838dc235e55cea8e464f8b959c77d4c4e66` |
| `backup.test.exe` | `3f4cabf0dc3b471a673816c964830d93654e3140651d38497372d60d65ebe322` |
| `launch-fixture.exe` | `dbe8c002dd82cee3f514e104b63cf4f3247c01d974656dbd6936468f3a9ceca1` |

无日期历史累计只填写尚未计入其他来源的部分，最高 100 万小时。按日补录每条为 1 分钟至 24 小时。日期与时长按用户声明保存，允许同日多条记录。恢复采用整库替换，保留 Phase 6B 的回退与重启流程。

## 前一轮 · Phase 6B 备份与恢复

源码 `db65bc4a87d55de0f3a19b428bf9d26394923521`，应用版本 `0.1.0-dev`，ZIP v1 与 SQLite Schema v7。设置 → 数据管理可创建 ZIP 或预检并完整恢复。恢复先保留可单独导入的回退 ZIP，再切换活动库。成功后退出重开。 [数据安全设计与故障测试矩阵](backup-restore.md) · [Windows 验收](windows-acceptance.md#phase-6b--备份与恢复)

| 验证 | 结果 |
| --- | --- |
| macOS 自动化 | 全仓 Go 测试、race detector、go vet、17 项前端测试、TypeScript 与 Vite 生产构建通过。往返验证 Unicode、启动配置、VNDB、收藏及进度、媒体哈希、跨午夜已结算会话和外观。合成游戏、存档、原始图片哈希一致。并发覆盖已进入请求的排空、备份期间拒绝作品写入和启动、外观队列与独立实例争用。 |
| 故障测试 | 注入快照、ZIP 写入与发布、解压、Schema 校验、回退快照、安装、重开、提交与清理故障。独立进程在三个确定位置被强制结束，重开分别得到旧库、旧库及新库。缺失活动数据库时拒绝启动，保留回退 ZIP。 |
| macOS Wails 实际窗口 | 保存／取消、选择隔离位置、创建 ZIP、两级覆盖确认及取消、恢复预览与 Escape、Tab 和 Shift+Tab、修改作品和外观、三部完整替换为两部、回退 ZIP 完整性、重启后 120 秒历史及 75%／55%／关闭偏好读回。恢复后两张封面和一张高清背景哈希均匹配 ZIP。损坏 ZIP 有可见错误，原库保持。验证约 859 × 671 及 645 × 515 pt 窗口。 |
| Windows | x64 交叉编译、目标 go vet、从独立解包目录校验三项 EXE 哈希通过。原生文件选择、覆盖与文件占用、跨进程锁、同卷提交、异常退出和回退仍为 NOT TESTED。物理断电未模拟。 |

实际窗口截图采用隔离测试数据。[创建备份](design/phase6b/backup.jpg) · [恢复预览](design/phase6b/restore-preview.jpg) · [恢复成功](design/phase6b/restore-success.jpg) · [恢复出错](design/phase6b/restore-error.jpg)

便携 Windows x64 验收包在开发端忽略目录 `bin/phase6b/shionari-phase6b-windows-x64.zip`。产物和测试数据均未纳入 Git。Windows 运行需要已安装的 WebView2 Runtime。

| 产物 | SHA-256 |
| --- | --- |
| `shionari-phase6b-windows-x64.zip` | `5d84321f0b20eb1b3c85712cb64a0ff57d95ce44a5679ca93cb29928908ab897` |
| `shionari.exe` | `dd10953915f607675eab80bf8c31046c77565a37143201217b2583a1b9b30d47` |
| `backup.test.exe` | `fed14590c7e12ccbe39df569b197901f125adf068c23d6f3febc28475667db1f` |
| `launch-fixture.exe` | `259c776c26f27ea9a0026a6eb7d5ed21590afae690bb81e6d2bf1337b1cd4e9e` |

复建时从上述源码 checkout，在具备 Go、Node.js 及 Wails CLI v3.1.0 的构建端执行 `npm --prefix frontend ci` 和 `npm --prefix frontend run build`。按本文件「从源码复建 Windows x64」生成资源并交叉编译，生产应用使用 `-buildvcs=true`。相同目标环境下，执行 `go test -c -trimpath -o bin/windows/backup.test.exe ./internal/backup` 和 `go build -buildvcs=true -trimpath -ldflags="-s -w" -o bin/windows/launch-fixture.exe ./cmd/launch-fixture` 生成验收工具。

维护前关闭使用同一目录的旧版 Shionari。恢复首启发现指针、新库或恢复记录损坏时，会显示需检查的目录，停止打开该库。旧数据代和回退快照需占用额外磁盘空间。旧版程序不识别新活动库代。此前 Phase 4C 和 Phase 5 Windows 未验收项保持原状态。

## 前一轮 · Phase 6A 设置与应用偏好

源码 `f288aee204b91baf2fd7af4338f7d2d22b93e799`，应用版本 `0.1.0-dev`。设置包含外观、数据管理和关于。外观使用 SQLite v7 单行偏好，和作品共享未来数据库快照。备份与恢复入口明确标为尚未开放。 [数据模型](data-model.md#phase-6a-应用外观偏好) · [设置架构](application-architecture.md#phase-6a-设置与应用偏好) · [实机截图与映射](design/visual-foundations.md#phase-6a-设置)

- 全仓 Go 测试、竞态检测、macOS 和 Windows 目标 `go vet`、17 项前端测试、TypeScript 检查及 Vite 生产构建通过。自动化覆盖 v6 升级保留作品、重开读取、输入和落库约束、写入失败、快速变更的串行次序、实际目录限定和平台错误映射。
- macOS 实机在隔离 Wails 窗口验证三个分类、预览、键盘右箭头调整 5 个百分点和可见焦点。通过临时验收入口测得 95% 模糊及 35% 亮度时，预览模糊 13.3 px，首页普通封面模糊约 12.26 px，高清背景在首页与详情均为 2.7 px，作品背景亮度倍率为 0.5。关闭动效时不再淡入或放大，开启可恢复。实际切换 macOS 减弱动态效果后，跟随系统的样式在同一窗口中按开启、关闭、恢复顺序更新。原系统设置已恢复。
- 隔离库实测修改后立即关窗，重启读回 95%、35%、「开启」。恢复默认后读回 50%、70%、「跟随系统」，两条作品仍在。SQLite 注入写入失败时窗口保留，数据库保持原值，界面显示失败和重试，移除故障后可保存。实测 Finder 打开实际目录、复制路径、关于页开发版本以及 GitHub 由默认浏览器打开。1100 × 742 与 650 × 525 pt 窗口截图已检查，小窗 WebView 内容宽度与可视宽度相同。
- Windows x64 交叉编译通过，PE x64 GUI 构建信息指向上述源码 SHA 且工作区为干净状态。Windows 运行仍待人工验证，本轮无独立 Windows Codex 验收或正式发布。仍保留此前 Phase 4C 和 Phase 5 Windows 实机事项。

交叉构建的便携 `shionari.exe` SHA-256 为 `2c459b96c369aafc84a307379eb7f954acf34240edf5f15d0c45436fc552a890`。Windows 人工验证使用独立 `SHIONARI_DATA_DIR`，可复制一份确认已关窗的 v6 测试库。先核对默认设置及原作品，再修改滑块和动效后直接关闭，重开检查设置。检查资源管理器和剪贴板、默认浏览器、系统减少动效、正常关闭时继续游戏的行为，及小窗纵向滚动。应用允许同一数据目录的多个实例，每个窗口在启动时读取外观，跨实例设置按最后一次成功提交保存。

## 当前交接 · Phase 5E 视觉与交互收尾

源码 `c6886feb3367b8e002ffaa6e02b589ca860cab07`。统一 Phase 5 体验包包含首页、游戏库、详情和个人档案。本轮调整展示和原生控件样式。 [设计规范与实际窗口截图](design/visual-foundations.md#phase-5e-实际窗口截图)

- 全仓 Go 测试、`go vet`、14 项前端测试、TypeScript 检查和生产构建通过。时间展示覆盖正值不足一分钟、跨午夜、跨年和夏令时。
- macOS 隔离窗口核对标准尺寸、690 × 540 小窗以及经实际 Wails WebView 缩放的 1919 × 1080 和 2560 × 1441 CSS 视口。宽屏足迹分别约 782 和 790 CSS px，均有 365 格。日期格约 11 × 11 px，横纵间距为 3 px。最近记录栏约 420 和 521 CSS px。小窗可用键盘滚至年末，年份与日期详情在滚动区外。
- 实际窗口验证了年度切换、鼠标日期详情、空历史、数据目录错误、长标题与损坏封面兜底、焦点显示快捷操作、长简介及历史页签。宽屏封面切换期间逐帧观察到至少一层已加载背景，倒影淡出区与封面带底边之间有余量。减少动态效果仍使用已有媒体查询，本轮实机处于系统默认动效模式。
- Windows x64 交叉编译通过。Phase 4C 真实游戏和 Phase 5 的 Windows 人工体验待用户执行。 [真实本地游戏验收清单](windows-acceptance.md#phase-4c--真实本地-galgame-兼容性验收)

[统一 Phase 5 Windows x64 体验包](https://github.com/yumestk/shionari/releases/tag/phase-5-windows-preview)是未签名便携版，使用系统 WebView2 Runtime。

| 产物 | SHA-256 |
| --- | --- |
| `shionari-phase5-windows-x64.zip` | `57c27e00ddcc0ff1232764d314d77e3f7be70fe858a1b0797904c30154c3ce7a` |
| `shionari.exe` | `3e9939a22d0e6ff06195c3ac605af1817e30e01ae97189c3f87e706c2e0812b0` |

解压到新目录，校验 ZIP 与随包 `SHA256SUMS.txt`。用普通用户启动。可在 PowerShell 设置 `$env:SHIONARI_DATA_DIR = Join-Path $env:TEMP ('Shionari-Phase5-' + [guid]::NewGuid())` 再运行 `.shionari.exe`。

1. 以常规大小、宽屏和小窗检查首页封面切换及倒影、游戏库长标题和快捷操作、详情简介与历史、档案完整年度网格。核对排序和年份选择均可用键盘操作，年度网格在小窗可滚到年末。
2. 有历史时对照最近游玩日期和分钟格式，切换年份并检查逐作品时长。使用短会话确认正值不足一分钟的提示，在 Windows 启用减少动效后复测封面切换。
3. 使用授权的本地游戏样本执行 Phase 4C 清单。退出游戏后核对个人档案刷新与作品历史对账。

## 当前交接 · Phase 5D 个人档案与年度游玩热力图

源码 `09961397319f5e798edddb8e2d7c2617bd8dade5`。个人档案读取当前作品数、已通关数、全历史已结算有效时长、当地年度活跃天数和每日逐作品时长，以及最近五条有效会话。日期归属按当前显示时区重算，跨日和跨年按有效时间段交集分配。并行作品各计入自己的有效时长。 [数据统计口径](data-model.md#phase-5d-个人档案) · [设计与五张实机截图](design/visual-foundations.md#phase-5d-实际窗口截图)

- 全仓 Go 测试、race detector、`go vet`、12 项前端测试、TypeScript 检查和生产构建通过。隔离 SQLite 测试覆盖累计口径、两地时区重算、跨午夜和跨年分配、闰年、夏令时长短日和跳过日、进度与删除影响及结算提交后通知。
- macOS Wails 生产窗口使用 34 个隔离作品和 395 个种子段。实测年度切换、日期悬停的逐作品时长、键盘周间导航、最近记录跳转、空库、690 × 540 pt 小窗口及键盘滚动到年末。用同一数据的独立副本修改游玩进度并删除带历史的作品，返回档案确认已通关数从 11 降至 10、作品数从 34 降至 33，关联历史同步删除。无法打开隔离库时观察到明确错误和重试按钮。
- Windows x64 生产应用已交叉编译并通过目标平台 `go vet`。Windows 窗口、系统时区变化和真实游戏结算后的页面即时刷新留待用户实机验证。Phase 4C 与 Phase 5 的 Windows 人工验收继续保持待验证。

[Windows x64 体验包](https://github.com/yumestk/shionari/releases/tag/phase-5d-play-profile)为未签名便携版，使用系统 WebView2 Runtime。

| 产物 | SHA-256 |
| --- | --- |
| `shionari-phase5d-windows-x64.zip` | `f6cfbfee1dce8f40726c7f8554d11de3be57e08c968eb56e1366747a3f301c88` |
| `shionari.exe` | `d9b3f53429bb90b28036f2cdf8da3cafc19928a8d99c5f5f02879dee3ec9b0c6` |

在 Windows 普通用户桌面会话中校验并解压，再通过 PowerShell 启动隔离库。

```powershell
Get-FileHash .\shionari-phase5d-windows-x64.zip -Algorithm SHA256
$qa = Join-Path $env:TEMP ('Shionari-5D-' + [guid]::NewGuid())
Expand-Archive -LiteralPath .\shionari-phase5d-windows-x64.zip -DestinationPath $qa
Get-FileHash (Join-Path $qa 'shionari.exe') -Algorithm SHA256
$env:SHIONARI_DATA_DIR = Join-Path $qa 'data'
& (Join-Path $qa 'shionari.exe')
```

1. 从导航打开个人档案。空库应显示当前年及零值，整年日期仍可通过方向键访问。缩小窗口，确认年份选择器可见，只有日历区域横向滚动。
2. 添加隔离作品并启动一个可正常退出的本地游戏。切回个人档案等待游戏退出。开放会话期间档案累计保持不变，结算后应刷新累计、当日热力格和最近记录。点击最近记录打开原作品详情，核对已结算时长一致。
3. 有历史库时先关闭相关应用实例，再使用已有数据目录的隔离副本。切换年份、悬停或键盘访问日期，核对年度活跃天数和逐作品分项。切年时全历史累计和最近五条仍来自同一全历史口径。宿主时区变化被 WebView 识别后，档案会重算日期归属。
4. 在隔离库修改游玩进度，再删除一个带历史的测试作品，重新打开档案核对作品数、通关数、历史与时长。历史记录应随隔离作品移除。

## 当前交接 · Phase 5C 游戏库与沉浸式作品详情

源码 `b704f0192881a43445f0e1b958788fd63ce650c4`。游戏库改为高密度 2:3 网格。详情采用共享高清背景与「作品简介」「游玩记录」两个页签。编辑界面沿用原保存、关联和删除流程，并管理封面与高清背景。v6 迁移增加背景引用，受管背景保留原始图片，且纳入 Phase 6 备份范围。 [设计规范和七张实机截图](design/visual-foundations.md#phase-5c-实际窗口截图) · [数据模型](data-model.md#phase-5c-自定义高清背景)

- 全仓 Go 测试、race detector、`go vet`、9 项前端测试、TypeScript 检查和生产构建通过。自动化验证 v5 升级、失败替换、移除和清理、损坏回退、过期读取及有效会话日期。
- macOS Wails 生产窗口验证了 34 档案网格、悬停操作、简介页签、游玩记录页签、编辑视图、首页与详情显示同一高清背景、690 × 480 pt 小窗口。图像使用原创隔离样本，经正式 Go 存储接口写入。编辑页移除操作实测清除了引用与受管文件，原图字节保持一致。原生选择器可打开，自动化未完成文件选择及确认，完整交互待手动复验。
- Windows x64 应用已交叉编译。Windows 窗口、真实运行和 1080p 下实际密度待手动复验。Phase 4C 和 Phase 5 的 Windows 真实使用仍由用户在 Phase 5 完成后验收。保留既有 Windows QA 记录。

[Windows x64 体验包](https://github.com/yumestk/shionari/releases/tag/phase-5c-immersive-library)。在普通用户的 Windows 桌面会话解压后，用装有 WebView2 Runtime 的机器执行。需要隔离数据时，在 PowerShell 中设置 `$env:SHIONARI_DATA_DIR = Join-Path $env:TEMP ('Shionari-5C-' + [guid]::NewGuid())` 再运行 `./shionari.exe`。迁移验证使用已关闭应用的 v5 库副本。

| 产物 | SHA-256 |
| --- | --- |
| `shionari-phase5c-windows-x64.zip` | `c5894863a6986bb6c580431083a34872a0db4913f3d4a314b380561f1f8cfd85` |
| `shionari.exe` | `d000ce7624102d71d297d29548ec357a681a52c016596391189909940e3462bb` |

人工复验先从游戏库检查搜索、筛选、排序、封面跳转、悬停及 Tab 焦点下的快捷操作。然后在编辑页用原生选择器设置、更换及移除隔离样本背景，回到首页和详情核对优先级与立即同步。另测无法解码的图片和取消选择，检查旧背景是否保留。已有实际游玩记录的作品可切换到「游玩记录」，比对首次、最近、已结算累计以及运行时的已确认时长。删除仅在隔离样本进行，确认提示和受管文件清理。

## 当前交接 · Phase 5A 与 5B 视觉基础与沉浸式首页

源码 `75c2bce8b1c32fbb1c004340fcc2cdef8e626cbb`。首页使用真实作品记录，10 项上限、最近游玩优先、最近添加补齐。启动与恢复复用原 IPC。当前视图应用统一深色 Tokens，采用 Wails 原生窗口和同色 WebView 底色。个人档案提供导航入口，其他页面保留既有布局与功能。 [设计规范和五张实机截图](design/visual-foundations.md#macos-生产窗口截图)

- macOS 生产窗口实际执行了首次打开、鼠标选择、连续方向键及 Home／End、长标题、缺图与损坏图、较小窗口、空库添加入口。12 条隔离档案中的 10 条进入选择带。两条用于验收的历史通过 SQLite 和现有 IPC 回读。合成图与种子数据只用于隔离验收。
- 全仓 Go 测试、`go vet`、7 项前端测试、TypeScript 检查和生产构建通过。Windows x64 应用已交叉编译及校验，实际 Windows 窗口和游戏启动待用户体验。Windows 1080p／1440p 的实际观感仍待用户验证。
- Phase 4C 的真实游戏验收延至 Phase 5 完成后的用户人工使用测试。保留 [3caca81 的已有基线及覆盖缺口](validation.md#phase-4c--windows-真实本地-galgame-兼容性验收)。

[Windows x64 体验包](https://github.com/yumestk/shionari/releases/tag/phase-5ab-immersive-home)包含便携应用和校验清单。用正常 Windows 桌面会话和 WebView2 Runtime，解压到新目录。需要独立数据时，在解压目录执行以下 PowerShell。

```powershell
$env:SHIONARI_DATA_DIR = Join-Path $env:TEMP ('Shionari-5AB-' + [guid]::NewGuid())
(Get-FileHash -LiteralPath .\shionari.exe).Hash
.\shionari.exe
```

| 产物 | SHA-256 |
| --- | --- |
| `shionari-phase5ab-windows-x64.zip` | `1a0c71a34002d9d10656bf9eb887df2c8d5d87079f20b7f403d90e33e805d980` |
| `shionari.exe` | `3ea822ee3b8c39fdfc9b3604e407ae704c82678613f0b279fef6375e3fca8c59` |

从空库入口添加测试作品与本地封面。验证四个导航、标题和游玩数据可读、小窗水平选择带、键盘滚动、图片回退，及系统启用减少动态效果时的切换。选择封面应只切换内容。针对隔离作品检查继续故事、运行中禁用重复启动、路径无效时的编辑入口、跟踪中断后通往现有恢复流程。

## 开发路线 · Phase 4C 真实本地游戏验收

Phase 4A 与 4B 已通过合成样本实机验收。Phase 4C 延至 Phase 5 完成后的用户人工使用测试，只做普通 EXE、32 位旧游戏、Unicode 路径与汉化启动器派生子进程的真实游戏验收。清单中的结果仍待用户实测，后续每轮不要求由 Windows Codex 单独验收。保留 4B 真实休眠和最终删除等原有未测项。 [Phase 4B 实机复验](validation.md#phase-4b--windows-原生时钟兼容性复验) · [Phase 4C 验收清单](windows-acceptance.md#phase-4c--真实本地-galgame-兼容性验收)

Steam AppID、协议启动及 Steam 游戏自动计时移至 v0.1 之后的独立待办。v0.1 启动配置沿用本地 EXE，维持现有生产代码和数据结构。若真实样本暴露缺陷，先记录可重现步骤、版本与进程证据，再针对具体缺陷处理。 [MVP 范围](mvp-scope.md#非目标) · [数据模型](data-model.md#phase-4a-启动占位)

## 当前交接 · Phase 4B Windows 原生时钟兼容性复验

修复源码 `0770d8680e2a46a70516192221ad17ee213d88b4`。Windows QA 提交 `552b2a7a81cf4d13f5e464b180331cdda340d7cd` 的原预发布套件记录 `TestNativePlayCheckpoint` 失败。探针在 `kernel32.dll` 查找两项 Precise 导出均返回 127，在 `kernelbase.dll` 均找到。生产窗口的合成叶实际运行 21,045 ms，SQLite 有效时长 0 ms，原记录保留 FAIL。 [QA 报告](validation.md#phase-4b--windows-游玩会话与可靠计时验收) · [原时钟探针](evidence/phase-4b-windows/clock-probe.log) · [原生测试日志](evidence/phase-4b-windows/native.log)

两个 VOID API 均属于 `api-ms-win-core-realtime-l1-1-1.dll`。优先用虚拟契约名做系统 DLL 加载，再依次尝试 `kernel32.dll`、`kernelbase.dll`。固定版本 x/sys 的 `NewLazySystemDLL` 在目标 Windows 版本走 `LoadLibraryExW` 和 `LOAD_LIBRARY_SEARCH_SYSTEM32`，按裸模块名让系统解析虚拟契约。首个完整组合或失败结果在进程内缓存且只记录一次。Windows 原生 smoke 会验证这一路径是否能解析虚拟契约并记录实际来源。本机只核对了文档和固定版本源码。 [API Set 加载](https://learn.microsoft.com/en-us/windows/win32/apiindex/windows-apisets) · [Precise API 归属](https://learn.microsoft.com/en-us/uwp/win32-and-com/win32-apis#apis-from-api-ms-win-core-realtime-l1-1-1dll) · [LoadLibraryExW](https://learn.microsoft.com/en-us/windows/win32/api/libloaderapi/nf-libloaderapi-loadlibraryexw)

有效时长仍取不含休眠的计数，两 API 的 out ULONGLONG 按 100 ns 转换。已有 Job 周期、检查点、休眠／UTC 跳变判定、结算及 v5 Schema 原样保留。时钟不可用时，游戏仍显示运行中，同时提示「计时不可用，当前无法记录游玩时长」。正常建立计时时，详情在首个已确认时长前显示「等待首次检查点」。

macOS 全仓 Go 测试、race detector、go vet、6 项前端测试、TypeScript 检查和生产构建通过。Windows 目标 go vet、x64 应用和原生测试、x64／x86 fixture 交叉编译通过。本轮 Windows 运行仍待 QA。

| 产物 | SHA-256 |
| --- | --- |
| `shionari-phase4b-clock-fix-windows-x64.zip` | `22b770b92315a80f5512a61c488248524430c4fc90273739262ba6592bd797e0` |
| `shionari.exe` | `fef0a46898d96950f150771191515ff2180af2527d159d3d0053fe4f58a60a6f` |
| `launch-tests-x64.exe` | `5a1de9f6f623b4766d4d94c9f946346bff03bbd6eb9a45384e3e673a393637fe` |
| `launch-fixture-x64.exe` | `f8e69b6a8608d76dd18076b76c855c65b0d96157018222fa2a80cb7c6ac2820e` |
| `launch-fixture-x86.exe` | `4e31ba723c06b3403b0dd4a335d2c82799f04039b4543da6fcadd09e0bc7ffd0` |
| `README.txt` | `5b5f9600206d517191cf6fe8748d2d450295011770ffc1a92ea2d80b058fd2c4` |

### Windows 原生套件

下载 [Phase 4B 时钟修复预发布](https://github.com/yumestk/shionari/releases/tag/phase-4b-windows-clock-fix)，从下载目录在普通用户桌面 PowerShell 执行。三个阶段依次执行，各自保存输出。ZIP 内四个 EXE 保持同目录。

```powershell
$zip = (Resolve-Path .\shionari-phase4b-clock-fix-windows-x64.zip).Path
if ((Get-FileHash -LiteralPath $zip).Hash -ne '22b770b92315a80f5512a61c488248524430c4fc90273739262ba6592bd797e0') { throw 'ZIP SHA-256 mismatch' }
$qa = Join-Path $env:TEMP ('Shionari-4B-Clock-QA-' + [guid]::NewGuid())
$pkg = Join-Path $qa 'package'
Expand-Archive -LiteralPath $zip -DestinationPath $pkg
Get-Content -LiteralPath (Join-Path $pkg 'SHA256SUMS.txt') | ForEach-Object {
  $hash, $name = $_ -split '\s+', 2
  if ((Get-FileHash -LiteralPath (Join-Path $pkg ($name.Trim()))).Hash -ne $hash) { throw "Artifact changed: $name" }
}
$runner = Join-Path $pkg 'launch-tests-x64.exe'
$nativeTemp = (New-Item -ItemType Directory -Path (Join-Path $qa 'native-temp')).FullName
$oldTemp, $oldTmp, $oldFixtures = $env:TEMP, $env:TMP, $env:SHIONARI_FIXTURES
function Invoke-ClockQA([string]$Name, [string[]]$TestArgs) {
  & $runner @TestArgs 2>&1 | Tee-Object -FilePath (Join-Path $qa ($Name + '.log'))
  if ($LASTEXITCODE -ne 0) { throw "$Name failed. See $qa" }
}
try {
  $env:TEMP = $nativeTemp
  $env:TMP = $nativeTemp
  $env:SHIONARI_FIXTURES = $pkg
  Invoke-ClockQA 'clock-smoke' @('-test.run=^TestNativePlayClockSmoke$', '-test.v', '-test.count=1', '-test.timeout=1m')
  Invoke-ClockQA 'checkpoint' @('-test.run=^TestNativePlayCheckpoint$', '-test.v', '-test.count=1', '-test.timeout=1m')
  Invoke-ClockQA 'native-full' @('-test.v', '-test.count=1', '-test.timeout=3m')
} finally {
  $env:TEMP = $oldTemp
  $env:TMP = $oldTmp
  $env:SHIONARI_FIXTURES = $oldFixtures
}
$nativePrefix = $nativeTemp + '\'
$left = @(Get-CimInstance Win32_Process -ErrorAction Stop | Where-Object {
  $_.ExecutablePath -and $_.ExecutablePath.StartsWith($nativePrefix, [StringComparison]::OrdinalIgnoreCase)
})
if ($left.Count -ne 0 -or @(Get-ChildItem -LiteralPath $nativeTemp -Force).Count -ne 0) {
  throw "Native suite cleanup failed. See $qa"
}
```

1. `clock-smoke.log` 必须报告实际来源、API Set 是否解析、两次原始 100 ns 读数和两种增量。首选契约能解析时必须选它。若走兼容来源，报告契约错误与实际选中的模块。两个计数都必须通过实测量级判断。
2. `checkpoint.log` 必须 PASS。原用例仍要求根退出后叶的真实运行写入至少 4,500 ms 检查点，叶退出后以 `job_empty` 结算且仍落在原断言范围。
3. `native-full.log` 必须整体 PASS，`TestNativeLostJobRecovery` 通过，只有顶层 `TestNativeManagerHelper` 预期跳过。保留正常退出／异常退出、进程隔离与清理证据，无残留 fixture 或临时文件错误。

### 受阻的生产窗口用例

复用下方 [Phase 4B 进程观察、只读 SQL 和生产窗口步骤](#当前交接--phase-4b-游玩会话与可靠计时)。使用本次的 `$pkg`、`$qa`、应用和 fixture，从原指南的 `$oldDataDir = $env:SHIONARI_DATA_DIR` 开始准备隔离库，启动第一窗口前用以下函数替换原 `Start-QAManager`。每个进程重定向自己的标准错误，避免双实例覆盖日志。

```powershell
function Start-QAManager {
  $log = Join-Path $qa ('app-clock-' + [guid]::NewGuid() + '.log')
  $p = Start-Process -FilePath $exe -RedirectStandardError $log -PassThru
  $null = $p.Handle
  Write-Host "Manager $($p.Id) clock log $log"
  $p
}
# 启动工作后从日志提取时钟来源或失败诊断。
Get-ChildItem -LiteralPath $qa -Filter 'app-clock-*.log' | Select-String 'Windows play clock'
```

复验顺序为单实例实际时长与检查点、双实例及多作品唯一写入、正常关闭所有者后的接续、所有者异常退出后只保留检查点、Job 失联及人工解除、可执行时的真实休眠。以进程 HANDLE、Stopwatch 和 SQLite 只读快照交叉验证。单实例正常持续约 21 秒应生成非零时长、至少两个检查点和正常退出结算，沿用原交接约 2 秒容差。验证详情首个检查点前的提示，记录实际时钟来源。之前通过的迁移、跟踪和已有历史读取可引用。人工构造的历史仅用于回归历史显示，实际计时必须来自本轮真实 fixture 运行。保留原 FAIL，在 [Windows 验收记录](validation.md) 追加本轮日志与结论。

## 当前交接 · Phase 4B 游玩会话与可靠计时

源码 `4d0cd32c6ee12f639be5890f24bf7b281ce695a3`。基线 Windows QA `e3b9f1cc9baa1819957e82d73421a65aad8c5cec` 确认 Phase 4A.1 单例测试连续 20 次与完整原生套件均通过，没有残留进程或文件。已有未覆盖项保留原样。 [Windows QA](https://github.com/yumestk/shionari/blob/e3b9f1cc9baa1819957e82d73421a65aad8c5cec/docs/validation.md) · [源码](https://github.com/yumestk/shionari/commit/4d0cd32c6ee12f639be5890f24bf7b281ce695a3)

Phase 4B 复用原 Job 检查，只有确认活动成员后才创建会话。每作品一个计时写入所有者，SQLite 检查点约每 5 秒提交，释放占位与结束同 token 的开放会话在同一事务。现有 v4 启动占位及作品资料随增量迁移保留，不回填历史。详情分别显示当前会话已确认时长和已结算总时长，「最近游玩」按含有效时长的已结算会话排序。 [计时架构](application-architecture.md#phase-4b-游玩会话与计时) · [数据模型](data-model.md#时长与日期统计)

| 验证 | 结果 |
| --- | --- |
| macOS 自动化 | 全仓 `go test`、`go test -race` 和 `go vet` 通过。双实例所有权竞争在 race detector 下重复 20 次通过。模拟时钟及 SQLite 覆盖休眠、UTC 跳变、跨年、旧所有者、真实 COMMIT 约束失败及丢失提交回执。 |
| 前端 | 6 项测试、TypeScript 检查、Vite 生产构建通过，Wails v3.1.0 重新生成绑定。 |
| Windows 交叉验证 | Windows 目标 `go vet` 通过。生产应用和 Windows 原生测试交叉编译为 x64 PE，fixture 为 x64 和 x86。 |
| Windows 实机 | 本轮待 QA。请执行原生测试和下方生产窗口实测。 |

| 产物 | SHA-256 |
| --- | --- |
| `shionari-phase4b-windows-x64.zip` | `d624bd4b906dd5156ee4b6a7230bdd87115ea5f361ffc1b19518a40cff400829` |
| `shionari.exe` | `86b13b31c393871b562d2de21f490a3c8589b3f88319346d15def469a710315f` |
| `launch-tests-x64.exe` | `1a0717c1c39b0314db4d5669ccde4948784e3b80e045a775e9c89f9b32f6ca7c` |
| `launch-fixture-x64.exe` | `f8e69b6a8608d76dd18076b76c855c65b0d96157018222fa2a80cb7c6ac2820e` |
| `launch-fixture-x86.exe` | `4e31ba723c06b3403b0dd4a335d2c82799f04039b4543da6fcadd09e0bc7ffd0` |

### Windows 准备与原生测试

下载 [Phase 4B Windows x64 预发布](https://github.com/yumestk/shionari/releases/tag/phase-4b-play-sessions)。在有 WebView2 Runtime 的 Windows 普通用户桌面 PowerShell 中执行，保留同一目录下的四个 EXE。旧库复验只用关闭应用后复制的 v4 QA 数据目录。以下默认创建新库。

```powershell
$zip = (Resolve-Path .\shionari-phase4b-windows-x64.zip).Path
if ((Get-FileHash -LiteralPath $zip).Hash -ne 'd624bd4b906dd5156ee4b6a7230bdd87115ea5f361ffc1b19518a40cff400829') { throw 'ZIP SHA-256 mismatch' }
$qa = Join-Path $env:TEMP ('Shionari-4B-QA-' + [guid]::NewGuid())
$pkg = Join-Path $qa 'package'
Expand-Archive -LiteralPath $zip -DestinationPath $pkg
Get-Content -LiteralPath (Join-Path $pkg 'SHA256SUMS.txt') | ForEach-Object {
  $hash, $name = $_ -split '\s+', 2
  if ((Get-FileHash -LiteralPath (Join-Path $pkg ($name.Trim()))).Hash -ne $hash) { throw "Artifact changed: $name" }
}
$runner = Join-Path $pkg 'launch-tests-x64.exe'
$oldTemp, $oldTmp, $oldFixtures = $env:TEMP, $env:TMP, $env:SHIONARI_FIXTURES
$nativeTemp = (New-Item -ItemType Directory -Path (Join-Path $qa 'native-temp')).FullName
try {
  $env:TEMP = $nativeTemp
  $env:TMP = $nativeTemp
  $env:SHIONARI_FIXTURES = $pkg
  & $runner '-test.v' '-test.count=1' '-test.timeout=3m' | Tee-Object -FilePath (Join-Path $qa 'native.log')
  $nativeCode = $LASTEXITCODE
} finally {
  $env:TEMP = $oldTemp
  $env:TMP = $oldTmp
  $env:SHIONARI_FIXTURES = $oldFixtures
}
$nativePrefix = $nativeTemp + '\'
$left = @(Get-CimInstance Win32_Process | Where-Object {
  $_.ExecutablePath -and $_.ExecutablePath.StartsWith($nativePrefix, [StringComparison]::OrdinalIgnoreCase)
})
if ($nativeCode -ne 0 -or $left.Count -ne 0 -or @(Get-ChildItem -LiteralPath $nativeTemp -Force).Count -ne 0) {
  throw "Native suite or cleanup failed. Evidence at $qa"
}

$oldDataDir = $env:SHIONARI_DATA_DIR
$env:SHIONARI_DATA_DIR = Join-Path $qa 'data'
$db = Join-Path $env:SHIONARI_DATA_DIR 'shionari.sqlite'
$exe = Join-Path $pkg 'shionari.exe'
function Start-QAManager {
  $p = Start-Process -FilePath $exe -PassThru
  $null = $p.Handle
  $p
}
function New-GameFixture([string]$Name) {
  $dir = (New-Item -ItemType Directory -Path (Join-Path $qa $Name)).FullName
  $game = Join-Path $dir '起動 ファイル.exe'
  Copy-Item -LiteralPath (Join-Path $pkg 'launch-fixture-x64.exe') -Destination $game
  Set-Content -LiteralPath (Join-Path $dir 'fixture.json') -Value '{"Depth":2,"Seconds":300}' -Encoding Ascii
  $game
}
$gameA = New-GameFixture '计时 日本語 A'
$gameB = New-GameFixture '计时 日本語 B'
$before = Get-FileHash -LiteralPath @($gameA, $gameB)
$manager1 = Start-QAManager
$gameA
$gameB
```

原生测试应整体 PASS、退出码 0，只跳过作为子进程入口的顶层 `TestNativeManagerHelper`。`TestNativePlayCheckpoint` 使用真实 Windows 单调时钟，要求根退出后叶仍能形成检查点，释放叶后会话结算为 `job_empty`。`TestNativeLostJobRecovery` 验证失联恢复和 HANDLE 清理。若记录 `original Job remained observable`，该次只算可重开 Job 分支覆盖。

### 进程观察与 SQLite 只读核对

每次从应用启动一个合成档案后，选择对应 `$gameA` 或 `$gameB`。先读取同一 Group 的 marker 并固定进程 HANDLE。后续等待该 HANDLE，而非重新按 PID 猜测身份。

```powershell
$game = $gameA
$dir = [System.IO.Path]::GetDirectoryName($game)
$file = Get-ChildItem -LiteralPath $dir -Filter 'started-*-0.json' |
  Sort-Object LastWriteTimeUtc -Descending | Select-Object -First 1
if (!$file) { throw 'Fixture leaf marker missing' }
$mark = Get-Content -LiteralPath $file.FullName -Raw | ConvertFrom-Json
if ($mark.Depth -ne 0 -or $mark.Image -ne $game -or $mark.Directory -ne $dir) { throw 'Unexpected fixture marker' }
$leaf = Get-Process -Id $mark.PID -ErrorAction Stop
$null = $leaf.Handle
if ($leaf.Path -ne $game -or $leaf.HasExited) { throw 'Fixture identity changed' }
$leaf | Select-Object Id,StartTime,Path,HasExited
$measure = [Diagnostics.Stopwatch]::StartNew()
# 完成目标观察后，才运行以下四行放行并核对退出。
New-Item -ItemType File -Path (Join-Path $dir ('release-' + $mark.Group)) -Force | Out-Null
$measure.Stop()
$measure.ElapsedMilliseconds
if (!$leaf.WaitForExit(10000)) { throw 'Fixture leaf still alive' }
$leaf.Dispose()
```

可使用官方 Windows x64 便携 `sqlite3.exe`，指定其完整路径。所有命令使用只读打开模式。 [SQLite 下载](https://www.sqlite.org/download.html) · [SQLite CLI](https://www.sqlite.org/cli.html)

```powershell
$sqlite = (Resolve-Path .\sqlite3.exe).Path
$query = @'
PRAGMA user_version;
SELECT work_id, token, phase, owner_pid, root_pid FROM launches ORDER BY work_id;
SELECT w.title,s.id,s.launch_token,s.owner_pid,s.owner_created,s.started_at_utc_ms,s.last_confirmed_at_utc_ms,
       s.closed_at_utc_ms,s.end_reason,s.revision,COALESCE(SUM(p.credited_ms),0) AS credited_ms
FROM play_sessions s JOIN works w ON w.id=s.work_id
LEFT JOIN play_spans p ON p.session_id=s.id
GROUP BY s.id ORDER BY s.work_id,s.started_at_utc_ms;
SELECT session_id,sequence,start_utc_ms,credited_ms FROM play_spans ORDER BY session_id,sequence;
SELECT work_id,COUNT(*) AS open_sessions FROM play_sessions WHERE closed_at_utc_ms IS NULL
GROUP BY work_id HAVING COUNT(*) > 1;
PRAGMA foreign_key_check;
'@
& $sqlite -readonly -cmd '.timeout 3000' -header -column $db $query
if ($LASTEXITCODE -ne 0) { throw 'Read-only SQLite verification failed' }
```

`user_version` 应为 5，重复开放会话与外键检查应无结果。`launch_token` 用于将真实 Job 与对应会话配对。旧库首次打开前后比对作品 ID、路径、封面、VNDB 和原占位字段，迁移本身没有创建时长。

### 生产窗口验收

1. **连续观测和结算。** 手动添加 A、B，各自填入对应 fixture 路径。从卡片启动 A，在叶 marker 出现后立即固定 HANDLE 并开始 Stopwatch。保持活动约 18–25 秒，至少一次让 Shionari 在后台。检查根／中间进程提前退出后 A 仍处于运行，SQLite 通常每约 5 秒更新当前会话的段和版本，已结算总时长尚未包含当前值。按 Group 放行，保存 Stopwatch、进程退出与 SQLite 证据。空闲机器上，单实例结算值与连续活跃区间之差预期 ≤2 秒，覆盖首次与最后观测误差。若工具晚于 marker 开始采样，应记录时间偏差再比较。两个活跃端点之间没有零成员时间插值。保存后结束原因为 `job_empty`，旧占位与开放会话一起消失。
2. **多作品及双实例。** 同时启动 A、B，验证两者各自累计且释放 A 不影响 B。另开 `$manager2 = Start-QAManager`，共享同一隔离数据目录。重复点击 A 时最多一个 Group，一个开放会话只有一个 `owner_pid`。两窗口读到同一已确认时长。稳定区间的同一作品累计至多一份。若另一个进程先看见零成员并结算，可能损失所有者尚未提交的一批，比较误差放宽到 8 秒（5 秒检查点加观测边界和采样记录开销）。
3. **管理器正常关闭。** 根据 SQLite 的 `owner_pid` 找到计时所有者，关闭对应窗口，另一个实例继续持有并查询 Job。原叶 HANDLE 仍有活动，旧会话以 `manager_closed` 结算。另一实例重新查询获得新会话，使用同一个启动 token 但不同会话 ID，继续计时。核对原所有者进程正常退出，两会话的有效段不重复。
4. **计时所有者异常退出。** 使用一个新 Group，先等待至少两个检查点。记录所有者 PID、生命周期及已保存时长。保留第二实例查询 HANDLE，只对已固定 HANDLE、路径等于 `$exe` 且还活着的本轮隔离管理器执行 `$ownerProc.Kill(); $ownerProc.WaitForExit()`（将 `$ownerProc` 赋为与 `owner_pid` 对应的 `$manager1` 或 `$manager2`）。核对叶仍存活。旧会话以 `interrupted` 关闭，关闭时间等于最后确认时间，时长只由已成功持久化的段组成。重新取得观测后新会话从零开始。若最后一次查询在进程退出前恰好跨检查点，按退出后的已提交证据核对。可再用仅一个实例复现原 Job 名称丢失的分支，确认中断时不新计时，原叶退出后人工解除不产生正常退出记录。若人工解除前旧会话已中断，原记录不改写。
5. **休眠与历史。** 启动合成 fixture，记录检查点和当前段。通过 Windows 电源菜单休眠或睡眠约 15–30 秒再恢复，保持同一 Group 活着。与可信活跃观测相比，新增段之间应留出休眠空档，无补算。记录系统电源状态及实际计数。无法触发真实睡眠时单独标记未测。UTC 正反跳变、长观测间隔与跨年使用确定性测试覆盖。结束后重开应用，核对「最近游玩」顺序、累计值、历史中断标签和无历史空态。删除测试档案前核对历史删除文案；运行中试图删除应被禁用，结算并确认删除后对应会话和段应消失，合成 EXE 哈希保持一致。

仅放行自己启动并确认身份的精确 Group，关闭所有隔离管理器后再清理。核对 `$before` 中的原始测试 EXE 哈希，恢复 `$env:SHIONARI_DATA_DIR = $oldDataDir`。请在 [Windows 验收记录](validation.md) 追加本包源码、哈希、Windows／WebView2 版本、实测误差与本轮通过、失败或未测项目，保留此前验收与覆盖边界。

## Phase 4A.1 Windows 原生测试清理复验

修复源码 `1e3211e6ae052f445b1dd9d9dd98d2a9db5e74ac`。基线 QA 提交 `baf6c5c1a32c2e3dd44d5dba0b0407c9b6961c93` 的两轮原生套件均在 `TestNativeLostJobRecovery` 的 `TempDir RemoveAll` 删除合成 EXE 时返回 `Access is denied`，退出码均为 1。两份日志均未记录恢复断言失败。已确认旧清理的 `outside.Wait()` 只等待派生后提前退出的启动器，无法保证末级子进程解除对 EXE 的占用。Windows 复验用于确认修复效果。 [QA 报告](validation.md#phase-4a1--windows-启动占位恢复复验) · [首轮日志](evidence/phase-4a1-windows/native-first.log) · [复跑日志](evidence/phase-4a1-windows/native-retry.log)

原启动组、外部组与重新启动组在测试清理阶段各自放行，经 marker 与镜像路径校验后用进程 HANDLE 有界等待，再关闭 HANDLE。注册清理早于叶进程断言，正常和异常断言路径都会执行。外部进程仍须通过人工解除后的存活断言。生产代码和合成 fixture 源码未变，更换的仅是 Windows 原生测试 runner。本轮沿用之前的生产窗口验收结果。

macOS 全仓 `go test`、`go test -race`、`go vet` 及 5 项前端测试通过。Windows 目标 `go vet`、x64 原生测试与 x64／x86 fixture 交叉编译通过。Windows 运行待复验。

| 产物 | SHA-256 |
| --- | --- |
| `shionari-phase4a1-native-retest-windows-x64.zip` | `7bddb2cd1d3c464e24f0a993cce098adb3acc1a83c45942c1a11f2fbe889d941` |
| `launch-tests-x64.exe` | `1916932a0a6a4b1adec1851da5c89bf79d24e1adbbe4f50a7f2b74ca81d1018b` |
| `launch-fixture-x64.exe` | `f8e69b6a8608d76dd18076b76c855c65b0d96157018222fa2a80cb7c6ac2820e` |
| `launch-fixture-x86.exe` | `4e31ba723c06b3403b0dd4a335d2c82799f04039b4543da6fcadd09e0bc7ffd0` |

从 [独立复验预发布](https://github.com/yumestk/shionari/releases/tag/phase-4a1-native-cleanup-retest) 下载 ZIP，在下载目录打开普通用户桌面 PowerShell。先单独运行 20 次，再运行完整套件。两次分别使用隔离的测试临时目录并检查进程与文件残留。

```powershell
$zip = (Resolve-Path .\shionari-phase4a1-native-retest-windows-x64.zip).Path
if ((Get-FileHash -LiteralPath $zip).Hash -ne '7bddb2cd1d3c464e24f0a993cce098adb3acc1a83c45942c1a11f2fbe889d941') { throw 'ZIP SHA-256 mismatch' }
$qa = Join-Path $env:TEMP ('Shionari-4A1-Native-Retest-' + [guid]::NewGuid())
$pkg = Join-Path $qa 'package'
Expand-Archive -LiteralPath $zip -DestinationPath $pkg
Get-Content -LiteralPath (Join-Path $pkg 'SHA256SUMS.txt') | ForEach-Object {
  $hash, $name = $_ -split '\s+', 2
  if ((Get-FileHash -LiteralPath (Join-Path $pkg ($name.Trim()))).Hash -ne $hash) {
    throw "Artifact SHA-256 mismatch: $name"
  }
}
$runner = Join-Path $pkg 'launch-tests-x64.exe'
$savedTemp, $savedTmp, $savedFixtures = $env:TEMP, $env:TMP, $env:SHIONARI_FIXTURES
function Invoke-NativeQA([string]$Name, [string[]]$TestArguments) {
  $caseDir = (New-Item -ItemType Directory -Path (Join-Path $qa $Name)).FullName
  $env:TEMP = $caseDir
  $env:TMP = $caseDir
  $env:SHIONARI_FIXTURES = $pkg
  $log = Join-Path $qa ($Name + '.log')
  & $runner @TestArguments | Tee-Object -FilePath $log
  $exit = $LASTEXITCODE
  $prefix = $caseDir.TrimEnd('\') + '\'
  $leftProcesses = @(Get-CimInstance Win32_Process -ErrorAction Stop | Where-Object {
    $_.ExecutablePath -and $_.ExecutablePath.StartsWith($prefix, [StringComparison]::OrdinalIgnoreCase)
  })
  $leftFiles = @(Get-ChildItem -LiteralPath $caseDir -Force -Recurse -ErrorAction Stop)
  "LASTEXITCODE=$exit; REMAINING_PROCESSES=$($leftProcesses.Count); REMAINING_FILES=$($leftFiles.Count)" |
    Tee-Object -FilePath $log -Append
  $leftProcesses | Select-Object ProcessId, CreationDate, ExecutablePath
  $leftFiles | Select-Object FullName
}
try {
  Invoke-NativeQA 'single-20' @('-test.run=^TestNativeLostJobRecovery$', '-test.v', '-test.count=20', '-test.timeout=5m')
  Invoke-NativeQA 'full-suite' @('-test.v', '-test.count=1', '-test.timeout=3m')
} finally {
  $env:TEMP = $savedTemp
  $env:TMP = $savedTmp
  $env:SHIONARI_FIXTURES = $savedFixtures
}
$qa
```

判定标准是 `single-20.log` 有 20 条 `--- PASS: TestNativeLostJobRecovery`，`full-suite.log` 整体 PASS，只有顶层 `TestNativeManagerHelper` 预期跳过。两份日志的退出码、残留进程与残留文件计数均为 0，无 `TempDir RemoveAll` 或新增失败。遇到 `original Job remained observable` 时，单列该次可重新打开原 Job 的结果，不计为失联路径覆盖。保留原始 FAIL 和两份旧日志，在 [Windows QA 记录](validation.md) 追加新标签、源码 SHA、复验输出与结论。

## 当前交接 · Phase 4A.1 启动占位恢复

源码 `020b2d41be281a672dd21c4054bff24297a282d8`。本轮复验以 Phase 4A Windows QA 提交 `6ff1fb550c35e5167f165de28ce349928908e10f` 为基线。该轮实测中，原 Job 返回 Win32 2 时叶进程仍存活，叶进程后来退出，占位仍保留。Phase 3 资源管理器跨窗口拖放和宿主机真实断网仍待验证。 [源码](https://github.com/yumestk/shionari/commit/020b2d41be281a672dd21c4054bff24297a282d8) · [Phase 4A Windows 证据](validation.md#phase-4a--windows-本地启动与进程归属)

跟踪中断时可主动「重新检查」。原 Job 有活跃成员时继续跟踪已启动的进程树，可靠确认零成员与初始进程退出时自动解除。只有复核当前占位后符合条件的记录才显示「解除占位」。确认同时绑定 token、持久化阶段及双方进程身份。人工解除反馈 `user_confirmed`，表示按用户确认释放占位。若提交前获取到 Job 零成员证据，反馈 `job_empty`。现有 v4 SQLite 可直接打开。 [恢复架构与边界](application-architecture.md#phase-4a1-启动占位恢复) · [数据模型](data-model.md#phase-4a-启动占位)

| 验证 | 实际结果 |
| --- | --- |
| macOS 自动化 | 全仓 `go test`、`go test -race` 和 `go vet` 通过。双实例解除与启动竞争用例在 race detector 下单独重复 20 次通过。 |
| 前端 | 5 项 Node 测试通过，含取消／Escape 与确认快照，TypeScript 检查和 Vite 生产构建通过。绑定由 Wails v3.1.0 重新生成。 |
| Windows 交叉验证 | Windows 目标 `go vet` 通过，应用和测试为 x64 PE，fixture 提供 x64、x86。解压校验通过。Windows 需使用 WebView2 Runtime。 |
| Windows 实机 | 本轮应用及随包测试待 QA。请分别记录原 Job 可观察、原 Job 名称不可打开和已知根进程存活的实际分支。 |

| 产物 | SHA-256 |
| --- | --- |
| `shionari-phase4a1-windows-x64.zip` | `5204c7345aa8ff8d635eedbe653adc3670ac51cff3acb2134e625337faf502a2` |
| `shionari.exe` | `51c6d8adc362db489f7c4afb65cd89a1d2c02d5e3456b182e33ebddbbb1c4e9e` |
| `launch-tests-x64.exe` | `2df7935531857d8bebed9ad822cee2d93fcbcc187e1262d33be458b0310cb72f` |
| `launch-fixture-x64.exe` | `f8e69b6a8608d76dd18076b76c855c65b0d96157018222fa2a80cb7c6ac2820e` |
| `launch-fixture-x86.exe` | `4e31ba723c06b3403b0dd4a335d2c82799f04039b4543da6fcadd09e0bc7ffd0` |

### Windows 准备及随包测试

从 [Phase 4A.1 预发布](https://github.com/yumestk/shionari/releases/tag/phase-4a1-launch-recovery) 下载 ZIP。以下在 ZIP 所在目录、普通用户桌面 PowerShell 中执行。保持四个 EXE 同目录。

```powershell
$zip = (Resolve-Path .\shionari-phase4a1-windows-x64.zip).Path
if ((Get-FileHash -LiteralPath $zip).Hash -ne '5204c7345aa8ff8d635eedbe653adc3670ac51cff3acb2134e625337faf502a2') { throw 'ZIP SHA-256 mismatch' }
$qa = Join-Path $env:TEMP ('Shionari-4A1-QA-' + [guid]::NewGuid())
$pkg = Join-Path $qa 'package'
Expand-Archive -LiteralPath $zip -DestinationPath $pkg
Push-Location -LiteralPath $pkg
try {
  Get-Content .\SHA256SUMS.txt | ForEach-Object {
    $hash, $file = $_ -split '\s+', 2
    if ((Get-FileHash -LiteralPath ($file.Trim())).Hash -ne $hash) { throw "Artifact changed: $file" }
  }
  $testArgs = @('-test.v', '-test.count=1', '-test.timeout=3m')
  .\launch-tests-x64.exe @testArgs
  if ($LASTEXITCODE -ne 0) { throw 'Launch tests failed' }
} finally {
  Pop-Location
}

$env:SHIONARI_DATA_DIR = Join-Path $qa 'data'
$exe = Join-Path $pkg 'shionari.exe'
function Start-QAManager {
  $proc = Start-Process -FilePath $exe -PassThru
  $null = $proc.Handle
  $proc
}
function New-QAFixture([string]$Folder, [int]$Depth, [int]$Seconds = 120) {
  $dir = (New-Item -ItemType Directory -Path (Join-Path $qa $Folder)).FullName
  $path = Join-Path $dir '起動 ファイル.exe'
  Copy-Item -LiteralPath (Join-Path $pkg 'launch-fixture-x64.exe') -Destination $path
  @{ Depth = $Depth; Seconds = $Seconds } | ConvertTo-Json -Compress |
    Set-Content -LiteralPath (Join-Path $dir 'fixture.json') -Encoding Ascii
  $path
}
$normalGame = New-QAFixture '正常終了 日本語' 2
$crashGame = New-QAFixture '異常終了 日本語' 2
$rootGame = New-QAFixture '初期プロセス 日本語' 0
$before = Get-FileHash -LiteralPath @($normalGame, $crashGame, $rootGame)
$manager = Start-QAManager
$normalGame
$crashGame
$rootGame
```

期望随包测试整体 `PASS`、退出码 0。顶层 `TestNativeManagerHelper` 跳过是预期结果。若 `TestNativeLostJobRecovery` 输出 `original Job remained observable`，表示该次只覆盖自动跟踪分支，须在下方 GUI 用例另行记录失联分支是否复现。原 Phase 4A 原生套件仍覆盖两级后代、外部同名进程和不同 Job 隔离、x86、正常和强制退出、命名 Job 重新打开及启动补偿。

### Windows 生产窗口复验

1. **正常关闭后的失联和人工取消。** 在游戏库添加三个测试作品，分别使用上述路径。第一轮仅打开一个管理器，启动 `$normalGame`，确认三条 marker 已生成，末级叶进程仍活着。从同一 PowerShell 按下方命令保存叶的精确句柄并核对镜像路径。关窗后确认管理器退出且叶仍存活，重开 `$manager = Start-QAManager`。本轮避免让其他管理器或观察器持有 Job HANDLE。若同先前 QA 一样丢失原 Job，卡片和详情显示「跟踪中断」，仍禁用启动、改路径和删除。点击「重新检查」，在「解除占位」弹框核对警告，依次用「保留占位」和 Escape 取消，两次均应保留占位且叶进程仍活着。若原 Job 可观察，界面应继续显示运行中并在叶退出后自动清理。
2. **叶自然退出后的人工恢复。** 在失联分支等待已持有句柄的叶进程自然退出，点击「重新检查」。占位仍应保留。打开解除确认，只有确认游戏及启动器均已退出后才提交。预期反馈「已按你的确认解除占位」，权威状态恢复启动入口，未自动创建新 fixture Group。手动再次启动，应出现独立的新 Group。释放新 Group，确认可改或清空启动路径，再删除作品。游戏 EXE 不应变化。
3. **异常退出和独立进程。** 换 `$crashGame` 重复失联复验。仅在 `$manager` 是本次专用进程且其 HANDLE 已保存、`$manager.Path -eq $exe`、`$manager.HasExited` 为 false 时，使用 `$manager.Kill(); $manager.WaitForExit()`。记录叶跨异常退出存活。让叶自然退出或按精确 Group 释放后，再人工解除。随包原生测试在解除期间保留独立的同 EXE 进程，以验证恢复不会终止它。
4. **已知根仍在、双实例及原 Job 自动清理。** 启动 `$rootGame`（Depth 0，叶即已知根），关闭唯一管理器后尽快重开。若 Job 丢失且根仍活着，应显示原因且不提供人工解除入口；若 Job 可观察，应正常跟踪。保留另一实例持有的原 Job HANDLE 时，重开的实例继续跟踪，精确释放 Group 后两端恢复。若可在两个窗口打开同一失联占位的确认框，由第一端解除并新启动后，再提交第二端的旧确认，预期提示占位变化且新运行保留。UI 若已刷新导致第二端无法打开旧框，记录覆盖边界，随包并发用例覆盖该竞争。
5. **旧库与结果提交。** 可使用 Phase 4A 自建隔离库副本，确认 v4 可直接读取、作品 ID 与资料保持。若副本恰有已失联占位，按相同条件复验。QA 报告写入 `docs/validation.md`，分别记录手动释放、Job 零成员的自动结果，以及权限或进程身份疑点；附 Windows／WebView2 版本、源码 SHA、ZIP SHA、回归日志及缺陷证据。

```powershell
# 在测试作品启动后执行。每轮使用对应的合成路径，选中本次 Group 的 marker。
$game = $normalGame
$dir = [System.IO.Path]::GetDirectoryName($game)
$markFile = Get-ChildItem -LiteralPath $dir -Filter 'started-*-0.json' |
  Sort-Object LastWriteTimeUtc -Descending | Select-Object -First 1
if (!$markFile) { throw 'Fixture leaf marker missing' }
$leaf = Get-Content -LiteralPath $markFile.FullName -Raw | ConvertFrom-Json
if ($leaf.Depth -ne 0 -or $leaf.Image -ne $game -or $leaf.Directory -ne $dir) { throw 'Unexpected fixture' }
$leafProcess = Get-Process -Id $leaf.PID -ErrorAction Stop
$null = $leafProcess.Handle
if ($leafProcess.Path -ne $game -or $leafProcess.HasExited) { throw 'Leaf identity changed' }
$leafProcess | Select-Object Id,StartTime,Path,HasExited
# 关掉隔离管理器并重开后，查询先前持有的句柄。
$leafProcess.HasExited
# 需要提前结束本轮合成叶时，使用对应 Group 的 release 文件。
New-Item -ItemType File -Path (Join-Path $dir ('release-' + $leaf.Group)) -Force | Out-Null
if (!$leafProcess.WaitForExit(10000)) { throw 'Fixture leaf is still alive' }
$leafProcess.Dispose()
```

清理前关闭隔离管理器，确认对应 Group 的 fixture 均已退出。fixture 会按配置自然退出，提前释放只写入该临时目录的 Group 标记。核对本轮 EXE 哈希仍与 `$before` 一致。恢复操作始终只改数据库占位；Job 名称缺失无法排除不可见的后代。启动者身份不确定、Job 打开或查询权限异常、已知初始进程身份无法核验时保持占位。初始进程身份从未写入时可能有 Job 外挂起进程，必须在原启动流程确定结束后，由用户先重启 Windows 再明确确认退出。这里的重启及退出由用户确认，待 Windows 实机验证。

```powershell
$before | ForEach-Object {
  if ((Get-FileHash -LiteralPath $_.Path).Hash -ne $_.Hash) { throw "Fixture changed: $($_.Path)" }
}
Remove-Item Env:SHIONARI_DATA_DIR
```

## 当前交接 · Phase 4A 本地启动与进程归属

以下为 Phase 4A 历史交接。Windows 实机结果见 `docs/validation.md`。

源码 `e75b881905be773188e86e570a3e4520e002a478`。Phase 3 Windows 已执行用例由 `97ecd330640c3bd3b63035f3f7816f730045fa23` 记录。资源管理器跨窗口拖放及宿主机真实断网仍待复验。 [Phase 3 QA](validation.md#phase-3-vndb-元数据与游戏导入实机验收) · [源码](https://github.com/yumestk/shionari/commit/e75b881905be773188e86e570a3e4520e002a478)

SQLite 在调用 Windows 原生创建进程前提交每作品占位。同一数据库的另一实例、删除作品和修改 EXE 路径受同一约束。分配 Job、记录初始进程身份并恢复线程后才进入运行中。启动器退出后，以 Job 内活动成员数为准。应用退出时释放 HANDLE，已启动进程继续运行。重开只尝试原 Job，无法重新查询时保持「跟踪中断」，拦截重复启动。即使成员后来都退出，缺少原 Job 的可靠观测也可能让占位继续保留。 [启动架构及失败窗口](application-architecture.md#phase-4a-本地启动与进程归属) · [数据模型](data-model.md#phase-4a-启动占位)

| 验证 | 实际情况 |
| --- | --- |
| macOS 自动化 | `go test -count=1 ./...`、`go vet ./...` 和 `go test -race ./internal/launch` 通过。Windows 专属启动模块及 fixture 的目标平台 vet 通过。跨实例模拟验证启动占位、同作品并发、不同作品相同 EXE 可独立占位、修改路径／删除竞态、Job 失联、重开重新确认和 v3 → v4 迁移。 |
| 前端 | 4 项 Node 测试通过，TypeScript 检查和 Vite 生产构建通过。Go IPC 与事件绑定由 Wails v3.1.0 生成。 |
| macOS 实际窗口 | macOS 26.4 ARM64 的 Wails 生产窗口实测。v3 测试数据库升级为 v4，保留作品 ID、路径、VNDB ID、游玩进度和收藏。卡片与详情均提示当前平台不支持启动，没有出现启动占位，关窗退出码为 0。 |
| Windows x64 构建 | 应用及 Windows 专属 Go 测试交叉编译通过。fixture 同时提供 x64 与 x86 PE。 |
| Windows 实机 | 待 QA。必须执行随包测试，验证 Win32 HANDLE、正向 Job 归属、恢复边界、实际进程退出与双实例。 |

### Windows 准备及自动化

从 [Phase 4A 预发布](https://github.com/yumestk/shionari/releases/tag/phase-4a-local-launch) 下载 ZIP。在普通用户桌面 PowerShell 自动校验并解压，保留四个 EXE 在同一目录。目标机使用现有 WebView2 Runtime。

| 产物 | SHA-256 |
| --- | --- |
| `shionari-phase4a-windows-x64.zip` | `b752d939654ab56981e4cede2651338bffd1c83933ccd6ce4991a802b59c5ee2` |
| `shionari.exe` | `5ee2908b4d69a0c8679e29e4cdba6eff7f53b4b398cbc47109332c2486448da1` |
| `launch-tests-x64.exe` | `21926ef49220078dea5896fa4d1cb60110a432c0d993ef873ad64e35ab7af76b` |
| `launch-fixture-x64.exe` | `f8e69b6a8608d76dd18076b76c855c65b0d96157018222fa2a80cb7c6ac2820e` |
| `launch-fixture-x86.exe` | `4e31ba723c06b3403b0dd4a335d2c82799f04039b4543da6fcadd09e0bc7ffd0` |

```powershell
$zip = (Resolve-Path .\shionari-phase4a-windows-x64.zip).Path
if ((Get-FileHash $zip).Hash -ne 'b752d939654ab56981e4cede2651338bffd1c83933ccd6ce4991a802b59c5ee2') { throw 'ZIP SHA-256 mismatch' }
$qa = Join-Path $env:TEMP ('Shionari-4A-QA-' + [guid]::NewGuid())
$pkg = Join-Path $qa 'package'
Expand-Archive -LiteralPath $zip -DestinationPath $pkg
Push-Location -LiteralPath $pkg
try {
  Get-Content .\SHA256SUMS.txt | ForEach-Object {
    $hash, $file = $_ -split '\s+', 2
    if ((Get-FileHash -LiteralPath ($file.Trim())).Hash -ne $hash) { throw "Artifact changed: $file" }
  }
  $testArgs = @('-test.v', '-test.count=1', '-test.timeout=3m')
  .\launch-tests-x64.exe @testArgs
  if ($LASTEXITCODE -ne 0) { throw 'Launch tests failed' }
} finally {
  Pop-Location
}

$env:SHIONARI_DATA_DIR = Join-Path $qa 'data'
$exe = Join-Path $pkg 'shionari.exe'
$a = (New-Item -ItemType Directory -Path (Join-Path $qa '深海 日本語')).FullName
$b = (New-Item -ItemType Directory -Path (Join-Path $qa 'x86 小小の作品')).FullName
$gameA = Join-Path $a '起動 ファイル.exe'
$gameB = Join-Path $b '起動 ファイル.exe'
Copy-Item -LiteralPath (Join-Path $pkg 'launch-fixture-x64.exe') -Destination $gameA
Copy-Item -LiteralPath (Join-Path $pkg 'launch-fixture-x86.exe') -Destination $gameB
Set-Content -LiteralPath (Join-Path $a 'fixture.json') -Value '{"Depth":2,"Seconds":300}' -Encoding Ascii
Set-Content -LiteralPath (Join-Path $b 'fixture.json') -Value '{"Depth":0,"Seconds":300}' -Encoding Ascii
$before = Get-FileHash -LiteralPath @($gameA, $gameB)
function Start-QAManager {
  $proc = Start-Process -FilePath $exe -PassThru
  $null = $proc.Handle
  $proc
}
$manager = Start-QAManager
$manager.Id
$gameA
$gameB
```

自动化期望整体 `PASS`、退出码 0。顶层 `TestNativeManagerHelper` 作为子进程入口会跳过，其余 Windows 原生测试不得因 fixture 缺失跳过。测试覆盖 Unicode／空格默认工作目录、x86、两级后代、同路径两 Job 及同名外部进程的隔离，Job 分配和身份提交失败后的补偿、真实进程句柄及 PID 重用模拟、正常与异常关闭专用测试管理器、重新打开已有 Job。

### 生产窗口实机测试

1. **准备作品与迁移。** 可先用 [Phase 3 包](https://github.com/yumestk/shionari/releases/tag/phase-3-vndb-import) 在独立目录建库，然后用本包重开。对照 v3 → v4 的 ID、VNDB、封面、状态与启动路径。新建测试作品可从「游戏库 → 添加作品 → 手动添加」，输入 `$gameA` 和 `$gameB`。额外建一个无路径作品。若要验证无效路径，将无路径作品的路径编辑为测试目录内的不存在路径或文本伪装 EXE，预期显示「启动路径失效」，进入编辑后修复。
2. **启动并观察。** 从卡片启动 A。用下方命令核对同一个 Group 的 Depth 2、1、0 和工作目录。最末子进程还在时，根启动器和中间进程可已退出，卡片与详情均保持「游戏运行中」。快速重复点击不会出现第二个 Group。路径字段应只读，删除不可用，名称修改仍可保存。B 从详情启动，x86 marker 的 Arch 为 `386`。释放 A 后，A 恢复启动入口，B 继续运行。游玩进度与收藏保持原值。
3. **双实例和相同 EXE。** 另起一个普通桌面的 Shionari 进程，继承同一 `SHIONARI_DATA_DIR`。同一作品最多一组，两窗口都能从 Go 刷新状态，并拒绝路径修改、删除或重复启动。建立另一个指向 `$gameA` 的独立作品，在导入页确认允许重复路径。两个作品分别启动时会出现不同 Group。只释放一组，另一组仍然运行。
4. **正常关闭和异常退出。** 为避免其他实例持有 Job，关闭第二个 Shionari。启动一个新的 fixture Group，正常关掉隔离管理器，观察叶进程仍存活。执行 `$manager = Start-QAManager`，用其他测试作品重复并强制退出仅本次隔离管理器。确认保存过 `$manager.Handle`、路径等于 `$exe` 且 `$manager.HasExited` 为 false 后才可执行 `$manager.Kill(); $manager.WaitForExit()`。回到同一测试数据目录重开，原 Job 能打开并验证就继续运行，原 Job 不可查则显示跟踪中断并禁止重复启动、删除和改路径。保留实际结果。观察到 Job 活动成员为零的实例会恢复启动入口，缺失原 Job 时允许继续显示中断。测试应分别保留正常与异常两轮证据。
5. **源文件和清理。** 测试模拟进程只通过对应目录的 release 文件自然退出，也会在 300 秒后自行退出。只使用自己创建的临时目录和 Group，不按名称终止进程。核对 EXE SHA-256，退出两个隔离管理器后再清除临时变量。记录 Windows／WebView2 版本、SHA、每个用例结果、Job 重开实际表现及首条失败证据。 [Windows 验收记录](validation.md)

```powershell
# 观察本轮 A 的 PID、父 PID、Group、Depth、工作目录，避免依赖文件名认领进程。
$marks = Get-ChildItem -LiteralPath $a -Filter 'started-*.json' |
  ForEach-Object { Get-Content -LiteralPath $_.FullName -Raw | ConvertFrom-Json }
$marks | Sort-Object Group,Depth | Format-Table Group,Depth,PID,Parent,Arch,Directory
# 从上表明确选择本轮要释放的 Group。
$group = [int](Read-Host 'Enter the fixture Group to release')
$leaf = $marks | Where-Object {
  $_.Depth -eq 0 -and $_.Group -eq $group -and $_.Directory -eq $a -and $_.Image -eq $gameA
} | Select-Object -First 1
if ($leaf) {
  Get-CimInstance Win32_Process -Filter "ProcessId=$($leaf.PID)" |
    Where-Object ExecutablePath -eq $gameA | Select-Object ProcessId,ParentProcessId,ExecutablePath
  New-Item -ItemType File -Path (Join-Path $a ('release-' + $leaf.Group)) -Force | Out-Null
}
# 最终清理所有确认来自这两个临时目录的 fixture 组。
foreach ($dir in @($a, $b)) {
  Get-ChildItem -LiteralPath $dir -Filter 'started-*-0.json' | ForEach-Object {
    $owned = Get-Content -LiteralPath $_.FullName -Raw | ConvertFrom-Json
    if ($owned.Directory -eq $dir) {
      New-Item -ItemType File -Path (Join-Path $dir ('release-' + $owned.Group)) -Force | Out-Null
    }
  }
}
$before | ForEach-Object {
  if ((Get-FileHash -LiteralPath $_.Path).Hash -ne $_.Hash) { throw "Fixture changed: $($_.Path)" }
}
Remove-Item Env:SHIONARI_DATA_DIR
```

## 上一轮 · Phase 3 VNDB 元数据与游戏导入（历史开发交接）

源码为 `4e0455eace4ba7c4c5ce342536b949534468cd85`。Phase 2 Windows 实机验收提交为 `ef8267859650c913c7613ce837855f54bbf9e6e9`，结论 PASS。Phase 3 在独立导入页接入原生 EXE 选择、拖放、Kana 搜索和明确确认。支持未安装与离线手动作品。详情的 VNDB 关联可分别选择是否替换标题、简介及封面。 [源码](https://github.com/yumestk/shionari/commit/4e0455eace4ba7c4c5ce342536b949534468cd85) · [Phase 2 QA](validation.md#phase-2-本地游戏库实机验收) · [架构](application-architecture.md#phase-3-vndb-导入) · [数据模型](data-model.md#phase-3-vndb-元数据与导入)

| 验证 | 实际结果 |
| --- | --- |
| Go 自动化 | `go test -count=1 -timeout=40s ./...` 和 `go vet ./...` 通过。回环 HTTP 测试使用合成 Kana JSON，覆盖搜索排序、Unicode、精确 ID、空结果、部分日期、取消、超时、429、状态码及非法响应。集成测试覆盖不提前写库、重复路径、同 VNDB ID 多记录、关联保留个人字段、封面校验、提交故障后保留旧封面及 v2 库升级。 |
| 前端自动化 | 三项 Node 测试通过，含过期响应顺序竞争。`npm --prefix frontend run build` 的 TypeScript 与 Vite 发布构建通过。 |
| 官方 HTTP 实测 | 2026-11-30，以 CLANNAD 为全年龄样本。标题查询 HTTP 200，按 `searchrank` 返回 5 个候选，首项 `v4`。精确查询 `v4` HTTP 200，返回开发商 Key、日期 `2004-04-28`、简介和封面字段。原图 CDN HTTP 200，JPEG 600×900、126993 字节。真实数据和封面均未随包分发。 [官方 Kana](https://api.vndb.org/kana) |
| macOS 实际窗口 | macOS 26.4 ARM64，实际 Wails 发布构建。原生选择器取消及选中自建 EXE 通过，父目录 CLANNAD 触发真实查询。候选和确认阶段数据库仍为空且无受管封面。保存编辑后的 Unicode 标题，重开看到相同的资料及实际 JPEG。再按 v4 精确检索并关联，标题与封面引用不变。用独立进程的不可用 HTTPS 代理验证了网络错误及手动保存。三个进程正常退出。 |
| Windows x64 构建 | macOS 交叉编译通过，EXE 为 PE32+ x86-64 GUI。 |
| Windows 实机 | Phase 3 待 QA。窗口可读性、EXE 选择与拖放、目标路径校验和重复提示、真实 VNDB 联网、断网手动添加均需执行。 |

官方 Data License 页面本次直连返回 HTTP 503，许可文本通过官方 API 条款与 VNDB 上游数据库许可说明核对。 [上游许可说明](https://g.blicky.net/vndb.git/plain/util/dump/README.txt?h=2.29)

### Windows 验收准备

在普通 Windows 桌面 PowerShell 中，从预发布下载两个 ZIP 到当前目录。Phase 2 包只用于构造独立 v2 旧库。测试只运行两个已校验的 Shionari 应用。用于导入的 EXE 为 Phase 3 应用的合成副本，验收不启动这些副本。 [Phase 3 预发布](https://github.com/yumestk/shionari/releases/tag/phase-3-vndb-import) · [Phase 2 对照包](https://github.com/yumestk/shionari/releases/tag/phase-2-local-library)

| Phase 3 产物 | SHA-256 |
| --- | --- |
| `shionari-phase3-windows-x64.zip` | `fae7ccfb6f1db7ae4b6301b59417e95599aa05a65517afbfc6fbb6cb810c4428` |
| `shionari.exe` | `be5c5ccde8e2d14c3c6bd39e8f1ba8eb8c5ed06afc99df2801ffe0e2538edc8b` |

```powershell
$phase2 = (Resolve-Path .\shionari-phase2-windows-x64.zip).Path
$phase3 = (Resolve-Path .\shionari-phase3-windows-x64.zip).Path
if ((Get-FileHash $phase2).Hash -ne '9d97cf631ef5fa010d7f7f9b697a45fc6600fb56bf7f3d0903336dea11054e56') { throw 'Phase 2 ZIP hash mismatch' }
if ((Get-FileHash $phase3).Hash -ne 'fae7ccfb6f1db7ae4b6301b59417e95599aa05a65517afbfc6fbb6cb810c4428') { throw 'Phase 3 ZIP hash mismatch' }

$qa = Join-Path $env:TEMP ('Shionari-Phase3-QA-' + [guid]::NewGuid())
Expand-Archive -LiteralPath $phase2 -DestinationPath (Join-Path $qa 'phase2')
Expand-Archive -LiteralPath $phase3 -DestinationPath (Join-Path $qa 'phase3')
$old = Join-Path $qa 'phase2\shionari.exe'
$exe = Join-Path $qa 'phase3\shionari.exe'
if ((Get-FileHash $exe).Hash -ne 'be5c5ccde8e2d14c3c6bd39e8f1ba8eb8c5ed06afc99df2801ffe0e2538edc8b') { throw 'Phase 3 EXE hash mismatch' }
$env:SHIONARI_DATA_DIR = Join-Path $qa 'data'
$db = Join-Path $env:SHIONARI_DATA_DIR 'shionari.sqlite'
$a = New-Item -ItemType Directory -Path (Join-Path $qa 'CLANNAD')
$b = New-Item -ItemType Directory -Path (Join-Path $qa '别の 安装版')
$exeA = Join-Path $a.FullName 'game.exe'
$exeB = Join-Path $b.FullName '起動 ファイル.exe'
$fake = Join-Path $a.FullName '无效.exe'
Copy-Item -LiteralPath $exe -Destination $exeA
Copy-Item -LiteralPath $exe -Destination $exeB
Set-Content -LiteralPath $fake -Value 'Not a Windows executable' -Encoding Ascii
$before = @($exeA, $exeB, $fake) | Get-FileHash
$exeA
$exeB

# Phase 2 中手动添加「旧档案」，录入自写简介、路径 $exeB、已通关和收藏。
# 可附一张合成 PNG，记录详情并关窗。
(Start-Process -FilePath $old -Wait -PassThru).ExitCode
# 用同一隔离数据目录启动 Phase 3。
(Start-Process -FilePath $exe -Wait -PassThru).ExitCode
```

### 验收用例

1. **旧库迁移。** 在 Phase 3 打开旧档案，核对原 ID、标题、简介、进度、收藏、路径与封面。可沿用上一轮交接的 `ShionariQADB.Query` 只读助手，对 `$db` 执行 `PRAGMA user_version;` 及 `SELECT id,title,synopsis,progress,favorite,cover_ref,vndb_id FROM works ORDER BY id;`。迁移前后应为 v2 → v3，原字段不变，旧记录的 VNDB ID 为空。
2. **原生 EXE 及确认边界。** 进入「添加作品」，选择器按 Esc，路径应为空且无错误。选取 `$fake` 应被拒绝。从选择器选 `$exeA`，使用父目录 CLANNAD 查询，不以 game.exe 命名。另开一轮从资源管理器将 `$exeA` 拖到标有 EXE 的区域，期望同一结果。拖入多个文件或 .txt 显示反馈。在候选阶段取消一次，在已选候选但尚未保存时再取消一次，旧档案和受管文件数都保持不变。
3. **联网保存和精确匹配。** 用 CLANNAD 查询应包含 CLANNAD、Key、2004，候选不显示简介。再用 `v4` 查询，应仅有一条且仍需点击「选择此作品」。确认页编辑标题或简介，再保存。详情应显示 `v4`、Key、`2004-04-28`、编辑后的文本和本地封面。关窗重开观察资料和封面回读，记录退出码。
4. **重复路径与独立记录。** 再选同一路径，验证打开已有作品的链接。可把最终表单路径改成小写文件名及含 `\.\` 的同一路径变体，在普通 Windows 目录中应再次提示。只有勾选「仍然添加独立记录」才保存同路径。使用 `$exeB` 或清空启动路径也可关联同一个 `v4`，每条记录应有独立 ID。已有 `$exeB` 的旧档案应触发重复提示，原记录完整保留。EXE 不存在或内容无效时应拒绝保存，可清空路径继续。
5. **关联旧档案。** 从旧档案详情「关联 VNDB」，选 `v4`。预览中保留原标题、简介、封面选项的默认值，确认后只补 VNDB 元数据。再做一次明确勾选文本替换，检查选择生效，进度、收藏和启动配置未变。选原图保留时核对旧受管封面哈希。
6. **断网与部分成功。** 先在线选中 `v4` 到确认页，再暂停测试机出站网络，勾选下载封面并保存。预期作品已写入、封面占位并显示部分成功。仍在断网状态重新打开导入页，搜索应报网络错误或超时，仍可「手动添加」保存无 VNDB ID 的作品。测试结束恢复原网络。如只能单进程模拟无网，可关窗后以 `$env:HTTPS_PROXY='http://127.0.0.1:1'; $env:NO_PROXY=''` 从独立测试 PowerShell 启动，再在验收记录标明代理故障模拟。代理模拟只覆盖重新启动后的降级。
7. **渲染与源文件。** 浅色和深色至少各检查一次导入页、候选、确认表单、详情和错误反馈。核对两个 EXE 副本和无效 EXE 的原始哈希，预期完全一致。填写 [Windows 验收记录](validation.md)，附 Windows/WebView2 版本、产物 SHA、现场结果及首条失败证据。

```powershell
$before | ForEach-Object {
    if ((Get-FileHash -LiteralPath $_.Path).Hash -ne $_.Hash) { throw "Original changed: $($_.Path)" }
}
Remove-Item Env:SHIONARI_DATA_DIR
```

## 上一轮 · Phase 2 本地游戏库（历史开发交接）

源码为 `04ea33bb56b9989e38b193c8170927dd2a057097`。Phase 1 的 Windows 实机复验基线为 `bce3900fd7f808d82e1168da50c34a29d8094f3b`。Phase 2 实现作品 CRUD、详情、独立收藏、游玩进度、名称搜索、五个常驻分类和两种排序。SQLite v2 增量迁移保留旧作品 ID、创建时间和启动路径。封面由本地原生选图导入并保存受管副本，受控资源入口按 SQLite 引用和 SHA-256 提供读取。 [源码](https://github.com/yumestk/shionari/commit/04ea33bb56b9989e38b193c8170927dd2a057097) · [Phase 1 QA](validation.md#phase-1-windows-渲染复验) · [数据模型](data-model.md#phase-2-本地游戏库)

| 验证 | 实际结果 |
| --- | --- |
| Go 自动化 | `go test -count=1 -v ./...` 和 `go vet ./...` 通过。覆盖 v1 原 SQL 升级、ID 及自增序列、CRUD、进度校验、收藏独立性、配置回滚、封面及资源路由、图片限制、目录失效、SQLite COMMIT 失败、缺失或损坏封面、原始文件保护。对话框适配覆盖模拟的 Windows 取消与真正的非取消错误。 |
| 前端自动化 | `npm --prefix frontend test` 两项通过，覆盖 Unicode 名称搜索、五类筛选和两种排序。`npm --prefix frontend run build` 的 TypeScript 和 Vite 生产构建通过。绑定由 Wails v3.1.0 生成。 |
| macOS 实际窗口 | macOS 26.4 ARM64 深色模式，实际 Wails 生产窗口。加载 v1 测试库，旧 ID 5、9 保留。空名称校验和 Unicode 表单录入通过，编辑后清空路径、收藏独立性、搜索和收藏筛选通过。原生对话框选择 PNG、取消、替换 WebP 和选中无效图片均按预期处理。暂移源 WebP 后重开，窗口截图仍显示受管副本。两次关窗退出码为 0。删除取消保留记录，确认删除只清理该记录和受管副本，原始文件字节一致。 |
| Windows x64 | macOS 交叉编译通过。EXE 为 PE32+ x86-64 GUI，ZIP 完整性已校验。 |
| Windows 实机 | Phase 2 待验收。重点实测原生选择和 Esc、浅色和深色系统模式、旧库升级、重开回读及原始文件保护。真正的原生对话框 API 故障由 Go 注入用例覆盖。 |

### 安装前准备

在普通 Windows x64 桌面会话使用现成 WebView2 和 PowerShell。下载两个预发布 ZIP 并放在同一目录。Phase 1 ZIP 用于创建独立的旧库。打开 PowerShell 并切换到下载目录，执行下方命令。 [Phase 2 Windows 预发布](https://github.com/yumestk/shionari/releases/tag/phase-2-local-library) · [Phase 1 对照包](https://github.com/yumestk/shionari/releases/tag/phase-1-windows-render-fix)

| Phase 2 产物 | SHA-256 |
| --- | --- |
| `shionari-phase2-windows-x64.zip` | `9d97cf631ef5fa010d7f7f9b697a45fc6600fb56bf7f3d0903336dea11054e56` |
| `shionari.exe` | `20721ceae7fc261c00c03ead54bf9a0f7937f26744cc16465fe78136b6aa207f` |

```powershell
$phase1 = (Resolve-Path .\shionari-phase1-windows-render-fix-x64.zip).Path
$phase2 = (Resolve-Path .\shionari-phase2-windows-x64.zip).Path
if ((Get-FileHash $phase1).Hash -ne '750cb5cbdf1b229019103b70555e57f7b68669bb7633ff40299dda61f37687b6') { throw 'Phase 1 ZIP hash mismatch' }
if ((Get-FileHash $phase2).Hash -ne '9d97cf631ef5fa010d7f7f9b697a45fc6600fb56bf7f3d0903336dea11054e56') { throw 'Phase 2 ZIP hash mismatch' }

$qa = Join-Path $env:TEMP ('Shionari-Phase2-QA-' + [guid]::NewGuid())
$source = New-Item -ItemType Directory -Path (Join-Path $qa 'originals')
Expand-Archive -LiteralPath $phase1 -DestinationPath (Join-Path $qa 'phase1')
Expand-Archive -LiteralPath $phase2 -DestinationPath (Join-Path $qa 'phase2')
$oldExe = Join-Path $qa 'phase1\shionari.exe'
$exe = Join-Path $qa 'phase2\shionari.exe'
if ((Get-FileHash $exe).Hash -ne '20721ceae7fc261c00c03ead54bf9a0f7937f26744cc16465fe78136b6aa207f') { throw 'Phase 2 EXE hash mismatch' }
$env:SHIONARI_DATA_DIR = Join-Path $qa 'data'
$oldData = Join-Path $env:SHIONARI_DATA_DIR 'shionari.sqlite'
$runGame = Join-Path $source.FullName '起動 ファイル.exe'
Set-Content -LiteralPath $runGame -Value 'Phase 2 file protection test' -Encoding Ascii
Set-Content -LiteralPath (Join-Path $source.FullName '存档.sav') -Value 'Phase 2 save test' -Encoding Ascii
Set-Content -LiteralPath (Join-Path $source.FullName '无效.png') -Value 'This is not an image' -Encoding Ascii
Add-Type -AssemblyName System.Drawing
$picture = [System.Drawing.Bitmap]::new(80, 48)
$brush = [System.Drawing.Graphics]::FromImage($picture)
try {
    $brush.Clear([System.Drawing.Color]::SteelBlue)
    $picture.Save((Join-Path $source.FullName '蓝色封面.png'), [System.Drawing.Imaging.ImageFormat]::Png)
    $brush.Clear([System.Drawing.Color]::Coral)
    $picture.Save((Join-Path $source.FullName '橙色封面.jpg'), [System.Drawing.Imaging.ImageFormat]::Jpeg)
} finally {
    $brush.Dispose()
    $picture.Dispose()
}
$originalFiles = Get-ChildItem -LiteralPath $source.FullName -File | Get-FileHash
$source.FullName
$runGame

# 用 Phase 1 建库。输入「旧库 潮鳴り」，粘贴上方 $runGame，保存后关窗。
(Start-Process -FilePath $oldExe -Wait -PassThru).ExitCode
```

### 记录旧库 ID

下面的命令用 Windows 自带 SQLite 只读访问隔离库。Phase 1 关窗后执行一次，应记录版本 1、旧作品 ID、标题、创建时间和路径。Phase 2 首次关窗后重跑 `Get-QAWorks`，版本应为 2，原有四项保持一致。

```powershell
Add-Type -TypeDefinition @'
using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Text;

public static class ShionariQADB {
    [DllImport("winsqlite3.dll", CallingConvention = CallingConvention.Cdecl)]
    static extern int sqlite3_open_v2(byte[] path, out IntPtr db, int flags, IntPtr vfs);
    [DllImport("winsqlite3.dll", CallingConvention = CallingConvention.Cdecl)]
    static extern int sqlite3_prepare_v2(IntPtr db, byte[] sql, int size, out IntPtr stmt, IntPtr tail);
    [DllImport("winsqlite3.dll", CallingConvention = CallingConvention.Cdecl)]
    static extern int sqlite3_step(IntPtr stmt);
    [DllImport("winsqlite3.dll", CallingConvention = CallingConvention.Cdecl)]
    static extern int sqlite3_column_count(IntPtr stmt);
    [DllImport("winsqlite3.dll", CallingConvention = CallingConvention.Cdecl)]
    static extern IntPtr sqlite3_column_text16(IntPtr stmt, int col);
    [DllImport("winsqlite3.dll", CallingConvention = CallingConvention.Cdecl)]
    static extern int sqlite3_finalize(IntPtr stmt);
    [DllImport("winsqlite3.dll", CallingConvention = CallingConvention.Cdecl)]
    static extern int sqlite3_close(IntPtr db);

    public static string[] Query(string path, string query) {
        IntPtr db = IntPtr.Zero, stmt = IntPtr.Zero;
        var result = new List<string>();
        try {
            if (sqlite3_open_v2(Encoding.UTF8.GetBytes(path + "\0"), out db, 1, IntPtr.Zero) != 0)
                throw new Exception("Could not open the QA database read-only.");
            if (sqlite3_prepare_v2(db, Encoding.UTF8.GetBytes(query + "\0"), -1, out stmt, IntPtr.Zero) != 0)
                throw new Exception("Could not prepare the SQLite query.");
            int rc;
            while ((rc = sqlite3_step(stmt)) == 100) {
                var cells = new string[sqlite3_column_count(stmt)];
                for (int i = 0; i < cells.Length; i++)
                    cells[i] = Marshal.PtrToStringUni(sqlite3_column_text16(stmt, i)) ?? "NULL";
                result.Add(String.Join(" | ", cells));
            }
            if (rc != 101) throw new Exception("SQLite step failed: " + rc);
            return result.ToArray();
        } finally {
            if (stmt != IntPtr.Zero) sqlite3_finalize(stmt);
            if (db != IntPtr.Zero) sqlite3_close(db);
        }
    }
}
'@
function Get-QAWorks {
    [ShionariQADB]::Query($oldData, 'PRAGMA user_version;')
    [ShionariQADB]::Query($oldData, 'SELECT id,title,created_at_utc_ms,exe_path FROM works LEFT JOIN launch_configs ON work_id=id ORDER BY id;')
}
Get-QAWorks
```

### Phase 2 验收步骤

每轮启动执行 `(Start-Process -FilePath $exe -Wait -PassThru).ExitCode`。保留同一 PowerShell 和隔离数据目录，以便退出后执行 PowerShell 和 SQLite 检查。日常安装的数据目录不参与验收。

1. **迁移及进度。** 在首个 Phase 2 进程中打开「旧库 潮鳴り」详情，确认先前路径可读，新字段为未游玩、未收藏和无封面。添加「Alpha 10」「Alpha 2」「同じ海」三部测试作品，依次设为游玩中、已通关和已搁置。收藏「Alpha 2」和「同じ海」。用空白名称提交，界面应显示校验提示且不产生记录。关闭后执行 `Get-QAWorks` 核对旧记录及版本，下轮继续。
2. **检索、排序、详情。** 全部能找到四部作品，未游玩只显示旧库作品，游玩中只显示 Alpha 10，已通关只显示 Alpha 2，收藏含 Alpha 2 和同じ海。搜索 `alpha` 并按作品名称排序时 Alpha 2 位于 Alpha 10 之前。按最近添加时同じ海位于首位。编辑旧库作品简介，将路径先改成另一条带空格和 Unicode 的文本，再清空，记录 ID 保持，路径最终为 NULL。详情页、卡片和列表中的状态一致。
3. **选图成功、取消及失败。** 在旧库作品详情添加「蓝色封面.png」，可看到蓝色封面。按 Esc 取消下一次选择，封面保留且无业务错误。选「无效.png」，应显示验证错误并保留蓝色封面。换成「橙色封面.jpg」，界面显示橙色，`Get-ChildItem (Join-Path $env:SHIONARI_DATA_DIR 'covers') -File` 应仅有一个受管副本。暂时把源 JPG 改名后重启，应仍能显示橙色，再恢复源文件名。
4. **占位、删除和源文件保护。** 仅移动或损坏隔离目录内的受管副本，重开后应显示「无封面」。重新选原始图片恢复显示。点「移除封面」，作品保留且受管副本清理。再添加封面，点「删除作品」后先选「保留作品」验证档案及封面保留，再明确确认删除旧库作品。余下三条保留，旧库记录与受管封面移除。关闭后执行 `$originalFiles | ForEach-Object { if ((Get-FileHash -LiteralPath $_.Path).Hash -ne $_.Hash) { throw "Original changed: $($_.Path)" } }`，合成原始游戏、图片和存档的哈希应一致。
5. **渲染回归。** 用浅色和深色各启动一次。在普通及最大化窗口用 Windows 自带截图工具核对标题、表单控件、校验提示、网格、详情、删除确认和键盘焦点可读。重开使用同一数据目录，并记录退出码。复验后恢复原系统主题。
6. **回填。** 在 [Windows 验收记录](validation.md) 增补版本、SHA、实际用例、首条失败及截图。区分系统对话框本身返回的错误、选中后验证失败，以及主动取消。系统对话框没有自然失败时记录该项实机未触发。测试完成后运行 `Remove-Item Env:SHIONARI_DATA_DIR`。

## 上一轮 · Phase 1 Windows 渲染复验（历史开发交接）

复验源码为 `1f8285a28f10d5b7f8d5a68c14ea77137094ca5c`。 [源码](https://github.com/yumestk/shionari/commit/1f8285a28f10d5b7f8d5a68c14ea77137094ca5c) · [Windows x64 复验包](https://github.com/yumestk/shionari/releases/tag/phase-1-windows-render-fix)

- **已确认。** Windows QA 在普通窗口、最大化和重开后都观察到 WebView 内容区黑底，标题、标签、反馈和列表不可读。Windows 自带截图工具独立复现。导航、IPC、校验、写入和重开回读已有通过证据。 [QA 提交 fdaf7ac](https://github.com/yumestk/shionari/blob/fdaf7ac29b58aa0c8ad24896fb313d8c542ec37f/docs/validation.md#phase-1-walking-skeleton-实机验收)
- **根因假设。** 原版 CSS 声明 `color-scheme: light dark`，页面前景和背景依赖默认值。Wails v3.1.0 的 `NewWindow` 未补默认颜色，Windows 路径把 `BackgroundColour` 零值传给 WebView2，Alpha 为 0。WebView2 会将透明内容画在宿主表面上。页面与宿主的颜色可能不一致。原始黑底的具体触发条件仍待确认。 [Wails 窗口初始化](https://github.com/wailsapp/wails/blob/4b454e443f6f11ccb64679c5c3d3f3bf5e6fb440/v3/pkg/application/webview_window.go#L343-L371) · [Wails Windows 背景传递](https://github.com/wailsapp/wails/blob/4b454e443f6f11ccb64679c5c3d3f3bf5e6fb440/v3/pkg/application/webview_window_windows.go#L455-L462) · [WebView2 背景 API](https://learn.microsoft.com/en-us/microsoft-edge/webview2/reference/win32/icorewebview2controller2#put_defaultbackgroundcolor)
- **改动。** CSS 根元素固定为 `only light`，显式指定白底和深色文字、按钮和输入框的背景与边框，以及禁用状态配色。Wails 窗口指定同色不透明白底。提交只修改 `frontend/src/style.css` 和 `main.go` 的窗口配置。原有校验提示和 ARIA 属性继续由原组件提供。

| 验证 | 实际结果 |
| --- | --- |
| Go 和前端 | macOS ARM64 上 `go test -count=1 -v ./...`、`go vet ./...`、`npm --prefix frontend run build` 通过。 |
| macOS 实际渲染 | macOS 26.4 ARM64，系统为深色。Wails 发布构建运行在实际窗口，截图确认首页、游戏库、设置、表单和空库提示可读。提交空表单后可读到「请输入有效的作品名称。」，无效字段红边框可见，数据库保持空库。往隔离库写入两条合成记录后重开，截图确认标题和 Unicode 路径可读。两个进程均正常退出，退出码为 0。 |
| Windows x64 构建 | macOS 交叉编译通过。静态检查确认 EXE 为 x86-64 GUI PE，ZIP 完整性和 EXE SHA-256 已校验。 |
| Windows 实机 | 新包待复验。`fdaf7ac` 记录的旧包渲染结果仍为 FAIL。 |

### Windows 复验

拉取 `main`，从标签 `phase-1-windows-render-fix` 的预发布下载 `shionari-phase1-windows-render-fix-x64.zip`。旧标签 `phase-1-walking-skeleton` 对应首次验收。复验包为未签名的便携 EXE，使用普通用户桌面会话和系统 WebView2 Runtime。

| 文件 | SHA-256 |
| --- | --- |
| `shionari-phase1-windows-render-fix-x64.zip` | `750cb5cbdf1b229019103b70555e57f7b68669bb7633ff40299dda61f37687b6` |
| `shionari.exe` | `e95ab4bcffb46e87c46a10c96af148f252df4377d6927e99097877b1360347e8` |

```powershell
$zip = (Resolve-Path .\shionari-phase1-windows-render-fix-x64.zip).Path
Get-FileHash $zip -Algorithm SHA256
$qa = Join-Path $env:TEMP ('Shionari-RenderQA-' + [guid]::NewGuid())
Expand-Archive -LiteralPath $zip -DestinationPath $qa
$exe = Join-Path $qa 'shionari.exe'
Get-FileHash $exe -Algorithm SHA256
$env:SHIONARI_DATA_DIR = Join-Path $qa 'data'

# 核对上表两个哈希后启动。关窗后记录退出码。
(Start-Process -FilePath $exe -Wait -PassThru).ExitCode

# 同一 PowerShell 和数据目录内重开。
(Start-Process -FilePath $exe -Wait -PassThru).ExitCode
```

1. 在原失败机器和桌面主题下测试。启动时核对游戏库标题、字段标签、按钮、空库提示均可直接看到。切换首页、游戏库和设置，最大化再还原。用 Windows 自带截图工具留存可视证据。
2. 空白提交后应看见校验反馈，列表保持为空。分别添加无路径的 `潮鳴り`，以及路径为 `C:\作品\潮鳴り\起動 ファイル.exe` 的 `同じ海`。核对成功反馈、两个标题与完整路径在窗口画面上可读。
3. 退出并从同一个 PowerShell 重开，核对两条记录、顺序和路径一致，两次退出码均为 `0`。可切换 Windows 浅色和深色设置时，补测两种环境并记录；测试后还原原主题。
4. 将截图、Windows 与 WebView2 版本、测试主题、源码 SHA、ZIP 哈希和各用例的实际结果写入 [Windows 验收记录](validation.md)。任一步出现黑底文字不可读，渲染仍记为 FAIL，保留首次失败截图和可获得的日志。完成后可运行 `Remove-Item Env:SHIONARI_DATA_DIR` 清除当前 PowerShell 的测试覆盖。

## 上一轮 · Phase 1 Walking Skeleton（首次实机验收基线）

待验收源码为 `cddf726cfd98be2a141e0342e1c7b7e93601b5fb`。ADR 0001 已由项目负责人接受，依据为 [Phase 0.5 Windows QA 记录](https://github.com/yumestk/shionari/blob/7b6da686f282a5e3e30909c126497c3d9d9b45be/docs/validation.md)。 [源码](https://github.com/yumestk/shionari/commit/cddf726cfd98be2a141e0342e1c7b7e93601b5fb) · [ADR](adr/0001-desktop-stack.md)

实现首页、游戏库、设置导航，以及通过生成的 Wails IPC 添加和列出作品。SQLite 迁移创建作品表及可选启动配置表；有路径的作品与配置在同一事务提交。退出重开后从同一个本地数据库回读。路径按输入保存，现阶段不会检查或启动文件。

| 开发端验证 | 实际状态 |
| --- | --- |
| Go | macOS ARM64 上 `go test -count=1 -v ./...` 和 `go vet ./...` 通过。覆盖 Unicode、可选路径、空白校验、配置写入失败后的回滚、重复迁移、重开回读和稳定 ID。 |
| 前端与 IPC | Wails v3.1.0 生成两项业务绑定，TypeScript 和 Vite 发布构建通过。macOS 真窗口测试使用临时注入脚本驱动界面，完成导航、空库、Go 错误反馈以及无路径和 Unicode 路径录入。两个独立进程正常退出，重开读回 ID 1 和 2、标题及路径。 |
| Windows x64 构建 | macOS 上 `GOOS=windows GOARCH=amd64 CGO_ENABLED=0` 交叉编译通过，`shionari.exe` 为 x86-64 GUI PE。 |
| Windows 实机 | 正式骨架待 QA 执行。Phase 0.5 的验证记录仅对应独立探针。 |

### Windows QA 操作

拉取 `main`，再从 [Phase 1 GitHub 预发布](https://github.com/yumestk/shionari/releases/tag/phase-1-walking-skeleton) 下载 `shionari-phase1-windows-x64.zip`。ZIP 的 SHA-256 为 `d8a6c78b949d295266ce56bf81c89b81a74f508c91064d0081e0d1f6c6c663ac`，解压后用 `SHA256SUMS.txt` 校验 EXE。便携测试版未签名，运行需要 WebView2 Runtime，在普通用户桌面会话使用。

```powershell
$exe = (Resolve-Path .\shionari.exe).Path
$env:SHIONARI_DATA_DIR = Join-Path $env:TEMP ('Shionari-Phase1-' + [guid]::NewGuid())
(Start-Process -FilePath $exe -Wait -PassThru).ExitCode
# 完成首轮检查并关闭窗口后，用同一个 PowerShell 再执行下面一行
(Start-Process -FilePath $exe -Wait -PassThru).ExitCode
```

1. 确认空库、首页、游戏库和设置可切换。空白名称应收到校验反馈，并且不产生记录。
2. 添加 `潮鳴り`，保留空路径。添加 `同じ海`，输入 `C:\作品\潮鳴り\起動 ファイル.exe`。两次均应提示已添加，列表恰好两条，含路径的记录保持原样。
3. 关闭窗口，两次退出码均应为 `0`。重开后列表应仍为相同两条，顺序及路径保持一致。测试库位于命令指定目录的 `shionari.sqlite`。日常 Windows 默认库在 `%APPDATA%\Shionari\shionari.sqlite`。
4. 在 [Windows 验收记录](validation.md) 增补本轮实测及首条失败日志，注明源码 SHA 与 ZIP 哈希。

文件对话框取消修复移到游戏导入阶段，复测成功选择、取消和真实失败。真实 Galgame 样本移到启动与进程跟踪阶段。其余历史风险和覆盖缺口见 [ADR](adr/0001-desktop-stack.md)。

### 从源码复建 Windows x64

在装有 Go、Node.js 和 Wails CLI v3.1.0 的构建机上，从仓库根目录执行。实测工具链为 Go 1.27.1 和 Node.js 24.22.1。生成绑定已提交，API 改动后可执行 `wails3 generate bindings -i -ts`，然后重跑前端构建。

```sh
npm --prefix frontend ci
npm --prefix frontend run build
go test ./...
mkdir -p bin
wails3 generate syso -arch amd64 -icon build/windows/icon.ico \
  -manifest build/windows/shionari.exe.manifest -info build/windows/info.json \
  -out shionari_windows_amd64.syso
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false -trimpath \
  -tags production -ldflags="-s -w -H windowsgui" -o bin/shionari.exe .
```

## 上一轮 · Phase 1 设计记录

设计提交为 `593857dfe795f66f2a73854dd879bb6840742b9a`，包含 [MVP 需求](mvp-scope.md)、[应用架构](application-architecture.md)和[核心数据模型](data-model.md)。这个 SHA 用于评审设计。当时没有正式 Walking Skeleton 源码或新的 Windows 构建待验收。

- **前置检查。** 开始本轮时本地与远端 `main` 同为 `7fe5c5752d76b32b24f992f4dbba92f1a8c86b4b`，工作区干净。任务书提到 Phase 0.5 已完成 Windows 实机验收，GitHub 的 [QA 记录](validation.md)仍是待回填，也未发现相关分支、Issue 或 PR。ADR 0001 保持 Proposed，由项目负责人决定是否接受。
- **已验证。** 在 macOS 用 Phase 0.5 的 Go 依赖锁定和 `modernc.org/sqlite v1.56.0`，在独立临时库运行文档中的 Schema 草案。验证 Unicode 标题和路径、无配置作品、SQL 约束、外键、每条作品最多一份配置、闭库重开后回读、版本迁移重复执行、级联删除及新版本拦截。临时验证通过，仓库中未生成正式迁移、产品测试或二进制。
- **已知问题。** 从固定版本的 Wails v3.1.0 源码核对到 Windows 取消会向上传递错误，Phase 0.5 探针没有归一化这一路径。此前 macOS 已验证取消结果。Windows 的实际表现及是否有其他影响选型的阻断仍待 QA 回填。手输路径的骨架无需原生对话框。 [源码核对与适配边界](application-architecture.md#文件选择取消)

### Windows 端下一步

拉取 `main`，优先把已有实测结果、版本、源码 SHA 和首条失败日志提交到 [QA 交接](validation.md)。已有通过记录可直接引用。缺少取消用例证据时，使用下方 Phase 0.5 预发布的 Wails 便携应用，点「选择文件」，先选自建文本文件确认能取得路径，再点「选择文件」并取消，记录收到的是 `cancelled: true` 还是 IPC 错误。完整的成功及错误处理标准见 [Windows 验收指南](windows-acceptance.md)。

待 ADR 正式接受且关键阻断收尾后，再按设计实现和构建正式骨架。新增作品、空白拒绝、无路径、Unicode、退出重开回读及 Windows 构建的标准见 [Walking Skeleton 验收计划](application-architecture.md#验收计划)。届时另行交接待验收源码 SHA、构建产物和实际测试结果。

## 上一轮 · Phase 0.5 验收基线

Phase 0.5 Windows x64 实机验收。ADR 0001 为 Proposed。验收基线源码提交为 `ac7fe49d2e31f3e1c4a79c81bc6a35e151b99fe9`。[基线提交](https://github.com/yumestk/shionari/commit/ac7fe49d2e31f3e1c4a79c81bc6a35e151b99fe9)

已交付 Phase 0 调研与选型文档、Windows Job Object 探针、Wails v3.1.0 Spike、Windows x64 便携应用和当前用户 NSIS 安装包。Windows ZIP 由 macOS 构建，是同一份源码的 Phase 0.5 测试产物。原生测试只操作自建测试进程。

## 开发端记录

| 项目 | 结果 |
| --- | --- |
| Job Object x64／x86 测试程序 | macOS 交叉编译成功，PE 架构、静态导入和哈希已核对。Windows 原生行为待验收。 |
| Wails 发布构建 | 已在 macOS 重新通过 TypeScript、Vite、SQLite 单测及 Windows x64 交叉编译。预发布安装器在 Phase 0.5 构建完成。 |
| macOS Wails 运行 | IPC、结构化错误、事件、窗口生命周期和重启 SQLite 回读通过。文件对话框打开与取消通过。选中文件后的路径回传未验证。 |
| Windows 实机 | 远端仓库尚无 QA 验收记录。Job Object、Wails 界面操作和安装卸载全部待回填。 |

## Windows 验收

从 [GitHub 预发布](https://github.com/yumestk/shionari/releases/tag/phase-0.5-windows-validation) 下载 `phase-0.5-windows-x64.zip`。`Get-FileHash -Algorithm SHA256 .\phase-0.5-windows-x64.zip` 应返回以下哈希。

```text
b833b3962e376815041fc805b008a42f25042224a2f0881ad4f5b583027614ec
```

完整解压，从解压目录用普通权限 PowerShell 执行。

```powershell
.\job-probe-x64.exe -test.v '-test.run=^(TestJobTracking|TestManagerCrash|TestJobIsolation)$' -test.count=1
$LASTEXITCODE
```

Job Object 六项用例均须通过，退出码为 0。然后按 [Windows 验收指南](windows-acceptance.md) 实测 Wails 便携版、重启回读、安装与卸载。安装器未签名，保留系统防护及权限策略。Wails 依赖系统 WebView2，若运行时缺失，请记录引导行为。套件验证的是合成进程，同树辅助进程、代理启动和真实游戏样本仍是后续风险。

QA 将实际输出与失败证据提交到 [Windows 验收交接](validation.md)，注明上述源码 SHA 与 ZIP 哈希。开发端沿该提交定位缺陷，等待项目负责人决定 ADR 和下一阶段。
