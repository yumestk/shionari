# 复核 W2 / W3

[研究判断](README.md) · [实验约定](plan.md) · [过程决策](decisions.tsv) · [驱动](../../../spikes/windows-lifecycle/lab.py)

## 从证据复算

只需 Python 3.11+，可在 macOS 从仓库根目录执行。无需安装 Shionari。

```sh
python3 -B spikes/windows-lifecycle/verify.py
```

[复核器](../../../spikes/windows-lifecycle/verify.py)读取[完整 JSONL](evidence/replay.jsonl)，把两个 Win32 进程的创建和退出时刻转换成 UTC 毫秒，对比 SQLite 确认区间落在哪个进程内，检查重新认领的先后、旧检查点、占位和结算顺序。再在内存中分别把新段起点移到重启前、增加 5 秒、把子进程区间移出目标生命期，必须分别命中预期错误。它验证记录的内部一致性。原始 OS 事实需要 Windows 重跑。

## 在 Windows 重放

普通用户的 Windows x64 桌面会话。实测 Windows 11 26H2 26300.10251，PowerShell 7.7，Go 1.26.12，Wails 3.1.0，系统 WebView2，MinGW-w64 GCC 8.1.0，Python 3.13.2、pywin32 310、psutil 7.0.0。需要现有 Go 工具链及模块可用。不要指向真实作品或数据库。脚本不安装工具、不切换输入桌面、不改系统设置。

```powershell
pwsh -NoProfile -File ./spikes/windows-lifecycle/run.ps1
# 把第一行输出的临时目录替换到下行
python -B ./spikes/windows-lifecycle/verify.py '<output>/replay.jsonl'
# 可选，只复现一个分歧
pwsh -NoProfile -File ./spikes/windows-lifecycle/run.ps1 -Cases observer-first
```

[入口脚本](../../../spikes/windows-lifecycle/run.ps1)在独立进程中设置临时环境，构建仓库的 x86 与 x64 [fixture](../../../cmd/launch-fixture)，先跑原有 launch 和 library 测试。检查原生测试实际执行，只允许 TestNativeManagerHelper 作为子进程入口在顶层跳过。[基线日志](evidence/baseline.log)中的 fixture error 是主动注入的写入失败。脚本再从**仓库根模块**编译指定的研究文件，使用 Go overlay 只增加虚拟测试文件。没有替换任何既有源文件。实验文件在 spikes 的独立目录，产品构建不引用它们。

全套约四分钟，依赖缓存、系统负载和 WebView2 冷启动会影响耗时。要求入口与复核器均返回 0。定向重跑只看对应行，复核器会拒绝不完整的集合。产物在新建的临时目录，保留日志和本轮二进制供本机复查。[指纹](evidence/SHA256SUMS)只标识采证时的文件，重新编译特别是 MinGW 链接可能改变哈希。只收录脱敏的时间、PID、判据、日志和哈希，不上传数据库、overlay 路径、令牌、用户配置或可执行文件。

## 观测与可证伪条件

