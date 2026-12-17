#requires -Version 7.3
# Run from a fresh pwsh -NoProfile -File process. No configuration is installed.
param(
    [ValidateSet('direct','exit','background','lost','keeper','pin','gap-lost','gap-held',
                 'whole','first','second','unknown','observer-first')]
    [string[]] $Cases = @('direct','exit','background','lost','keeper','pin','gap-lost','gap-held',
                          'whole','first','second','unknown','observer-first')
)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
if (-not $IsWindows) { throw 'Requires a Windows x64 desktop session' }
Set-Location (Join-Path $PSScriptRoot '../..')
$lab = $PSScriptRoot
$out = (New-Item -ItemType Directory -Path (Join-Path ([IO.Path]::GetTempPath()) ('w23-run-' + [guid]::NewGuid()))).FullName
Write-Host "Local results in $out"
$env:CGO_ENABLED = '0'
$env:SHIONARI_FIXTURES = $out
$env:SHIONARI_DATA_DIR = Join-Path $out 'guard'
$env:WEBVIEW2_USER_DATA_FOLDER = Join-Path $out 'guard-web'
$env:PYTHONUTF8 = '1'
python -B -c 'import psutil, win32gui, win32process, win32service'
if ((gcc -dumpmachine) -notmatch '^x86_64-.*mingw') { throw 'Use x64 MinGW gcc' }
$env:GOARCH = '386'
go build -trimpath -ldflags="-s -w -H windowsgui" -o "$out/launch-fixture-x86.exe" ./cmd/launch-fixture
$env:GOARCH = 'amd64'
go build -trimpath -ldflags="-s -w -H windowsgui" -o "$out/launch-fixture-x64.exe" ./cmd/launch-fixture
go test -count=1 -v ./internal/launch ./internal/library > "$out/baseline.log"
$results = Get-Content "$out/baseline.log"
if ($results -match '^--- SKIP: (?!TestNativeManagerHelper )' -or
    -not ($results -match '^--- PASS: TestNativePlayCheckpoint ') -or
    -not ($results -match '^--- PASS: TestNativeX86 ')) { throw 'Incomplete Windows baseline' }

go build -tags production -ldflags="-H windowsgui" -o "$out/host.exe" "$lab/_host/main_windows.go"
$virtual = Join-Path $PWD 'internal/launch/w23_windows_test.go'
if (Test-Path $virtual) { throw 'Overlay would replace a real file' }
@{Replace=@{$virtual=(Join-Path $lab '_host/pin_windows_test.go')}} | ConvertTo-Json |
    Set-Content -Encoding utf8NoBOM "$out/overlay.json"
go test -c -overlay "$out/overlay.json" -o "$out/pin.exe" ./internal/launch
gcc -Wall -Werror -O2 -mwindows "$lab/_host/relay.c" -o "$out/relay.exe" -luser32
Get-ChildItem $out -Filter '*.exe' | ForEach-Object {
    (Get-FileHash -LiteralPath $_.FullName).Hash + '  ' + $_.Name
} | Set-Content -Encoding ascii "$out/SHA256SUMS"
python -B "$lab/lab.py" "$out/host.exe" "$out/launch-fixture-x86.exe" @Cases |
    Tee-Object -FilePath "$out/replay.jsonl"
if ((Get-Content "$out/replay.jsonl").Count -ne (1 + $Cases.Count)) { throw 'Incomplete observations' }
Write-Host "Completed. Inspect $out/replay.jsonl and $out/baseline.log."
