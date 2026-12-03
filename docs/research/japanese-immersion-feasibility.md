# Shionari · 日语沉浸阅读可行性调研

2026-12-03 · 基于 Shionari `390be579` 和下文列出的上游源码快照

**建议先做「用户自行配置的文本工具 + Shionari 并排阅读窗 + 离线查词」。** 游戏继续在原窗口里运行。Shionari 负责把接入的文本关联到用户选定的作品，展示当前句和短历史，并在悬停或点击时提供读音、词形和释义。最值得先验证的是接入和查词是否足够顺手，以及点击阅读区后能否自然回到游戏。

有两个发现直接影响首版范围。LunaTranslator 的原文 WebSocket 确实是公开接口，但只发送经过其处理的纯文本，当前实现还会监听所有 IPv4 接口。**WebSocket 是正式文本接入候选**，采用前需通过网络隔离和协议验证。剪贴板是兼容入口，手动粘贴用于兜底。最贴近 CHAOS;CHILD 体验且值得尝试的路径是**一次性调整已确认的游戏原窗口**，让游戏位于左上、阅读区在旁边。静态布局通过实机验收后，再考虑过渡效果。 [Luna 网络服务文档](https://docs.lunatranslator.org/en/apiservice.html) · [Luna 监听实现](https://github.com/HIllya51/LunaTranslator/blob/24ad4bcb629671a36840b5043310bab2d5205321/src/LunaTranslator/network/server/tcpservice.py#L401) · [Microsoft SetWindowPos](https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-setwindowpos)

本轮阅读了项目协作规范、MVP 范围、架构、技术选型、ADR、竞品调研和 Windows 验收记录，并与当前启动源码对照。下文用**源码确认**、**文档或报告**、**推断**、**待实测**区分证据。建议中的组件和门槛都是本次调研的选择，尚未实测。调研期间工作区保持干净，分支保持 `main`。上游源码只读取到临时目录，本轮未启动游戏、执行进程附加或安装依赖。 [AGENTS.md](../../.codex/AGENTS.md) · [MVP 范围](../mvp-scope.md) · [应用架构](../application-architecture.md) · [技术选型](../technology-selection.md) · [ADR 0001](../adr/0001-desktop-stack.md) · [既有竞品调研](../competitive-analysis.md)

## 1. 产品场景

用户从作品页启动游戏，按需要打开阅读窗。首次使用时，在外部工具里选好正确的对白流，再在 Shionari 里为当前作品接入。平时留在游戏里读和听，碰到妨碍理解的词才移向阅读区。弹窗先给假名和少量释义，可以展开其他义项。用户想留下一句话时再保存，回看上一句也无需打开游戏的 backlog。这个流程同时容纳 Refold 所说的互动式阅读和流畅阅读，界面默认展示原文，查词和保存都由用户发起。 [Refold 沉浸路线](https://refold.la/roadmap/) · [Refold 阅读阶段](https://refold.la/roadmap/phase-2/2c-solidify-your-reading)

Shionari 相比外置查词器最有价值的增量是**作品上下文和较少的操作**。如果用户仍要每次选流、切窗口、手动粘贴，内置查词的收益可能小于直接使用 JL 或 Tomoyo。后续实验应实际比较同样的阅读任务需要多少次操作，而不只比较功能列表。

## 2. 游戏文本接入

以下维护日期来自此次核对的默认分支或发布记录。源码链接固定在对应提交，发布包是否包含同样的能力仍应按实际试验版本复核。

| 方案 | 源码与协议证据 | Shionari 判断 |
|---|---|---|
| **LunaTranslator** · Python/Qt + C++，GPL-3.0。`24ad4bcb`，2026-12-02，版本 `12.1.4.5` | Hook、OCR、剪贴板等进入应用文本管线。Hook 内部按线程选流，多流可以延迟合并。应用进行文本处理、重复与长度判断，再分发原文。对外有剪贴板、原文 WS、译文 WS。HTTP `/api/textinput` 是输入，另有词典、MeCab、OCR 等调用端点。 | **可直接复用**外部采集工具，**需要少量适配**消费输出。用户自行下载、选择输入模式和对白流。剪贴板优先，WS 的网络边界和断线行为需要独立验证。 [发布](https://github.com/HIllya51/LunaTranslator/releases/tag/v12.1.4.5) · [选流与合并](https://github.com/HIllya51/LunaTranslator/blob/24ad4bcb629671a36840b5043310bab2d5205321/src/LunaTranslator/textio/textsource/texthook.py#L775) · [原文分发](https://github.com/HIllya51/LunaTranslator/blob/24ad4bcb629671a36840b5043310bab2d5205321/src/LunaTranslator/LunaTranslator.py#L650) · [HTTP 与 WS 路由](https://github.com/HIllya51/LunaTranslator/blob/24ad4bcb629671a36840b5043310bab2d5205321/src/LunaTranslator/network/server/servicecollection.py#L346) |
| **LunaHook** · C++，按 LunaTranslator 同一快照核对 | 内部 DLL 与宿主通过命名管道传输，`LunaHostDll` 的回调保留 `ThreadParam`，包含进程及线程上下文。当前树有原生宿主 GUI 和剪贴板插件。独立仓库地址查询返回 404。GSM 明确维护了自己的 CLI 分叉，因为当期上游构建已不提供它依赖的 CLI。 | **现阶段不值得实现** DLL、内部命名管道或 CLI 分叉集成。需要带 PID 的文本时，可以将现有宿主的受支持输出作为独立实验，成本包括分版本、位数和打包维护。 [宿主管道](https://github.com/HIllya51/LunaTranslator/blob/24ad4bcb629671a36840b5043310bab2d5205321/src/NativeImpl/LunaHook/LunaHost/host.cpp#L355) · [DLL 回调](https://github.com/HIllya51/LunaTranslator/blob/24ad4bcb629671a36840b5043310bab2d5205321/src/NativeImpl/LunaHook/LunaHost/LunaHostDll.cpp#L26) · [GSM 的 CLI 维护说明](https://github.com/bpwhelan/GameSentenceMiner/blob/d7fecfc7fd4729488583c99cdaf7bc513b9df96e/docs/LUNAHOOK_UPDATES.md#L60) |
| **Textractor** · C++/Qt，GPL-3.0。`df5b830`，默认分支最近提交 2023-08，正式发布 `v5.2.0` 为 2022-01 | 宿主经命名管道得到带 PID 的文本线程，经缓冲和扩展处理后展示。剪贴板扩展只发布选中线程的 `CF_UNICODETEXT`，输出会丢掉 PID。源码另有 UTF-16 CLI，标准输出带 PID、线程信息和文本。Kamite 的 HTTP 发送来自外加扩展。 | **可直接复用**作旧游戏的剪贴板备选。发布包中的 CLI 可用性、分帧以及支持矩阵需要独立验证。默认分支维护稀疏，近期 Issues 仍有兼容反馈。 [发布](https://github.com/Artikash/Textractor/releases/tag/v5.2.0) · [剪贴板扩展](https://github.com/Artikash/Textractor/blob/df5b830d1757a66aa162f8081e99d42c9bd50488/extensions/copyclipboard.cpp) · [CLI 源码](https://github.com/Artikash/Textractor/blob/df5b830d1757a66aa162f8081e99d42c9bd50488/host/CLI/main.cpp) · [游戏崩溃报告](https://github.com/Artikash/Textractor/issues/1338) |
| **Agent** · Electron/Frida，游戏脚本独立维护。应用公开树 `cc12308`，最近提交 2024-04 | 公开应用快照只有 README，说明采用按游戏和平台编写的脚本，并提供命令行。Kamite 消费端源码确认可以连 Agent WS，解析 `copyText` 和 `translate`，原文取 `sentence`。所读消费者未依赖进程身份字段。 | **需要独立技术验证**。适合用户已经用 Agent 跑通的作品，剪贴板或 WS 先按安装版本确认。应用源码、完整协议和授权证据不足以支持代分发。 [Agent 快照](https://github.com/0xDC00/agent/tree/cc12308dc84f1396d9e0f5c5f40820c08fce3c9f) · [独立脚本库快照](https://github.com/0xDC00/scripts/tree/e847940fc6d9f0adc0d91d4bda92a9dcef0dec98) · [Kamite 消费端](https://github.com/fauu/Kamite/blob/4ccbb964c1be044c3530d1b7eb33ad40d6da67c7/src/main/java/io/github/kamitejp/platform/agent/AgentClient.java#L80) |
| **剪贴板** · Windows `WM_CLIPBOARDUPDATE` / `CF_UNICODETEXT` | Luna 和 Textractor 都有可消费的原文输出，JL 展示了 Windows 原生监听。剪贴板是桌面会话共享资源，更新通知没有历史、来源序列或游戏身份。剪贴板 owner 可以为空，即使可读也只指向发布者窗口。 | **需要少量适配**。手动粘贴成本最低。自动接收仅在用户选定作品和来源后开启，跳过启用前已有内容，发布者能可靠识别时可过滤；来源不明时降低自动接入范围。 [Luna 输出](https://github.com/HIllya51/LunaTranslator/blob/24ad4bcb629671a36840b5043310bab2d5205321/src/LunaTranslator/textio/textoutput/clipboard.py) · [JL Win32 监听](https://github.com/rampaa/JL/blob/b6ce75c441d40fe66ee9e4208c036fbcc572bb21/JL.Windows/Interop/WinApi.cs#L329) · [剪贴板监听与所有者语义](https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-addclipboardformatlistener) · [GetClipboardOwner](https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-getclipboardowner) |
| **OCR** · 优先验证外部 Luna 或 GSM | 从指定窗口或对白区域取图后识别。Luna 的 OCR 源可以进入同一原文管线，且有本地 OCR 实现。GSM 提供外部 Hook 与 OCR 的组合。Windows OCR 是另一条本机能力，语言可用性应以设备实际返回为准。 | **可直接复用**外部工具作兜底，识别质量**需要独立技术验证**。先测手动触发和固定对白区域。竖排、描边、ruby、逐字显示、菜单误入、分辨率和 DPI 变化分别验收。 [Luna 区域 OCR 源](https://github.com/HIllya51/LunaTranslator/blob/24ad4bcb629671a36840b5043310bab2d5205321/src/LunaTranslator/textio/textsource/ocrtext.py#L466) · [Luna 本地 OCR 引擎](https://github.com/HIllya51/LunaTranslator/blob/24ad4bcb629671a36840b5043310bab2d5205321/src/LunaTranslator/ocrengines/local.py#L372) · [GSM OCR 实现](https://github.com/bpwhelan/GameSentenceMiner/blob/d7fecfc7fd4729488583c99cdaf7bc513b9df96e/GameSentenceMiner/ocr/gsm_ocr.py) · [Windows OCR 语言能力](https://learn.microsoft.com/ja-jp/uwp/api/windows.media.ocr.ocrengine.availablerecognizerlanguages) |

**Luna WS 的具体边界。** 固定版的 `/api/ws/text/origin` 推送 UTF-8 文本帧，内容是上游处理后且通过筛选的原文。订阅时注册连接，未走历史回放路径。消息没有 PID、作品 ID、流 ID、时间戳或可续传序列。HTTP 端点和 WS 共用同一监听器，设置可以开关服务、改端口和禁用路由，所读握手与路由未见鉴权或 Origin 校验。Shionari 连接 `127.0.0.1` 只限制自己的连接目的地。若将来启用该入口，验收应从另一台机器验证 Luna 服务的实际可达性，并以经过验证的本机隔离条件作为产品前提。慢消费者和大帧也值得测，固定版输出使用队列及单次 socket `send`，源码不足以承诺无损交付。 [服务开关](https://github.com/HIllya51/LunaTranslator/blob/24ad4bcb629671a36840b5043310bab2d5205321/src/LunaTranslator/LunaTranslator.py#L350) · [原文 WS 输出](https://github.com/HIllya51/LunaTranslator/blob/24ad4bcb629671a36840b5043310bab2d5205321/src/LunaTranslator/textio/textoutput/websocket.py) · [握手、发送及监听](https://github.com/HIllya51/LunaTranslator/blob/24ad4bcb629671a36840b5043310bab2d5205321/src/LunaTranslator/network/server/tcpservice.py#L201)

**兼容性取舍。** 采集工具负责旧引擎编码、x86/x64 匹配、权限、选流和引擎差异。工具所称的自动附加通常依赖自己的作品配置，Shionari 启动成功只说明启动链达到自身的条件。遇到字符重复、逐字刷出、姓名与对白分流，先用采集工具的选流和处理规则。安全软件拦截、要求更高权限、附加后游戏异常时，产品降级到用户主动 OCR 或手动粘贴。Issues 中的复现是样本证据，未用于推算覆盖率。 [Luna HOOK 设置](https://docs.lunatranslator.org/en/hooksettings.html) · [Luna 文本处理](https://docs.lunatranslator.org/en/textprocess.html) · [Luna 输入模式问题 #2411](https://github.com/HIllya51/LunaTranslator/issues/2411) · [Windows 进程互操作](https://learn.microsoft.com/en-us/windows/win32/winprog64/process-interoperability)

## 3. 阅读竞品与可复用组件

| 项目 | 确认的实现与维护情况 | 对 Shionari 的价值 |
|---|---|---|
| **Yomitan** · JS 浏览器扩展，GPL-3.0。`dec411c`，2026-11-30 | 页面扫描器从悬停位置取文本，`Translator.findTerms` 查找匹配、处理活用候选，按辞书、词形匹配和频率等排序。词典导入本地数据库后可以断网查词，日英、日语单语和频率取决于所装词典。支持 AnkiConnect。 | **可直接复用**浏览器里的查词体验作基准。另有独立 `yomitan-api` `b8c0123`，通过 native messaging 连接正在运行的扩展，监听 `127.0.0.1:19633`，公开 `/termEntries` 和 `/tokenize`。Go 可做客户端，用户需要浏览器、扩展、词典及原生组件。适合对照或高级选项。 [扫描器](https://github.com/yomidevs/yomitan/blob/dec411cbe08edb82547885aa4f511611006df734/ext/js/language/text-scanner.js) · [匹配与排序](https://github.com/yomidevs/yomitan/blob/dec411cbe08edb82547885aa4f511611006df734/ext/js/language/translator.js#L86) · [词典文档](https://yomitan.wiki/dictionaries/) · [本机 API 源码与安装](https://github.com/yomidevs/yomitan-api/tree/b8c0123d8f29d73d4f3aadac0a9fad0129feed7e) |
| **JL** · C# / WPF，Apache-2.0。`b6ce75c`，2026-11-14 | 剪贴板和 WS 客户端接入，主窗口以鼠标位置查询。`LookupUtils` 从该位置生成候选前缀，进行假名归一、活用还原与词性校验，查询 JMdict、用户导入词典及频率数据。内建 AnkiConnect。 | **可直接复用**为最低成本的 Windows 阅读对照。可借鉴短距离悬停、候选和频率排序。把 JL Core 带进 Go 产品会引入 .NET 部署及规则资源许可核查。 [主窗口接入](https://github.com/rampaa/JL/blob/b6ce75c441d40fe66ee9e4208c036fbcc572bb21/JL.Windows/GUI/MainWindow.xaml.cs#L176) · [查词](https://github.com/rampaa/JL/blob/b6ce75c441d40fe66ee9e4208c036fbcc572bb21/JL.Core/Lookup/LookupUtils.cs#L523) · [支持的词典](https://github.com/rampaa/JL/blob/b6ce75c441d40fe66ee9e4208c036fbcc572bb21/Docs/Supported%20Dictionaries.md) · [Anki 客户端](https://github.com/rampaa/JL/blob/b6ce75c441d40fe66ee9e4208c036fbcc572bb21/JL.Core/External/AnkiConnect/AnkiConnectClient.cs) |
| **Tomoyo** · Tauri / SvelteKit / Rust / SQLite。`c6352e5`，2026-12-03 北京时间，发布版 `v1.5.0` | 用户先选媒体并开始阅读。剪贴板轮询或 WS 客户端将文本送入阅读页，WS 兼容纯文本和 `{text}` 并尝试重连。Rust 侧把 Vibrato 形态分析、规则还原和 JMdict 匹配合起来。文档支持短历史、迷你模式和按媒体保存词与句。 | **可直接复用**作为独立的作品阅读体验对照。尤其值得借鉴媒体关联、选择较短匹配和轻量历史。包元数据和 README 声明 MIT，固定树根未见许可全文，复制源码前需核对项目和 JL/Nazeka 派生规则。 [版本](https://github.com/46daishi/tomoyo/releases/tag/v1.5.0) · [WS 客户端](https://github.com/46daishi/tomoyo/blob/c6352e5e203821fd04db995a6bdb63afefa53f76/src/lib/websocketListener.js) · [分词与调用入口](https://github.com/46daishi/tomoyo/blob/c6352e5e203821fd04db995a6bdb63afefa53f76/src-tauri/src/commands.rs#L49) · [匹配规则](https://github.com/46daishi/tomoyo/blob/c6352e5e203821fd04db995a6bdb63afefa53f76/src-tauri/src/lookup.rs) |
| **MeguLit** · Tauri + JS/Node、C#/C++ 原生桥、Python 形态分析，GPL-3.0-or-later。`a04f4e7`，2026-12-03 | 使用修改过的 LunaHook、原生桥和按游戏构建版本的 The Seed 配置。读取事件进入阅读层，原生窗口桥处理对齐与输入区域。离线 worker 用 SudachiDict Full 返回词形、读音和位置，用 fugashi/UniDic 补充读音与音调信息，项目另有 JMdict 派生数据和 AnkiConnect 实现。 | **可直接复用**其交互作为参照，**现阶段不值得实现**同等级的游戏内阅读层。项目维护专门的引擎/版本适配，甚至有 CHAOS;CHILD 的作品配置。它证明定向优化可行，也展示了适配成本。 [原生文本桥](https://github.com/ilynthn/MeguLit/blob/a04f4e7028a5cc68002273b70f1efd0bd3ce1778/core/hook-native.cjs) · [窗口桥](https://github.com/ilynthn/MeguLit/blob/a04f4e7028a5cc68002273b70f1efd0bd3ce1778/native/GalWindowBridge.cs) · [离线分词](https://github.com/ilynthn/MeguLit/blob/a04f4e7028a5cc68002273b70f1efd0bd3ce1778/core/reading-worker.py) · [CHAOS;CHILD 配置](https://github.com/ilynthn/MeguLit/blob/a04f4e7028a5cc68002273b70f1efd0bd3ce1778/The%20Seed/mages/chaos-child/game.json) · [适配反馈](https://github.com/ilynthn/MeguLit/issues) |
| **GameSentenceMiner** · Electron / TS、Python、原生组件，GPL-3.0。`d7fecfc`，2026-11-29，已有公开正式版 | 主进程按架构选 CLI，处理 UTF-16LE 字节和行边界，再选择和投递文本。服务有纯文本及专用 WS 入口，部分协议需要显式协商快照。浮层在 Electron 装载词典扩展，并切换点透、置顶和交互状态。 | **需要少量适配**才能对接其具体文本协议，值得作为已有 GSM 用户的候选及复杂窗口方案的成本对照。首版可仅复用外部 OCR 和原文输出。 [文本接入](https://github.com/bpwhelan/GameSentenceMiner/blob/d7fecfc7fd4729488583c99cdaf7bc513b9df96e/electron-src/main/ui/texthook.ts#L1110) · [WS 路由及快照](https://github.com/bpwhelan/GameSentenceMiner/blob/d7fecfc7fd4729488583c99cdaf7bc513b9df96e/GameSentenceMiner/web/gsm_websocket.py#L495) · [扩展装载和浮层](https://github.com/bpwhelan/GameSentenceMiner/blob/d7fecfc7fd4729488583c99cdaf7bc513b9df96e/GSM_Overlay/main.js#L3690) |
| **Kamite** · Java + 浏览器前端，AGPL-3.0。`4ccbb96`，最近提交 2025-03 | Textractor 扩展向 `POST /cmd/chunk/show` 发送文本，Agent 走 WS，还支持剪贴板脚本和 OCR。浏览器前端负责阅读和历史，可用浏览器词典扩展。 | **可直接复用**其流程作对照。它证明「采集接入 → 浏览器阅读 → 词典扩展」能分开部署，已有源能被支持也取决于确切的扩展和消息方向。 [Textractor 桥](https://github.com/fauu/Kamite/blob/4ccbb964c1be044c3530d1b7eb33ad40d6da67c7/extra/textractor/src/KamiteSend.cpp#L33) · [阅读历史](https://github.com/fauu/Kamite/blob/4ccbb964c1be044c3530d1b7eb33ad40d6da67c7/src/web/notebook/chunk-history/ChunkHistory.tsx) |

既有竞品 **KoiPage** 还提供了另一条证据。固定快照 `2fd3d3f` 能打包并独立启动 LunaTranslator，同时提供相应源码和清单。既有研究确认到安装与启动边界。本轮关于文本协议的结论来自 Luna 自身源码。 [KoiPage 启动实现](https://github.com/morilove37/KoiPage/blob/2fd3d3f78248bdc1b57d574f9c92004b7afe575e/src-tauri/src/launcher/luna.rs#L351) · [其分发清单](https://github.com/morilove37/KoiPage/blob/2fd3d3f78248bdc1b57d574f9c92004b7afe575e/src-tauri/resources/luna/manifest.json)

## 4. 日语分词、词典和查词设计

日语悬停查词有三个不同问题。**分词**给出可能的边界，**形态还原**提供词典形，**词典匹配**决定显示哪个词条和哪些义项。比如 `公園に行った` 可以分析出 `行っ` 和 `た`，从 `行っ` 查 `行く`。`食べさせられなかった` 涉及活用链，`見た目` 又可能需要跨分词边界命中整个词条。只对每个 token 做精确查询会漏掉这两类常见情况。JL、Yomitan 和 Tomoyo 的候选匹配源码都提供了实践依据。 [Kagome IPADIC 例子](https://github.com/ikawaha/kagome-dict/blob/9a521be947bb872248a98be1e1d819dae3ef3e4f/ipa/README.md) · [JL 候选](https://github.com/rampaa/JL/blob/b6ce75c441d40fe66ee9e4208c036fbcc572bb21/JL.Core/Lookup/LookupUtils.cs#L523) · [Tomoyo 活用用例](https://github.com/46daishi/tomoyo/blob/c6352e5e203821fd04db995a6bdb63afefa53f76/src-tauri/src/lookup_cases.tsv)

| 组件 | 能力与取舍 | 判断 |
|---|---|---|
| **JMdict** | 官方日英及多语词典数据。适合按写法、读音、词性、词条和义项建立本机索引，并保留义项对特定拼写和读音的限制。词条有释义和优先度线索，句中义项仍由读者判断。具体实验固定英语 XML 版本、日期和哈希。官方已有 XML-NG 和兼容输出，首轮选定一种输入。 | **可直接复用数据，需少量索引适配**。首版日英。日语单语释义另需有权使用的词典数据。 [JMdict 项目](https://www.edrdg.org/jmdict/j_jmdict.html) · [XML-NG 说明](https://www.edrdg.org/jmwsgi/web/doc/2026-03-update.html) |
| **Kagome** `8e43454` | 纯 Go。`Tokenize` 提供原文位置，`BaseForm`、`Reading`、`POS` 提供查词线索。先选一个固定辞书比较，建议从 `ipa/v1.2.7` 开始，记录数据体积和专名、口语、长活用链的漏查。其 `Position` 是字节位置，`Start/End` 按 rune 计，React 端要处理 UTF-16 偏移。 | **需要少量适配**，是内置方案的首个候选。精度和包体待测。 [分词入口](https://github.com/ikawaha/kagome/blob/8e4345425ac4ba492d06b0ab91a0392c1361bf10/tokenizer/tokenizer.go#L67) · [词形和读音 API](https://github.com/ikawaha/kagome/blob/8e4345425ac4ba492d06b0ab91a0392c1361bf10/tokenizer/token.go#L229) |
| **Sudachi** `434f31d`，发布 `v0.8.2`，2026-09 | 官方 Java 实现支持 A/B/C 粒度，并暴露词典形、规范形、读音。适合比较复合词和长短候选。实际采用时可评估 Rust 或 Python 路线，仍需单独核查该实现、运行时和辞书资产。 | **需要独立技术验证**。当 Kagome 在目标语料中系统性漏词时再比较。 [Tokenizer](https://github.com/WorksApplications/Sudachi/blob/434f31d8af6ef99eee97c57317e5f097dfdfe561/src/main/java/com/worksap/nlp/sudachi/JapaneseTokenizer.java#L65) · [Morpheme API](https://github.com/WorksApplications/Sudachi/blob/434f31d8af6ef99eee97c57317e5f097dfdfe561/src/main/java/com/worksap/nlp/sudachi/Morpheme.java) · [SudachiDict](https://github.com/WorksApplications/SudachiDict/tree/830bf9e1313f6f75235ba87ee041e144dbcad8c1) |
| **MeCab** `61b90ba` | 成熟 C++ 分析器，CLI/C API 可用。词典形、读音和字段结构依赖 IPADIC、UniDic 等实际辞书。当前所见较新的默认分支变更是 2025-02 的站点更新。接入 Go 会有本地库或子进程、辞书和打包成本。 | **可直接复用作对照**。已有环境可测，首版无须为它单独增加运行时。 [C API](https://github.com/taku910/mecab/blob/61b90ba6e669dc2d7d533d4a80d206f3b31d52b1/mecab/src/mecab.h) · [IPADIC 许可](https://github.com/taku910/mecab/blob/61b90ba6e669dc2d7d533d4a80d206f3b31d52b1/mecab-ipadic/COPYING) |
| **Vibrato** `88ab4ec`，`v0.5.3`，2026-10 | Rust 分析器。`Dictionary::read` 加载编译后的辞书，worker 对输入分词，词性、词形和读音来自辞书特征。Tomoyo 已展示桌面集成。对 Go 的直接集成还要选择 sidecar、FFI 或实际可维护的 WASM 包及数据加载方式。 | **需要独立技术验证**。与 Kagome 成对比较准确率和包体，有差距再承担跨语言部署成本。 [Vibrato 发布](https://github.com/daac-tools/vibrato/releases/tag/v0.5.3) · [worker API](https://github.com/daac-tools/vibrato/blob/88ab4ec74ce2ab416fbc18de3a94f8e9f1fcfc0e/vibrato/src/tokenizer/worker.rs) |

**React WebView 的最小实现。** 原文保留为可选中的纯文本。Go 每句做一次形态分析，返回词形、读音和原文范围。悬停或键盘定位时，先查原形和词典形，再尝试有限长度的相邻字符串候选。排序优先考虑原文匹配跨度、写法和读音、词性相容性、词条优先度及辞书顺序。词条内部保留原有义项顺序和适用条件，允许选短匹配或展开其他解释。首版仅在弹窗提供假名，有准确字词对齐证据后再加全句 ruby。Unicode 测试必须覆盖增补汉字、组合字符、换行和规范化前后坐标。发现系统性的活用漏查后，再比较已有规则组件或分析器。

**AnkiConnect 可行，适合后续。** 固定版 `2e4c81c` 同时保留传统 v6 和新版 `/api/v1`，默认监听 `127.0.0.1:8765`。未来可在用户主动导出时，从 Go 检查版本、牌组、笔记类型和字段，再发送词、假名、原句和作品名。先保存本机词条，Anki 未打开仍能继续阅读。添加请求超时后先核对是否已成功，再决定重试。首版保留本机保存，Anki 放在导出阶段。 [AnkiConnect 接口说明](https://github.com/FooSoft/anki-connect/blob/2e4c81cca9ecbd426545fc8e55736b4ee6c35255/README.md) · [绑定配置](https://github.com/FooSoft/anki-connect/blob/2e4c81cca9ecbd426545fc8e55736b4ee6c35255/plugin/config.json)

## 5. 沉浸式工作台与 Windows 窗口策略

| 方案 | 对原窗口、画面和输入的实际影响 | 建议 |
|---|---|---|
| **A · 用户并排摆放两个窗口** | 游戏窗口和阅读窗各自接收原生输入。阅读窗可移至同屏余下空间或第二屏。固定分辨率游戏只要有容纳空间即可。普通窗口模式最合适，独占全屏在同屏无法并排。 | **可直接复用** Wails 窗口与系统摆放。作为首版默认布局和所有实验的回退。 |
| **B · 显式套用 Win32 静态布局** | `SetWindowPos` 移动和调整真实游戏窗口，原游戏仍接收自己的输入。普通可调窗口值得验证。固定尺寸优先只移动。无边框只有支持窗口大小调整的游戏才尝试。外框大小、客户区大小、引擎渲染比例和鼠标命中都需要分别核对。 | **需要独立技术验证**。初期限定同权限、已核实的窗口化游戏，由用户点一次「并排」和「恢复」。 [SetWindowPos](https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-setwindowpos) · [窗口恢复](https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-setwindowplacement) |
| **C1 · DWM 缩略图或画面捕获** | DWM thumbnail 在顶层目标窗口上合成预览，WGC 提供窗口或屏幕帧，`PrintWindow` 是依赖目标应用渲染的同步拷贝。三者得到的是画面。点击预览没有原游戏的输入语义。WGC 还需要帧传输、呈现及资源回收，WebView2 布局、遮挡、最小化、黑帧和全屏均需测。 | **现阶段不值得实现**为主要阅读模式。如果以后只需左上角查看画面，可先单独试 DWM 预览。 [DWM 缩略图](https://learn.microsoft.com/windows/win32/dwm/thumbnail-ovw) · [WGC](https://learn.microsoft.com/windows/apps/develop/media-authoring-processing/screen-capture) · [PrintWindow](https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-printwindow) |
| **C2 · `SetParent` 重新挂载 HWND** | 真实改变游戏窗口层级。Win32 要调用方处理窗口样式，跨进程 DPI 模式可能被强制重置。原窗口仍由游戏持有，但键盘焦点、鼠标捕获、手柄、弹窗、菜单、Alt+Tab、全屏转换和退出恢复都出现新的兼容面。 | **现阶段不值得实现**。如未来有某个明确支持的引擎，再作为限定样本单独验证。 [SetParent 样式与 DPI 规则](https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-setparent) |
| **D · 轻量悬浮阅读窗** | 移动的是辅助窗。置顶只影响 Z 序。点透时游戏继续接收鼠标，阅读窗则需要切到可交互状态才能悬停查词或点选。点击或主动设焦可能影响会因失焦暂停、静音的游戏。独占全屏可见性依引擎和显示模式。 | 普通置顶窗**需要少量适配**。激活、点透、游戏最小化隐藏和多屏跟随**需要独立技术验证**。优先验证 A 与 B，D 用来补足单屏空间。 [Wails Windows 点透实现](https://github.com/wailsapp/wails/blob/4b454e443f6f11ccb64679c5c3d3f3bf5e6fb440/v3/pkg/application/webview_window_windows.go#L3182) · [前景窗口限制](https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-setforegroundwindow) |

**Wails 能直接管理自己创建的阅读窗。** 项目锁在 v3.1.0 `4b454e4`。固定源码有多窗口、`SetBounds`、`SetAlwaysOnTop`、`SetIgnoreMouseEvents` 和本机窗口句柄。Windows 的隐藏任务栏和不激活是两种行为，Wails 源码特地记录过 `WS_EX_NOACTIVATE` 带来的键盘和点透问题。外部游戏窗口的身份核对、布局和恢复归 Go 的 Windows 原生边界。WebView2 SDK 有扩展装载 API，需要环境显式启用，并为 WebView2 profile 安装扩展。当前 Wails 入口走本地页面和业务绑定，浏览器里已安装的 Yomitan 无法直接成为当前 React 页的功能。 [Wails 窗口 API](https://github.com/wailsapp/wails/blob/4b454e443f6f11ccb64679c5c3d3f3bf5e6fb440/v3/pkg/application/webview_window.go) · [Windows 初始窗口样式](https://github.com/wailsapp/wails/blob/4b454e443f6f11ccb64679c5c3d3f3bf5e6fb440/v3/pkg/application/webview_window_windows.go#L510) · [WebView2 扩展 API](https://learn.microsoft.com/en-us/microsoft-edge/webview2/reference/win32/icorewebview2profile7#addbrowserextension) · [当前应用入口](../../main.go#L55)

**B 的安全恢复决定它能否进入产品。** 在第一次移动前保存原 `WINDOWPLACEMENT`、进程创建时间、窗口身份和显示器信息。按目标屏工作区及游戏实际客户区比例算尺寸，Wails 的逻辑坐标、Win32 矩形和 DWM 可见边框先转换到一致的坐标体系。操作后读回实际客户区，验证引擎接受了布局。结束时仅恢复仍可确认身份、仍处在应用套用布局中的窗口，尊重用户手动拖动或调整。显示器拔出时恢复至可见工作区。管理器崩溃后窗口可能停在调整后的位置，因此启用跨进程自动布局前要验证重开后的恢复提示与身份判定。 [Shionari DPI manifest](../../build/windows/shionari.exe.manifest#L9) · [DPI 虚拟化与窗口边框](https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-getwindowrect) · [多显示器定位](https://learn.microsoft.com/windows/win32/gdi/positioning-objects-on-multiple-display-monitors)

CHAOS;CHILD 式效果可以先用 **B 的静态摆放加阅读窗自身的淡入**近似。连续调整真实游戏窗口会触发游戏自己的调整逻辑，可能重建渲染目标、闪烁或改变输入映射，效果由游戏决定。只有静态模式足够稳、用户确实在意过渡时，才值得对可调整的一小组游戏测连续变化。

## 6. 与现有 Shionari 的集成边界

```text
现有启动服务 → 作品 ID、启动实例、运行状态
                         ↓ 用户打开阅读窗并确认作品与文本来源
外部采集工具 → WebSocket 候选 / 剪贴板 / 手动粘贴 → Go 阅读会话的短历史
                                                   ↓
                                  Wails 事件与状态查询 → React 阅读窗
                                                   ↓
                                Go 本机形态分析和词典 → 可选保存生词
```

- **直接复用作品与运行状态。** 当前 `StartGame` 经 `ReserveLaunch`、挂起创建、Job 归属和激活执行。`library.Launch` 有 `WorkID`、`Token`、根进程 PID 和创建 FILETIME。`play_sessions` 有独立 ID 和 `launch_token`。现有 `launch:changed` 是刷新信号，前端重读 `LaunchStatuses`。状态 DTO 不携带 Job 成员列表，计时服务当前主要观察活动进程数。建议新增一个很窄的读取入口取得指定作品的启动上下文，沿用事件通知后重读的做法。 [启动服务](../../internal/launch/service.go#L124) · [启动身份](../../internal/library/launch.go#L16) · [计时表](../../internal/storage/migrations/005_play_sessions.sql#L1) · [状态订阅](../../frontend/src/useLaunchStatuses.ts#L26)

- **窗口归属和文本归属是两种证据。** 自动布局时，可在 Windows 后端查询指定 Job 成员、枚举目标桌面的顶层窗口，用 PID、创建时间与 Job 成员关系复核，排除启动器、设置窗口和临时对话框。出现在 Job 中的两个合格窗口交给用户确认。剪贴板或 Luna WS 则只能关联到当前用户选定的阅读会话。即使游戏窗口已验证，仍需确认外部工具选中了同一作品的对白流。来源无 PID 时，切作品先停旧接收并清理待处理文本。外部工具确实提供可信 PID 时，才进一步做进程级核验。 [Shionari Windows 进程身份](../../internal/launch/platform_windows.go#L72) · [Job 成员查询](https://learn.microsoft.com/windows/win32/api/jobapi2/nf-jobapi2-queryinformationjobobject) · [EnumWindows](https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-enumwindows) · [窗口 PID](https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-getwindowthreadprocessid)

- **新增轻量阅读会话。** 一个阅读窗在任一时刻只接收一个来源。Go 接收后关联作品、当前接入代次、递增序号和本机接收时间。保留原始字符和换行，只用轻量归一后的文本比较相邻短时重复。相隔较久的同一句、真正的剧情重复、用户明确粘贴仍可保留。逐字增量和 OCR 抖动只有在实测确认来源行为后再做合并。应用保存固定容量的近期原文，过载时丢弃最旧内容并可见地提示跳读。React 重新打开时先读当前快照，再按序号接收更新。外部工具自己的历史由该工具管理。

- **断线只影响辅助阅读。** 外部工具关闭时保留当前句和内存历史，标明已断开。未来 WS 可以在同一次接入内退避重连，界面标出可能漏句。显式停止或切换作品后，旧连接回调、查询回复和排队文本皆按代次失效。窗口消失或 Job 状态不确定时暂停自动归属，已展示的内容仍可查看。当前设计只通过启动服务读取状态，外部进程、词典、窗口和导出都在独立生命周期中。阅读失败、卡顿、断线或计时检查点失败各走自己的处理路径。 [现有观测与结算](../../internal/launch/service.go#L236) · [Job 失联的 Windows 记录](../validation.md#L348)

- **本地数据和隐私。** React 负责文本、定位、弹窗、键盘和交互，Go 负责系统采集、身份、词典查询与持久化。默认完整对白只在内存中驻留。主动保存时才写作品 ID、词典词条或词形、读音、原句和时间，可选附当前可用的游玩会话 ID。词典索引可以单独版本化，便于更新和归属许可。文本用纯文本渲染，日志只记长度、队列状态、延迟和错误类型。剪贴板历史、同步及 Luna 自身的本地历史由各工具控制，启用自动剪贴板时要把覆盖和保留行为说明给用户。外部工具的在线翻译、TTS、OCR 或词典调用也应在它自己的配置中确认关闭，才能验收端到端离线。 [Shionari 数据边界](../application-architecture.md#L9) · [Luna 本机功能与网络端点](https://docs.lunatranslator.org/en/apiservice.html)

这里的首版实现只需一个具体文本接收流程、一个阅读窗和一个本地查词路径。新增通用插件系统对当前风险的帮助很小。

## 7. 许可证与分发

| 对象 | 采用方式及风险 |
|---|---|
| Shionari 与 GPL/AGPL 工具 | Shionari 当前是 MIT。首版让用户从上游独立安装 LunaTranslator、Textractor、Yomitan 等，通过公开协议或剪贴板互操作。若未来复制受 GPL 覆盖的代码、链接库、随包分发二进制或修改分叉，应按实际组合审查相应源码、构建材料、许可和分发义务。进程间通信形态和耦合语义都影响判断。 [Shionari LICENSE](../../LICENSE) · [GPLv3 原文](https://www.gnu.org/licenses/gpl-3.0.en.html) · [GNU 关于聚合和 IPC 的说明](https://www.gnu.org/licenses/gpl-faq.html#MereAggregation) |
| 分词代码与模型 | Kagome 为 MIT，`ipa` 包自身有 MIT 文本且包含上游 IPADIC 数据。MeCab 主体是 GPL/LGPL/BSD 多选。Vibrato 可选 MIT 或 Apache-2.0，预编译辞书逐个核对。Sudachi 使用 Apache-2.0，SudachiDict 的 `LEGAL` 另列 UniDic、NEologd 等来源。采用时按最终分发的字典资产保留公告。 [Kagome](https://github.com/ikawaha/kagome/blob/8e4345425ac4ba492d06b0ab91a0392c1361bf10/LICENSE) · [IPADIC](https://github.com/taku910/mecab/blob/61b90ba6e669dc2d7d533d4a80d206f3b31d52b1/mecab-ipadic/COPYING) · [MeCab](https://github.com/taku910/mecab/blob/61b90ba6e669dc2d7d533d4a80d206f3b31d52b1/mecab/COPYING) · [SudachiDict LEGAL](https://github.com/WorksApplications/SudachiDict/blob/830bf9e1313f6f75235ba87ee041e144dbcad8c1/LEGAL) |
| JMdict、单语词典与其他词汇资源 | EDRDG 对声明所覆盖的 JMdict 成分及派生数据适用 CC BY-SA 4.0。发布转换后的索引时保留来源、版权和适用的共享条款，并区分其他语言及额外数据源。Yomitan/EPWING 是数据形态，某个单语辞书或频率表是否可再分发取决于具体权利。首版只选择来源明确的日英数据。 [EDRDG 许可](https://www.edrdg.org/edrdg/licence.html) · [Yomitan 词典说明](https://yomitan.wiki/dictionaries/) |
| 采到的游戏内容 | 游戏原句、截图和语音的权利随作品及使用方式而异。实验语料用自写文本或可公开使用的素材。真实样本记录作品版本、计数和错误类别，发布证据时省去整段剧本、游戏资源及私人路径。 |

## 8. Windows 实机验证和实验顺序

项目已有合成样本的启动、归属、关窗及结算证据。仓库 Phase 4C 记录中，普通 x86 样本 S1 只通过了资源管理器直接启动基线，S2 在直接启动时已有环境故障。真游戏经 Shionari 启动、归属、计时以及本次提出的文本和窗口能力都需要各自验证。以下是后续实验设计，本轮未执行。 [Phase 4C 记录](../validation.md#L700)

| 优先级 | 实验与投入 | 通过条件与后续决策 |
|---|---|---|
| **1 · 离线查词与阅读体验** | **低。** 用固定的约 100 个手写悬停位置，对比浏览器 Yomitan、JL，以及 Kagome + 同一份 JMdict 的最小阅读页。覆盖动词和形容词活用、复合词、敬语、片假名、专名、短匹配、罕见字和 OCR 错字。 | 记录目标词和词形的 top-1/top-3、遗漏类别、冷启动、热查询到弹窗的 p95、数据大小。可用 **p95 ≤ 120 ms** 作第一轮目标。若关键场景的漏查集中在活用链或长复合词，先拿同一语料比较 Sudachi/Vibrato 或现有活用组件。 |
| **2 · 接收故障与作品串线** | **低。** 用合成发布者模拟剪贴板、逐字文本、重复、回看、跨作品并发、相同 EXE 多启动、断线、突发与旧连接迟到。通过模拟 WS 验证协议形态，工作目录和数据目录均隔离。 | 归错作品为 **0**。开始监听时不回读旧剪贴板，切作品后旧事件不能进入新会话，同一行可在另一剧情位置自然出现。队列有界，断线和超载可见，阅读窗关闭后监听释放，启动与计时回归通过。 |
| **3 · A 的人工体验和 B 的静态窗口探针** | **低至中。** 先摆放 Wails 双窗口，对比用户查词返回游戏所需操作，再用自制 Win32 样本验证单次移动和恢复。覆盖可调窗、固定窗、无边框、多顶层窗、最小化、窗口重建、100%/150%/200% DPI、双屏负坐标及拔屏。 | A 可顺畅阅读。B 仅调整用户确认的目标，客户区比例与输入命中正确，退出可恢复，保留用户手动改动，管理器崩溃后的布局有可恢复路径。任何尺寸或身份不确定的样本退回 A。 |
| **4 · 真游戏与外部工具接入** | **中，后续单独安排。** 先确认游戏可直接启动，再选普通窗口、旧 x86、现代 x64、启动器派生、固定分辨率、无边框和独占全屏样本。优先测试外部 Luna 原文剪贴板，其次测试固定版本 WS 和本地 OCR。 | 按每个游戏及版本记录成功模式、第一次设置操作数、对白准确性、捕获到显示的延迟及焦点行为。至少测两部同时运行、Hook 线程切换、OCR 多行和来源切换。WS 进产品前验证接入范围、端口冲突、断线丢失语义和大帧。OCR 报字符错误、漏行与菜单混入。 |
| **5 · D 浮层，再评估动画** | **中至高。** 只有 A/B 满足功能后仍显著打断阅读时，再测置顶浮层、点透切换、失焦暂停/静音、Alt+Tab、游戏最小化、全屏和手柄。最后才对已通过 B 的游戏对照静态与动态。 | 穿透和交互状态清楚，查词时游戏输入不被误吞，返回游戏可预期。动画若产生明显闪烁、帧时间尖峰、音频中断或恢复失败，保留静态布局。 |

### 建议的未来阅读 MVP

Windows 上从当前作品打开一个**并排阅读窗**。验证通过后以 WebSocket 接收原文，兼容会话内主动开启的剪贴板读取，并提供手动粘贴兜底。显示当前句与短历史，提供离线日英悬停或点击查词、假名、词典形和少量有序释义。允许逐条保存生词与原句。首次接入由用户确认作品和对白流。没有可靠自动来源的游戏依然可手动使用。真实游戏原窗口的静态调整与工作台并排是优先验证的布局。日语单语词典和 Anki 导出等对应实验结果再考虑。

**现阶段不值得自行实现**的部分包括引擎 Hook 和注入链、LunaHost 私有管道接入、OCR 训练及通用识别引擎、自写大规模活用规则、通用词典格式和导入平台、外部 HWND 嵌入、捕获画面的输入转发、跨引擎缩放动画、强制 SRS、整句翻译和大模型功能。

第一轮实验结束后，最重要的决策是内置阅读窗能否以更少操作达到外置工具的查词体验。如果可以，Shionari 已具备承接它所需的作品和启动身份；如果差距主要来自词典质量或游戏窗口兼容性，外部阅读工具仍能先提供可用的阅读路径。

## 9. 用户审阅决策

- 日语沉浸阅读仍不属于 v0.1。
- 优先复用成熟外部文本提取工具。Hook 和 OCR 由外部工具负责。
- Kagome + JMdict 作为首个内置离线查词候选。
- WebSocket 作为正式文本接入候选，需验证网络隔离及协议行为。剪贴板作为兼容入口，手动粘贴作为兜底。
- 未来工作台优先验证真实游戏原窗口的静态调整与辅助窗口并排。HWND 嵌入和画面捕获留在方案对照中。
- 动态缩放仅在静态布局通过真实游戏验证后考虑。
- 所有实验结果必须与正式生产实现区分。
