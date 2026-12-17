# Phase 7D · Windows QA 交接

固定源码和脚本 [1e59e49d07d0c2c64623205eb239169dab05028e](https://github.com/yumestk/shionari/commit/1e59e49d07d0c2c64623205eb239169dab05028e)。基线 `c8005a7`。此次交接包含 QA 专用可执行文件的构建方法。正式启用 v9、关窗续计和发布均未放行。不要复用已安装版、个人 AppData、游戏原件或存档。真实游戏仅限 QA 已获准的隔离副本和测试账户，记录按样本编号脱敏。

## 在独立 Windows x64 检出执行

使用可交互桌面、PowerShell、Go 1.26+、Node.js 24、npm、Chrome 和 WebView2。先在独立 QA 工作区检出固定 SHA。以下命令使用新的 PowerShell 会话，仅更改本进程环境。保留输出、系统版本、构建工具版本和 EXE 哈希。中途失败即停止该项并保存证据。

```powershell
$ErrorActionPreference = 'Stop'
$source = '1e59e49d07d0c2c64623205eb239169dab05028e'
if ((git rev-parse HEAD) -ne $source) { throw 'Unexpected source revision' }
if (git status --porcelain) { throw 'Use a clean QA checkout' }
function Invoke-ShionariCheck([scriptblock]$Command) {
    & $Command
    if ($LASTEXITCODE -ne 0) { throw "Failed $Command" }
}
$qa = Join-Path ([IO.Path]::GetTempPath()) ('shionari-p7-' + [guid]::NewGuid().ToString('N'))
$env:SHIONARI_DATA_DIR = Join-Path $qa 'library'
New-Item -ItemType Directory -Path $env:SHIONARI_DATA_DIR -Force | Out-Null
Set-Content -Path (Join-Path $env:SHIONARI_DATA_DIR '.shionari-phase7-qa') -Value synthetic -Encoding ascii
$env:GOWORK = 'off'
$env:GOFLAGS = ''
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
go version
node --version
Invoke-ShionariCheck { npm --prefix frontend ci }
Invoke-ShionariCheck { npm --prefix frontend test }
Invoke-ShionariCheck { npm --prefix frontend run build }
Invoke-ShionariCheck { npm --prefix frontend run test:ui -- --workers=1 }
Invoke-ShionariCheck { node scripts/verify-schema.mjs }
Invoke-ShionariCheck { node scripts/verify-schema.mjs --phase7 }
Invoke-ShionariCheck { node scripts/verify-phase7.mjs }
$exe = Join-Path $qa 'Shionari-Phase7-QA.exe'
Invoke-ShionariCheck { go build -tags 'production,phase7qa' -ldflags '-H windowsgui' -o $exe . }
Get-FileHash $exe
$env:APPDATA = Join-Path $qa 'appdata'
New-Item -ItemType Directory -Path $env:APPDATA | Out-Null
Start-Process -FilePath $exe -PassThru
```

[自动入口](../../../scripts/verify-phase7.mjs)先跑候选 vet，Windows 会在临时目录构建 x64 和 x86 夹具，设置 `SHIONARI_FIXTURES` 后执行全仓测试。缺少必测项、跳过非辅助用例或测试失败均阻断。普通 `go test ./...` 可能跳过缺少夹具的测试。Chrome 用模拟 IPC，真实窗口另验。默认构建不带 `phase7qa`，仍使用 v8 与原关窗语义。

## 可重复的桌面正例

在上一步同一 PowerShell 会话中构建独立合成入口。将下列 EXE 作为作品导入，由管理器启动。窗口保持至退出门出现或 180 秒超时。需要复测时使用新的夹具目录。

```powershell
$fixture = Join-Path $qa ('测试 入口-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $fixture | Out-Null
$game = Join-Path $fixture 'Game.exe'
Invoke-ShionariCheck { go build -ldflags '-H windowsgui' -o $game ./cmd/launch-fixture }
Set-Content -Encoding ascii -Path (Join-Path $fixture 'fixture.json') -Value '{"Depth":0,"Seconds":180,"VisibleWindow":true}'
$game
```

确认出现普通窗口和至少一个检查点，记录启动前后身份及入账值，再执行待验操作。以下命令只通知本次合成程序正常结束。

```powershell
$marker = Get-ChildItem -LiteralPath $fixture -Filter 'started-*-0.json' | Select-Object -First 1
$group = (Get-Content -Raw -LiteralPath $marker.FullName | ConvertFrom-Json).Group
New-Item -ItemType File -Path (Join-Path $fixture "release-$group") | Out-Null
```

## 逐项留证

| 项 | 操作 | 通过条件 |
| --- | --- | --- |
| W1 迁移 | 沿用 [W1 历史库步骤](../w1-schema/README.md#windows-复验)。对每份 v7/v8 LF、CRLF 夹具使用独立解包副本，给副本根目录加标记。运行两套行尾矩阵，再用 GUI 预检、恢复、重启并回退。 | 个人档案、原计时、评分、图片和序列一致。每次旧库升级先有可读的 `.shionari-rollbacks` ZIP。用固定 W1 在另一个空库恢复此包，W1 拒绝 v9 包。保留 v9 副本，不能把旧包当作升级后新增记录的无损回退。 |
| 旧写者与崩溃 | 先用 W1 打开同一测试库，候选启动应拒绝升级。关闭 W1 再试。复核 `TestPhase7Cutover` 未领租约的旧连接与原预备语句。另在合成库中测试占位、写锁、ZIP 不可写、硬链接、目录联接点、强退前后重开。 | 旧连接提交前受锁保护，提交后旧 SQL 不能写。故障后重开只能看到完整的旧库或新库。保留原 ZIP，核对七表、外键和完整性。拒绝跨库链接。自动退出测试覆盖 ZIP 发布后和成功开库后，另测系统真实文件锁。 |
| W2 关窗与恢复 | 复测 [E 的 EMV2](https://github.com/yumestk/shionari/blob/b2327a3/docs/qa/windows-real-1218/README.md)。一组按 X，另一组仅强退合成测试管理器，分别保留和丢失原 Job 查询句柄。重开期间记录空档和进程创建时间。 | X 只隐藏，管理器 PID 不变，合格目标继续写点。强退不杀游戏。仅原目标身份和作用域重验成功后从新基点计时，无补记。无法核实则保留占位，禁止误认同名外部进程或直接解锁。已知目标仍活必须拒绝解除。 |
| W3 角色 | 重放 [相同镜像与助手](https://github.com/yumestk/shionari/blob/489da25/docs/qa/windows-lifecycle/README.md)，直启、启动器退出、已确认目标短暂无窗、目标退出助手留存分别记录。复测 D 的 Direct3D 错误框和 F 的短暂失败，分开记录可见桌面与私有桌面。 | 普通直启自动产生检查点。仅错误框、未知后代和助手单独留存不能延时。已绑定游戏暂时无窗仍可计时。出现误认、错误启动仍入账或不支持的正常作品要明确列出。原生子进程用例显式登记了经核验的叶进程，未证明可以自动认出所有启动器。 |
| 停计与竞争 | 同一合成库启动多部作品，分别从设置和托盘退出。启动各阶段的竞态由 `TestPhase7StopAllStages`、`TestExplicitQuitDrainsThenStopsOnce`、`TestPhase7HandoffAndRetarget` 和 `TestPhase7StaleAuthorityCannotSettle` 补充。二次运行同一路径会唤回，不能用它模拟两个写者。 | 一次提交停止当时所有任务。重开仍停，游戏存活，原占位保留到有足够证据。后来新启动有独立计时权。旧请求、旧授权和迟到回执不影响接手者。仅容许未提交尾段损失。 |
| 窗口与资源 | 按[窗口清单](window.md#windows-复验)逐项测试 X、Alt+F4、托盘、二次启动、Explorer 恢复、最小化、外观连调、保存持续失败、跳过本次保存、维护与停计写锁。单独测睡眠并校时。 | 无可信托盘则窗口可见。跳过保存沿用原操作，停计失败保留窗口可重试。无任务时退出并释放租约，仍有占位时允许明确退出。睡眠和时钟异常段不入账，可信样本恢复后继续。 |

从活动代核对账本，已恢复的库可能不在根目录。只读查询时先记录 `PRAGMA user_version`，按作品比较 `v9_launches` 的 stopped、epoch、floor_ms、目标创建时间，`v9_play_sessions` 的开放行、关闭原因，以及按 session_id 汇总的 `v9_play_spans.credited_ms`。总时长还包含手工补录。不要把 running 占位或进程寿命直接当作计时量。

Windows QA 在独立验收分支记录来源 SHA、环境、每例预期和实际、进程及窗口时间线、重开前后账本、回退结果和未复现项，按仓库规则更新自己的 `docs/validation.md`。任何漏测、错误计时、数据不一致或退不出窗口都应保留证据并回传开发端。当前不发布。
