# 海岸线 · Windows 独立体验

本轮验证一条完整旅程。无图入藏、补录、写手记，再从日历或记忆片段找回一本书。代码版本 `663c3edebb010766a2ec16b09373f74ce4934445`，Windows amd64、Go 1.26.12、Node 24.14.0、Edge 和 WebView2。

## 在全新目录复验

在仓库根目录用 PowerShell 运行。构建参数将数据目录和 WebView2 偏好固定在体验程序旁的 `CoastLibrary`。普通构建没有这层隔离。合成库工具拒绝在已有目录中写入。要验空库，可省略生成样本那一行。可选的 `-art` 目录接受自有素材，如 `1-cover.png` 和 `1-background.png`。

```powershell
$dir = Join-Path $env:TEMP ("Shionari-Coast-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $dir -ErrorAction Stop
npm --prefix frontend ci
if ($LASTEXITCODE) { throw "依赖安装失败" }
npm --prefix frontend run build
if ($LASTEXITCODE) { throw "前端构建失败" }
go build -tags production -ldflags="-H windowsgui -X main.coastPreview=isolated" -o "$dir/潮鸣.exe" .
if ($LASTEXITCODE) { throw "构建失败" }
go run ./scripts/coast-fixture -count 360 "$dir/CoastLibrary"
if ($LASTEXITCODE) { throw "样本生成失败" }
& "$dir/潮鸣.exe"
```

## 实测结果

- 先在访客窗口操作第三轮原型，再运行 v8 基线与原生体验程序。应用只使用四幅海岸场景画。三张测试封面和一张横图只在本地样本库，商业游戏图片、原型程序和样本库均未打包。
- 样本最初有 360 部、1,552 条补录和六年日期。测试了无图、仅竖图、有横图，方向键与 End 键到达末部并翻开对应手记。切换余晖和潮线、月汐和破浪、欣赏与漫游，成功从最近十部以外换书，再返回近期。
- 手动添加无路径的《夏空寄来的明信片》，补录 37 分钟，在首页和游玩记录中回读。另将《月曜日の灯台守》标为已通关并写入中文手记。关闭后只读检查主库和手记库，完整性均为 ok，外键检查无问题。主库版本 8、361 部、1,553 条、补录 2,220,000 毫秒，启动配置和自动会话均为零。重启后用 Ctrl+K 搜“末班车”，只命中这本手记。回车翻开确认原文，合书保留查询。
- `node scripts/verify-schema.mjs` 的 LF、CRLF、混合换行三组通过。`go test -count=1 ./...` 全仓通过，含备份、旧库、手记冲突和时长对照。前端 `npm test` 23 项、`SHIONARI_BROWSER=msedge` 下 `npm run test:ui` 14 项通过，包括离线音频信号、漫游居中、空格行为和迟到导入。上述 npm 测试在 frontend 目录运行。
- `npm run test:native` 用独立空库启动两次，检查导入、档案刷新、收藏、手记保存、重启、正文检索和时长。一次与其他测试并行时在 WebView2 初始化日志之前超时，原因未定位。单独重跑和最终版本均通过，未放宽原有 40 秒时限。
- 独立 Codex 复核指出首页拉取完整历史、旧列表覆盖草稿、空格误触主操作、随机范围过窄和手记检索缺失。修复后在实机发现同数量换组没有触发布局，已按书目顺序重新定位并新增居中断言。

## 数据范围与待验项

手记按作品 ID 和创建时间保存在活动库的 `journal.sqlite`，保存前检查原文避免覆盖其他窗口。删除档案会保留独立手记文件。原 v8 备份、恢复和回退不包含手记，恢复后也不会自动关联旧库手记。海岸主题、浏览方式和音量保存在本机 WebView2，原外观设置继续走 v8。体验库只宜放测试内容。

高级管理与备份入口沿用已有界面。未启动真实游戏，未接触个人库，未重做跨构建的完整人工恢复验收。尚需核对扬声器听感、极长单部历史、超大图片和帧耗时。记录页仍按作品读取历史，手记搜索逐条匹配本机正文。当前结果只覆盖这条旅程，既有发布阻碍仍然保留。
