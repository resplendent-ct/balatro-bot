# 安装、选牌组与排障

[项目首页](../README.md) · [运行原理](design.md) · [测试数据](benchmarks.md)

## 准备工作

下文命令都在仓库根目录运行。用 Git 克隆时需要当前账号有仓库访问权限。如果只在浏览器里登录了 GitHub，可以在仓库页面选择 **Code → Download ZIP**，解压后在终端输入 `cd `，把解压出的文件夹拖进终端，按回车。运行 `ls` 应能看到 `build.py`、`work` 和 `outputs`。

| 组件 | 用途 | 本次复核使用的环境 |
| --- | --- | --- |
| [Go](https://go.dev/dl/) | 编译策略程序和模拟器 | 模块要求 1.22 或以上，本次使用 1.26.10 |
| [Python](https://www.python.org/downloads/) | 构建、启动和复核 | 建议 3.11 或更新版本，本次使用 3.14.6 |
| macOS 和 Apple 芯片 | 使用两个实机入口 | `uname -m` 应显示 `arm64` |
| [Steam 版《Balatro》](https://store.steampowered.com/app/2379780/Balatro/) | 实机模式的游戏本体 | 默认 Steam 资料库位置 |
| [Lovely v0.10.0](https://github.com/ethangreen-dev/lovely-injector/releases/tag/v0.10.0) | 加载独立存档补丁与模组 | macOS Apple 芯片版的 `liblovely.dylib` |
| [Steamodded 26.1002.0](https://github.com/Steamodded/smods/releases/tag/26.1002.0) | 加载游戏接口 | 解压后含 `version.lua`、`config.lua`、`src`、`lovely` 的目录 |

没有额外的 pip 依赖。仅模拟时只需要前两项。当前实机脚本使用 macOS 的进程、窗口归属和动态库加载方式。没有验证 Windows、Linux 或 Intel Mac 的实机启动。游戏版本、框架或第三方模组改变后需要重新确认接口兼容性。

## 安装与更新

### 离线程序

```sh
go version
python3 --version
python3 build.py
./work/release-offline-fixed/rules-runner -runs 1 -seed 69278000 -tags=false
```

构建会从策略源码中去掉实机入口、网络客户端、模拟服务和断线恢复模块，运行单元测试，再检查源码及依赖。成功后会看到 `rules-runner` 和 `PASS`。离线程序的启动横幅沿用了 V4.1 系列名称，构建脚本实际取用 `work/v411` 中的 V4.1.1 策略源码。独立运行时不会启动游戏，不读取存档，也不需要本机监听端口。

### 实机程序

1. 确认 Steam 版能正常运行后退出游戏，先备份重要进度。不要在日常存档中试装这套接口。
2. 从表格里的项目发布页下载依赖并各自解压。Lovely 选 `aarch64-apple-darwin` 的压缩包，Steamodded 可取 `Source code (zip)`。请使用自己信任的来源。
3. 运行下方构建命令。按实际下载位置替换两个路径，保留引号。脚本将这两个依赖复制到当前项目内，不向游戏安装目录写入文件。

```sh
python3 build.py --live \
  --lovely "$HOME/Downloads/liblovely.dylib" \
  --smods "$HOME/Downloads/smods-26.1002.0"
```

**已有依赖时**，以后更新代码只需运行 `python3 build.py --live`。构建程序不覆盖已经安装的第三方依赖。首次安装后应有如下文件。

```text
work/
├── release-v411/balatro-bot-mac-arm64
├── liblovely.dylib
└── automods/
    ├── balatrobot/balatrobot.lua
    ├── isolated/lovely.toml
    └── smods/version.lua
```

适配后的 [BalatroBot 接口](../work/automods/balatrobot/) 随仓库提供。请保留它，单独再装一份同名模组可能造成重复加载。构建过程不会启动游戏。启动器目前查找的可执行文件为

```text
~/Library/Application Support/Steam/steamapps/common/Balatro/Balatro.app/Contents/MacOS/love
```

如果游戏装在另一块硬盘，先从 Steam 的本地文件界面确认这个文件的位置。将[自选入口](../outputs/小丑牌自选牌组（实机）.command)和[全自动入口](../work/optional/实机全自动.py)顶部的 `game` 都改为同一个 `Path("绝对路径")`。不要改动游戏应用包。

## 实机操作

### 每一局我自己选

在 Finder 双击 `outputs/小丑牌自选牌组（实机）.command`，或运行

```sh
python3 'outputs/小丑牌自选牌组（实机）.command'
```

1. 保留终端窗口。在游戏里点击开始游戏，挑选已解锁的牌组与注。翻看不同牌组时不会代你开局。
2. 点击「开始」或「继续」。启动器需要连续两次读到相同且可操作的局面，才会让 Go 程序接手。
3. 通过第 8 底注后继续无尽。出局后，终端提示等待下一局。回到游戏菜单，换牌组、选注，再点「开始」。
4. 想暂时停下可以在游戏里暂停。想自己操作时，先在终端按 `Control + C`。等机器人停止后再动牌。

若重新启动自选入口时已有**由同一目录启动且能核验的独立窗口**，它会尝试重新连接。窗口中若已有活跃牌局，解除暂停后就可能接手该局。想换新局时请先保留进度并确认游戏里的新局选择。普通 Steam 窗口、多个窗口或无法确认归属的窗口不会被接手。

### 让它一直打

先关闭其他实机机器人和游戏窗口，再双击 `outputs/小丑牌全自动（实机）.command`，或运行

```sh
zsh 'outputs/小丑牌全自动（实机）.command'
```

- 独立存档里有可继续的对局时优先续局，保持原牌组与注。
- 没有进行中的对局时，优先方格牌组白注。尚未解锁时尝试红牌组白注。两者都不能用时等待，不会解锁牌组。
- 胜利后继续无尽，最终出局后返回菜单再开一局。终端中的「通关」按第 8 底注 Boss 计算，「重开」单独统计。
- 按 `Control + C` 停止机器人。游戏在独立进程里运行，停止接手后可自行退出游戏。以后从全自动重新启动时，请先关掉旧游戏窗口。

### 存档边界

两个实机模式共享 `~/Library/Application Support/BalatroBot-Auto/`。在 Finder 中按 `Command + Shift + G` 可直接前往。游戏的日常存档目录不作为机器人存档来源。

第一次初始化时，若同级存在通过标记验证的旧机器人目录 `BalatroBot-Local`，只会尝试复制 `settings.jkr`、`1/meta.jkr`、`1/profile.jkr`，不会复制未完局的 `1/save.jkr`。没有旧机器人档时就使用新档，解锁进度可能与日常账户不同。目录已经存在时，程序核对隔离标记，拒绝可疑的符号链接或不匹配的存档目录。

**独立并不意味着每次都回滚。** 新开局、正常结算、连胜中断和快速重开都会影响这份机器人存档。想保留某局，请在游戏完全退出后把整个 `BalatroBot-Auto` 目录备份到其他位置。遇到标记错误时先保留现场，不要删除存档或手工伪造标记。存档隔离依赖补丁正确加载，不应视为 Steam 成就或云同步隔离的保证。

## 可选的开局标签筛选

自选模式和实机续局不会自动筛选。实机全自动新局的默认值为 `SCREEN_TAGS = False`。要试用时，先停止全自动，在 [work/opening.py](../work/opening.py) 中把它改成 `True`，保存并重新启动。改回 `False` 即可关闭，修改这个开关无需重新编译 Go。

| 牌桌情况 | 处理 |
| --- | --- |
| 第一底注小盲注为投资、镭射、代金券或闪箔 | 保留 |
| 第一底注大盲注为投资 | 保留 |
| 两个标签均为支持的已知标签，且以上均不满足 | 允许尝试快速重开，最多 3 次，第 4 个开局保留 |
| 标签未知、已操作、暂停、续局或状态不明确 | 保留或等待确认 |

只在全自动刚发起的普通新局、未出手且游戏确认允许时尝试。实机检查有短暂时限，错过时限会正常打下去。快速重开可能打断该独立档的连胜。[对照结果](benchmarks.md)解释了为什么默认关闭。

## 离线参数

双击离线启动器默认方格白注、连续运行、间隔 700 毫秒、关闭筛选。可直接调用程序精确控制局数。**直接运行程序时默认值不同**，只跑一局，且 `-tags` 默认开启。对照测试时请明确指定开关。

```sh
./work/release-offline-fixed/rules-runner -runs 3 -deck BLUE -stake PURPLE -seed 1234 -tags=false
./work/release-offline-fixed/rules-runner -runs 1 -seed 1234 -trace -tags=true
./work/release-offline-fixed/rules-runner -runs 10 -tags=false -json > runs.jsonl
```

| 参数 | 含义 |
| --- | --- |
| `-deck`、`-stake` | 选择模拟牌组与注，名称不区分大小写 |
| `-runs` | 局数，`0` 表示一直打到手动停止 |
| `-seed` | 第一组模拟编号。每组预留连续 4 个编号，下一组从当前组起点加 4 开始。它不能复现同名实机种子 |
| `-interval` | 局间间隔，例如 `700ms` 或 `2s` |
| `-tags=false` 或 `-tags=true` | 保留第一局或启用有限次筛选 |
| `-trace` | 打印每一步决策 |
| `-json` | 每行一个 JSON 对象，与 `-trace` 互斥 |

<details>
<summary>15 种牌组与 8 档注的参数名</summary>

| 牌组 | 参数 | 牌组 | 参数 | 牌组 | 参数 |
| --- | --- | --- | --- | --- | --- |
| 红 | `RED` | 蓝 | `BLUE` | 黄 | `YELLOW` |
| 绿 | `GREEN` | 黑 | `BLACK` | 魔法 | `MAGIC` |
| 星云 | `NEBULA` | 幽灵 | `GHOST` | 废弃 | `ABANDONED` |
| 方格 | `CHECKERED` | 黄道 | `ZODIAC` | 彩绘 | `PAINTED` |
| 浮雕 | `ANAGLYPH` | 等离子 | `PLASMA` | 古怪 | `ERRATIC` |

从白注到金注依次为 `WHITE`、`RED`、`GREEN`、`BLACK`、`BLUE`、`PURPLE`、`ORANGE`、`GOLD`。

</details>

## 中途停了怎么判断

| 终端或游戏中的现象 | 先检查什么 |
| --- | --- |
| 提示等待选择，界面仍停在主菜单 | 自选模式会等你确认。选好后点「开始」或「继续」，退出暂停菜单 |
| 提示「正在等游戏恢复响应」 | 读取临时失败。给游戏一点时间完成商店、胜利结算或卡包动画，保持两个窗口开启 |
| 提示「接手已暂停」 | 上一步可能已执行，程序不会盲目重复买卖或出牌。先看画面是否已变化。需要手动处理时，先按 `Control + C`，处理后再通过自选入口连接 |
| 提示存档不匹配或无法读取 | 保留游戏存档和原目录。退出游戏，检查是否使用了另一份项目目录、移动过存档，或有两个启动器同时运行 |
| 找不到牌组或注 | 独立档可能尚未解锁。自选以游戏实际展示的选项为准 |
| 找不到程序或依赖 | 检查对应的构建命令是否成功、`smods` 是否多套了一层目录、游戏路径是否正确 |
| 双击没有反应、提示权限错误或找不到 Python | 在终端使用本页的 `python3` 或 `zsh` 命令读取错误。若 macOS 拒绝加载动态库，先核对发布来源和处理器架构，不要关闭系统安全保护 |
| 画面快、没有游戏声音 | 实机接口使用快速设置并关闭游戏内音频，便于连续打牌 |

本地日志位于 `work/`。自选对应 `choose-game.log` 和 `choose-session-*.log`，全自动对应 `auto-game.log` 和 `auto-session-*.log`。计分差异可能写入 `*-score-differences.jsonl`。这些文件已排除在版本控制之外。反馈时只摘必要的几行，去掉本机路径、种子、端口及会话信息。
