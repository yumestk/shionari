# 复核步骤与证据口径

[结论](README.md) · [事件文件](evidence/) · [生产版复验方法](../windows-release-1217/reproduce.md)

## 离线复算

从仓库根目录用 Python 3.11+ 运行。只读本目录 JSONL，不访问游戏、数据库或 Windows。

```sh
python3 -B docs/qa/windows-real-1218/verify.py
```

脚本按例对照进程寿命、外部单调钟、窗口、Job 成员数、重启、最终 SQLite 摘录。依次在内存中改坏已结算时长、Job 重开结果和进程寿命，要求分别触发预期错误。离线检查不能独立证明画面内容。标题、错误提示与正常退出确认均为当场观察，按要求不保留截图。记录中的确认标记由执行者在看到标题菜单后、请求关闭前触发，没有记录首次进入标题的精确时间。

## 重新采证

普通用户 Windows x64。先取得该轮具体入口与桌面授权。单执行者控制桌面。禁止把代号视为可执行路径。这里记录实际采证方法，仓库不包含会自动启动私人作品的脚本。

1. 取 [Windows QA 留存产物指纹](../windows-release-1217/evidence/native.jsonl#L1) 中第一项对应的生产版，实测 SHA-256 为 `50fba247ecdf72e5e2d558b2d904187881bc30882cc0e895184d879daf76eb5e`。未给生产版加插桩。用两个文件头读取器核对候选为 I386、PE32、GUI、无 CLR 头。D 的短后缀拼法按唯一语言后缀和随附的启动说明核对，另一补丁程序未运行。A 跳过，B、C 只做文件与风险核查。
2. 复制经授权的单个入口和运行资源，跳过重解析点、已有存档、用户数据、攻略、安装及其他启动程序。游戏资源包原样复制，未打开内部脚本。逐项对比大小，入口核对哈希，工作目录为副本目录。D 复制归档与 HVL，E 使用 NPA 及随附动态库，F 使用主程序、PAC、Movie、子目录 PAC、随附字体文件、BIN、运行库和安装信息数据，未带入已有自定义 DAT、INI、其他启动程序及客户端模拟目录。F 缺件或版本耦合仍可能影响启动。没有用原目录运行来消除这一不确定性。
3. 每例新建进程环境，重定向 USERPROFILE、APPDATA、LOCALAPPDATA、HOMEDRIVE、HOMEPATH、TEMP/TMP、WEBVIEW2_USER_DATA_FOLDER 和 SHIONARI_DATA_DIR。32 位探针在同一环境验证 SHGetFolderPathA、SHGetSpecialFolderPathW 及 SHGetSpecialFolderLocation 配合 SHGetPathFromIDListA 对 Documents、Roaming、Local 的当前路径。九项均须落入临时树。D 在副本生成本地数据，进入管理器对照前把直启产生的临时数据单独保存。E、F 可见隔离树中出现各自应用目录。未读取个人存档或更改系统配置。**环境变量不提供完整沙箱。** 默认目录查询、注册表绝对路径、其他客户端和未观测写入不受此保证。B 静态存在 Shell Folders、AppData 与注册表写接口，旧式 AppData 的实际值未重定向。C 插件导入 SteamAPI_RestartAppIfNecessary 且客户端在运行。二者都是风险线索，不能当作已经发生访问。再测宜使用无私人数据的独立 Windows 用户环境，并预先确认客户端启动边界。
4. 先用 CreateProcess 指定完整路径、相同目录和无额外参数直接启动。再用同一入口做管理器对照。私有桌面经 CreateDesktop 建立，不切换输入桌面。可见对照另获授权。每个管理器案例先用空目录启动应用并正常关闭，只在新建的隔离 SQLite 中为合成作品写入一条启动配置，重新打开核实同一行。经[原生 UI Automation](../windows-release-1217/native.py)调用首页的继续按钮。直启和管理器启动各自等待人工确认标题或异常，游戏经窗口关闭和自带确认退出，错误框选择不重试。没有强杀或尝试替代入口。
5. 直启保留原进程句柄。管理器路径从 running 占位取得根 PID、创建时间和 token，用系统 OpenProcess、GetProcessTimes 和实际镜像复核，持有**进程**句柄至结束。约每 100 ms 采样 WaitForSingleObject、[按 PID 枚举的可见窗口](../../../spikes/windows-lifecycle/lab.py)、递归子进程和临时 Job 查询。每次短开 JOB_OBJECT_QUERY，读取完整成员列表并用 IsProcessInJob 对照活动根，随即关句柄。EMV2 关管理器时停止短开查询，不跨关闭持有 Job 句柄，避免观测者帮助恢复。以进程创建和退出 FILETIME 差计算寿命，另用 time.monotonic 交叉校验。退出后继续观测至少 7 秒，检查已发现的后代是否仍活。这个窗口无法排除采样间隔内的短命进程、外部代理或脱离 Job 的未见后代。
6. 用独立 SQLite 只读连接读状态和各会话，重启应用核对总量、结束原因与占位。宿主退出后再离线执行 quick_check、下列查询和 `SELECT phase FROM launches`。最终快照仅保存差值和枚举，见 [persisted.jsonl](evidence/persisted.jsonl)。

```sql
SELECT s.end_reason,
       s.last_confirmed_at_utc_ms - s.started_at_utc_ms,
       s.closed_at_utc_ms - s.started_at_utc_ms,
       count(p.session_id), sum(p.credited_ms)
FROM play_sessions s LEFT JOIN play_spans p ON s.id = p.session_id
GROUP BY s.id;
```

## 读图例与局限

- 文件首字母为样本，第二个字符 D 表示直启、M 表示管理器。V 表示可见桌面，无 V 表示私有桌面，末位为轮次。EMV2 为中途关闭并重新打开管理器。ED1 初版只采集退出时间，ED2 起增加退出码。
- `t` 为连接观察器起算的单调毫秒。`offset_ms` 为连接时系统 UTC 减进程创建时刻。`life_ms` 为进程句柄的真实寿命，未直接用人工操作耗时推算。`max_gap_ms` 是采样循环最大实际间隔。EMV2 含管理器重开阻塞，最大 941 ms，DD1 连接前有 2,553 ms 盲区。只输出状态变化行。
- `windows` 每项为窗口局部编号、是否类 #32770、宽、高。尺寸是观察器坐标，受 DPI 影响，不能据此判断画面。子进程统计来自 psutil，`job` 为活动列表长度，-1 表示查库时无占位，null 表示未查询或句柄不可得。仅 closed、reopened 的 error 才是实际重开错误码。窗口、Job 和账本分开采样，不构成原子快照。
- `ledger` 各行为相对根创建时刻的会话开始与最后确认毫秒、结束原因、持久化时长。`persisted.jsonl` 的 sessions 字段依次对应上述 SQL 五列。结算时刻可以晚于进程退出，时长按已确认区间计算。对照源码见[生产监视器](../../../internal/launch/service.go)、[计时器](../../../internal/launch/play.go)及[恢复判据](../../../internal/launch/recovery.go)。
- 桌面间比较没有控制所有冷启动、渲染和副本差异。D 直接看到 Direct3D 提示，E 只有行为差异，F 没有获得异常根因。直启和管理器两次的人工等待不同，退出确认框可能占时很长。不能用两次总时长差评价启动性能或推断玩家活跃时间。