- [Wails 宿主](../../../spikes/windows-lifecycle/_host/main_windows.go)使用生产启动、账本、数据租约和数据库。每例新建临时目录和私有 Win32 Desktop，仅运行合成程序。每次宿主启动使用独立 APPDATA 和 WebView2 配置，重启明确指向同一个临时 SQLite。程序检查绝对路径、隔离目录名和哨兵文件。Python 复用[前轮原生观测函数](../windows-release-1217/native.py)，只读 SQLite，独立持有目标**进程**句柄，按需短开 Job，避免污染“最后句柄关闭”的实验。恢复前后从同库核对原会话和身份。应用崩溃由终止实验宿主模拟，不等价于整机断电。
- 记录中每一会话为 `[写入者 PID, 开始 UTC ms, 最后确认 UTC ms, 结束原因或 null, SUM(credited_ms)]`。时间总计来自持久化的 play_spans。`times`、`created` 为 100 ns FILETIME，换算到 Unix ms 用 `ticks // 10000 - 11644473600000`。`restart_lower_bound` 在创建新进程前由驱动取值。用两个时刻差和句柄存活校验账本，不以 UI 数字为判据。进程存活是这组合成目标的上界，不能证明人一直在玩。
- `exit / background` 通过 PostMessage 发 WM_CLOSE。隐藏期间必须同一窗口、PID 和起始时间，跨一次持久化更新，恢复可见后发明确退出指令。游戏句柄仍未退出，会话必须 manager_closed。显示和退出使用文件门控代替菜单。原型没有测试产品托盘、前端设置保存或系统关机。
- `lost / keeper` 在检查点后强退。两组均核实活的 x86 后代在原 Job 内，只有后一组让驱动跨崩溃持有一个 JOB_OBJECT_QUERY 句柄。重开查询的错误码必须分别为 2 和 0。后一组等新会话建立即释放查询句柄。前者延长观察 6 秒。严禁回写旧时长、抢写或补齐间隙。没有运行后台服务，也没有验证常驻进程的可靠性。
- `direct / pin` 分别以已确认的直启根、已登记的启动树末级作为计时目标。[计时原型](../../../spikes/windows-lifecycle/_host/pin_windows_test.go)经 SyncPlay 取得写权，用真实时钟、650 ms 采样、advancePlay 和 CloseOwnedPlay 落账。直启在首次采样后约 2 秒强退，退出后只从现有 launches 取根身份和 token，第一次重建会话又在检查点后强退。末级实验在原 Job 可查时登记。另启同一路径的无关实例检查登记拒绝，依次改动创建时间一个 tick、路径、确认标志和 token，核对拒绝原因及未变账本。还检查原写入者存活、同时认领及目标已死。JSON 是受控实验输入，不能作为产品信任边界。
- `gap-lost / gap-held` 在 B 创建前强退。驱动要求 A 退出、B 存活，旧凭证必须失效。保留句柄时用 Job 成员列表和 IsProcessInJob 交叉确认 B。不留句柄时只证明本方案缺少原 Job 的核验通道。
- `whole / first / second / unknown / observer-first` 运行[相同镜像接力](../../../spikes/windows-lifecycle/_host/relay.c)。A 与 B 依次显示、销毁、等待至少 5.6 秒、重建和退出。检查窗口消失和重建，且等待段首尾无可见窗口。两者都在原 Job 内，角色由实验外部指定，进程只知道顺序。whole 使用生产 New 自动观测。其余使用真实 Start、重复启动拒绝、保留 Job 和按门控触发的 Statuses，另一个测试进程按指定身份写入。目标在无窗阶段须跨一次检查点，另一进程增长为零。单目标最终计时不得超生命期，短缺须小于 1,750 ms，预算覆盖登记与采样两端，属于本夹具的回归判据。无标签组只验证保守停计的代价。观察先结算组**故意要求**重现超预算损失，否则需要重查反例。两种顺序通过文件控制，均实际写 SQLite，不能从中估算自然发生率。

## 异常与复核边界

1. 初版读到刚创建却尚未建表的 SQLite，触发 `no such table: launches`。增加 sqlite_master 就绪检查后复跑，其他 SQL 错误继续向上抛出。[初测摘录](evidence/pilot.jsonl)只拼接已完成的原始场景行，略去重复构建头。
2. 修正后首次自然调度的第二目标为 PID 8356，FILETIME 134419960194767134 至 134419960269468499，7,470 ms。异常输出记录 `[(29648, 1797522419600, 1797522424804, 'job_empty', 5203)]`。它未通过 1,750 ms 预算。保持预算，改为[强制两种顺序](evidence/order-pilot.jsonl)并在完整重放再验证。结论限于当前代结算语义和跨进程原型，不能据此宣称单实例生产版必丢两秒。
3. 原生实验由一个 Windows 执行者完成，独立性来自外部进程、系统时间和 SQLite 复算。没有跨供应商审阅者。未获真实游戏目录授权，未对真实作品、登录桌面、系统休眠、提权链路或多机分布作判断。项目验收仍需使用[未插桩生产版复验路径](../windows-release-1217/reproduce.md)。
