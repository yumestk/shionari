#requires -Version 7.0
param([Parameter(Mandatory)][string]$Destination)

$ErrorActionPreference = 'Stop'
if (-not $IsWindows) { throw '请在 Windows x64 环境中打包' }
$target = [System.IO.Path]::GetFullPath($Destination)
if (Test-Path -LiteralPath $target) { throw '请指定全新的输出目录' }
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    if ((go env GOOS) -ne 'windows' -or (go env GOARCH) -ne 'amd64') { throw 'Go 目标必须为 windows/amd64' }
    $version = (Get-Content -Raw -LiteralPath VERSION).Trim()
    $folder = Join-Path $target 'portable'
    New-Item -ItemType Directory -Path $folder -ErrorAction Stop | Out-Null
    npm --prefix frontend run build
    if ($LASTEXITCODE) { throw '前端构建失败' }
    go build -tags production -ldflags="-H windowsgui -X main.coastPreview=beta" -o "$folder/潮鸣 Beta.exe" .
    if ($LASTEXITCODE) { throw '主程序构建失败' }
    go build -ldflags="-H windowsgui" -o "$folder/潮鸣备份.exe" ./cmd/coast-backup
    if ($LASTEXITCODE) { throw '备份工具构建失败' }
    Copy-Item -LiteralPath 'docs/windows-beta.md' -Destination "$folder/使用说明.md"
    Copy-Item -LiteralPath 'THIRD_PARTY_NOTICES.md','LICENSE' -Destination $folder
    $files = Get-ChildItem -LiteralPath $folder -File
    $files | ForEach-Object { (Get-FileHash -LiteralPath $_.FullName).Hash + '  ' + $_.Name } | Set-Content -LiteralPath "$folder/SHA256SUMS.txt" -Encoding utf8
    $zip = Join-Path $target "Shionari-$version-windows-x64.zip"
    Compress-Archive -LiteralPath (Get-ChildItem -LiteralPath $folder -File).FullName -DestinationPath $zip
    Get-FileHash -LiteralPath $zip
} finally {
    Pop-Location
}
