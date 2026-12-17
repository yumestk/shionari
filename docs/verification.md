# 验证 Shionari 的改动

在独立 worktree 的仓库根目录执行。先读[协作规范](../.codex/AGENTS.md)、[开发交接](development.md)和[最新 Windows 记录](validation.md)。本流程针对主应用，历史探针有独立模块。

## 从干净检出开始

macOS 开发机需要 Go 1.26 或更高版本、Xcode 命令行工具、Node.js 24、npm 和 Chrome。完整复验另需可用的图形桌面和 `sqlite3` 命令。测试只使用临时目录和合成输入。Go 的 VNDB 测试需要本机回环端口。

```sh
npm --prefix frontend ci
scripts/verify.sh
```

安装依赖时使用仓库 lockfile。已安装 Playwright Chromium 的环境可用 `SHIONARI_BROWSER=chromium scripts/verify.sh`。缺少浏览器会导致验证失败。不要在另一个 Agent 的目录重装依赖或改写构建产物。

[脚本](../scripts/verify.sh)遇到失败立即退出。它先检查测试类型和 Node 用例，再构建生产前端，运行 Chrome 场景与 Go vet、全仓测试。`main.go` 嵌入 `frontend/dist`，首次运行 Go 根包测试前需要前端构建。

## 按改动定位失败

| 改动 | 缩小复现范围的命令 | 核对什么 |
| --- | --- | --- |
| 类型、排序、计时展示、外观写入 | `npm --prefix frontend test` | 测试样本符合生成的类型，自动记录按本地日期参与排序，零分与未评分可区分 |
| 导入、首页、详情、个人档案 | `npm --prefix frontend run test:ui` | 实际 React 组件、样式和键盘行为。Chrome 使用合成 IPC，可挂起提交、重放旧读取、模拟另一实例删除 |
| 导入事件、生成绑定、重启 | `npm --prefix frontend run test:native` | 实际 Wails、WebKit、Go、SQLite。会打开和自动关闭两个窗口。仅在有桌面的 macOS 开发机验收过 |
| 迁移与受管图片 | `go test -count=1 -v ./internal/library -run HistoricalDirectory` | 历史 v7、v8 目录首开与重开，媒体响应及哈希、档案与时长。保留 [fixture 目录](qa/release-integration-02/evidence/fixtures) |
| 事务、计时、统计与启动状态 | `go test -count=1 ./internal/library ./internal/storage ./internal/launch` | 固定账本、双连接、时钟、检查点、薄查询和完整列表的对照 |
| 历史库与迁移 SQL 行尾 | `node scripts/verify-schema.mjs` | [W1](qa/w1-schema/README.md) 的 LF、CRLF 和混合构建。核对实际嵌入的 SQL、v7/v8 备份与回退、同名结构变更拒绝和引号内字节。只需 Node 和 Go |
| 备份、维护与崩溃恢复 | `go test -count=1 . ./internal/backup` | 维护排空与拒写、租约、强退、归档迁移和缺失活动指针 |

Chrome 失败时，按输出路径用 `cd frontend` 后的 `npx playwright show-trace <trace.zip>` 检查操作和可访问性树。下一次运行会重建 `frontend/test-results`。原生检查通过 Go overlay 将探针装入临时二进制，启动前覆盖 `SHIONARI_DATA_DIR`，调用导入前再核对实际路径。每次进程最多运行 20 秒。若超时，分别检查启动错误、档案事件、页面统计文本与关闭确认。临时目录退出时清理。

## 合并前复验

```sh
scripts/verify.sh --release
```

完整流程包含日常检查，另跑 W1 三组迁移、Go race、宿主生产构建、原生往返、Windows amd64 vet 和交叉编译。它不会生成发行包。记录检出的 SHA、失败用例、修复前后结果和未验边界。Windows 实机按[验收清单](windows-acceptance.md)另行记录。

改动异步流程时，在临时副本重放已知失败时序。先确认错误版本在目标断言处失败，再验证候选版本。UX 改版时可更新交互入口和文案，保留用户能观察到的结果，包括草稿内容、可返回性、失败反馈、重试结果、焦点与选中项。视觉层级、可读性和手感继续由人工评审。参阅[本轮审查与反例](qa/verification-01/README.md)。
