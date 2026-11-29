# Phase 0.5 技术探针

- [Windows Job Object 验收与 PowerShell 命令](../docs/windows-acceptance.md#01--windows-job-object)
- [Wails Spike 源码及构建命令](wails/README.md)

Windows Job Object 探针沿用 Phase 0 的挂起创建、先分配 Job 再恢复线程路径。x64 主程序和 x86 fixture 使用同一份测试源码。两个可执行文件放在同一目录，目标 Windows 机直接运行 x64 主程序。

在本目录从 macOS 重新生成二者。

```sh
mkdir -p windows
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -c -trimpath -ldflags="-s -w" -o windows/job-probe-x64.exe
GOOS=windows GOARCH=386 CGO_ENABLED=0 go test -c -trimpath -ldflags="-s -w" -o windows/job-fixture-x86.exe
```

验收标准和验证状态见 [Windows 指南](../docs/windows-acceptance.md)与 [验证报告](../docs/phase-0.5-validation.md)。
