# Wails Phase 0.5 Spike

固定 Wails CLI / Go module / npm runtime 为 v3.1.0，SQLite 驱动为 modernc.org/sqlite v1.56.0。这里的 SQLite 文件只存测试字符串。窗口默认将数据放在系统用户配置目录下，可通过 `GALGAME_SPIKE_DATA_DIR` 覆盖。

## 重新构建 Windows 安装包

以下在装有 Go、Node.js 24 和 NSIS 的**构建机**执行。Wails 自带的 NSIS 模板用来检查当前用户安装、快捷方式、卸载和 WebView2 引导路径。验收机直接使用输出包。

```powershell
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
$cli = Join-Path (go env GOPATH) 'bin\wails3.exe'
New-Item -ItemType Directory -Force frontend/dist, bin | Out-Null
New-Item -ItemType File -Force frontend/dist/.keep | Out-Null
& $cli generate bindings -i -ts
Push-Location frontend
npm ci --no-audit --no-fund
npm run build
Pop-Location
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
go test -v ./...
& $cli generate syso -arch amd64 -icon build/windows/icon.ico -manifest build/windows/wails.exe.manifest -info build/windows/info.json -out wails_windows_amd64.syso
go build -trimpath -tags production '-ldflags=-s -w -H windowsgui' -o bin/wails-spike.exe .
Remove-Item wails_windows_amd64.syso
& $cli generate webview2bootstrapper -dir build/windows/nsis
$exe = (Resolve-Path bin/wails-spike.exe).Path
Push-Location build/windows/nsis
makensis -DWAILS_INSTALL_SCOPE=user -DREQUEST_EXECUTION_LEVEL=user "-DARG_WAILS_AMD64_BINARY=$exe" project.nsi
Pop-Location
```

PowerShell 7.4+ 可以让原生命令的非零退出立即中断。确保 `makensis` 在 PATH。安装包输出到 `bin/wails-spike-amd64-installer.exe`。在 macOS 从本目录验证通用逻辑前，先在 `frontend` 执行 `npm ci --no-audit --no-fund` 和 `npm run build`，再回到本目录执行 `go test -v ./...`。已提交的生成绑定可直接构建前端。

[Wails Windows 打包文档](https://wails.io/guides/build/windows/) · [Wails v3.1.0 源码](https://github.com/wailsapp/wails/tree/v3.1.0/v3) · [SQLite 驱动](https://pkg.go.dev/modernc.org/sqlite@v1.56.0)
