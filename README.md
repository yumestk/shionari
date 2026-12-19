<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/readme/tide.webp">
    <img src="docs/readme/amber.webp" width="100%" alt="潮鸣 Shionari · Some stories never leave us.">
  </picture>
</p>

<p align="center">
  <strong>潮鸣是一款本地优先的 Galgame 管理器。</strong><br>
  把通关那晚想说的话，写进手记。
</p>

<p align="center">
  <a href="#windows-beta">构建 Windows Beta</a> · <a href="docs/windows-beta.md">升级与备份</a> · <a href="https://github.com/yumestk/shionari/issues">反馈</a>
</p>

![破浪首页。左侧选中《海风投递所》，右侧是封面、游玩时长和启动设置。](docs/readme/surf.webp)

## 今晚，接着玩哪一部？

用方向键翻看最近玩过的作品，选好就点「继续故事」。想换换口味，点「随机漫游」，从整个游戏库里抽一排出来。

切到「月汐」，海面上就有了书封的倒影。按 <kbd>V</kbd> 换一片天色，按空格收起界面。想听海浪，去偏好设置里打开环境声。

<p align="center">
  <picture>
    <source media="(prefers-reduced-motion: reduce)" srcset="docs/readme/moon.webp">
    <img src="docs/readme/journal.webp" width="100%" alt="月汐模式下左右翻看书封，从潮线切到余晖，再翻开《海风投递所》的手记。">
  </picture>
</p>

## 只记得那封信上的邮戳

> 二周目才发现，第一封信上的邮戳，就是今天。
>
> 去年打到这里的时候，我还在想，明年夏天也太远了吧。

忘了游戏名也没关系。按 <kbd>Ctrl</kbd> + <kbd>K</kbd>，搜手记里写过的「邮戳」，就能找回《海风投递所》。

还记得是哪天玩的？去「足迹」里选中那一天。明信片上印着作品名和当天的游玩时长，点开就能重读手记。

![余晖下的足迹日历。选中 12 月 19 日，《海风投递所》的明信片上记着那天玩过的 1 小时 21 分钟。](docs/readme/calendar.webp)

<sub>演示中的作品和记录均为虚构。静态截图来自 Windows，动图录自使用模拟数据的前端。《海风投递所》封面由 AI 生成，其余书封由潮鸣用内置海岸图绘制。</sub>

## Windows Beta

**0.1.0-beta.1** 需要 Windows x64 和 WebView2。目前需从源码构建，[Releases](https://github.com/yumestk/shionari/releases) 里的旧预览版与上图不同。

安装 Go 1.26 或更高版本、Node.js 24 和 PowerShell 7。在仓库首页点 **Code → Download ZIP** 并解压。在含有 `go.mod` 的目录打开 PowerShell 7，运行以下命令。输出目录 `out` 必须是新目录。

```powershell
npm --prefix frontend ci
./scripts/build-coast-beta.ps1 `
  -Destination "$PWD/out"
```

已有海岸线体验库？**先看[升级说明](docs/windows-beta.md)**。升级时如果出现「创建收藏馆」，选「否」，检查程序所在目录。

### 第一次打开潮鸣

打开 `out/portable` 里的 **潮鸣 Beta.exe**，确认创建空收藏馆。

1. 点右上角 **＋**，选 **手动添加**。只填作品名就能保存。回到首页点 **翻开手记**，写下第一句。
2. 在首页点 **设置启动路径**，选好游戏的 EXE，保存后点 **开始故事**。也可以在添加时点 **选择本地 EXE**，让潮鸣用目录名或文件名线索联网查询 VNDB。
3. 游玩时让潮鸣保持运行或最小化。自动计时跟随关联进程，可能包含停留在标题画面的时间。以前玩过的时长可以在手记的 **游玩记录** 里补录。

要备份手记，请退出游戏和潮鸣，运行 **潮鸣备份.exe**。[完整备份](docs/windows-beta.md#备份与恢复)包含手记，内置的游戏库 ZIP 不含手记。游戏本体和存档请另行备份。

## 参与开发

潮鸣使用 Go、Wails 3、React、TypeScript 和 SQLite。可以从[桌面入口](main.go)读起，或直接看[首页](frontend/src/coast/Coast.tsx)、[手记](frontend/src/coast/Journal.tsx)和[游玩记录](internal/library/play.go)。

[本地验证](docs/verification.md) · [隔离样本库](docs/qa/coast-windows.md) · [MIT 许可](LICENSE) · [第三方声明](THIRD_PARTY_NOTICES.md)
