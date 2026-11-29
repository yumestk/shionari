# macOS 主开发端交接

## 当前交接 · Phase 2 本地游戏库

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
