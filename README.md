<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/readme/tide.webp">
    <img src="docs/readme/amber.webp" width="100%" alt="潮鸣 Shionari · Some stories never leave us.">
  </picture>
</p>

<p align="center">
  <strong>潮鸣是一款本地优先的 Galgame 管理器。</strong><br>
  从这里启动游戏，把通关那晚想说的话写进手记。
</p>

<p align="center">
  <a href="#windows-beta">构建 Windows Beta</a> · <a href="docs/windows-beta.md">升级与备份</a> · <a href="https://github.com/yumestk/shionari/issues">反馈问题</a>
</p>

![破浪首页。左侧选中《海风投递所》，右侧是封面、游玩时长和启动设置。](docs/readme/surf.webp)

## 今晚，接着玩哪一部？

首页摆着最近玩过的作品。用方向键挑一本，或点「随机漫游」，从整个游戏库里抽一排出来。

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

哪天忘了游戏名，按 <kbd>Ctrl</kbd> + <kbd>K</kbd>，搜「邮戳」。手记里写过的字，也能帮你找到这部作品。

还记得是哪天玩的？去「足迹」里选中那一天。明信片上印着作品名和当天的游玩时长，点开就能重读手记。

![余晖下的足迹日历。选中 12 月 19 日，《海风投递所》的明信片上记着那天玩过的 1 小时 21 分钟。](docs/readme/calendar.webp)

<sub>演示使用隔离样本库。作品、手记和游玩记录均为虚构。《海风投递所》封面为本页用 AI 生成，其余书封由潮鸣用内置海岸图绘制。</sub>

## Windows Beta

当前版本为 **0.1.0-beta.1**，面向 Windows x64，需要 WebView2。这个版本还没有公开下载包，[Releases](https://github.com/yumestk/shionari/releases) 里的旧预览版与上图不同。

在 Windows 上安装 Go 1.26 或更高版本、Node.js 24 和 PowerShell 7。在仓库首页点 **Code → Download ZIP**，解压后在仓库根目录打开 PowerShell 7。首次构建前，确认当前目录下还没有 `out` 文件夹。

```powershell
npm --prefix frontend ci
./scripts/build-coast-beta.ps1 -Destination ./out
```

首次使用，打开 `out/portable` 里的 **潮鸣 Beta.exe**，确认创建空收藏馆。已有海岸线体验库的玩家请先看[升级说明](docs/windows-beta.md)。

1. 点右上角 **＋**，选 **手动添加**。填好作品名称就能保存，暂时没有游戏文件也可以写手记。
2. 填好 **启动路径**，就能从首页启动游戏。添加时也可以点 **选择本地 EXE**，让潮鸣用目录名或文件名线索联网搜索 VNDB。
3. 游玩时，让潮鸣保持运行或最小化。计时跟随关联进程，可能包含停留在标题画面的时间。以前玩过的时长可以在手记的 **游玩记录** 里补录。

**想留住手记，请用「潮鸣备份.exe」做完整备份。** 内置的游戏库 ZIP 不含手记。游戏本体和游戏存档需要另行备份。[查看备份与恢复步骤](docs/windows-beta.md#备份与恢复)

## 参与开发

潮鸣使用 Go、Wails 3、React、TypeScript 和 SQLite。桌面入口在 [main.go](main.go)，首页、手记和足迹在 [frontend/src/coast](frontend/src/coast)，作品与游玩记录在 [internal/library](internal/library)。

[本地验证](docs/verification.md) · [Windows 隔离样本库](docs/qa/coast-windows.md) · [MIT 许可](LICENSE) · [第三方声明](THIRD_PARTY_NOTICES.md)
