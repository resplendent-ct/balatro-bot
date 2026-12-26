# Balatro Bot · 小丑牌纯规则机器人

**V4.1.1**　[实机安装与排障](docs/play.md) · [决策原理与开发](docs/design.md) · [对照实验](docs/benchmarks.md) · [致谢与授权说明](ACKNOWLEDGMENTS.md)

你可以自己挑牌组、选注，点下「开始」后看机器人接手。它会选盲注、出牌或弃牌、逛商店、拆包、使用消耗牌、调整小丑牌顺序，击败第 8 底注的 Boss 后继续打无尽。出局后，下一局由谁来选取决于启动方式。

核心用 Go 编写，通过计分规则、概率抽样和局面搜索做决策。**不使用神经网络，不需要模型文件、云端推理或 API 密钥。** 可以只跑离线模拟，也可以连接自己安装的 Steam 版《小丑牌》。

## 先选一种玩法

三个入口都在 [outputs](outputs/) 里。首次使用需要在仓库根目录构建相应程序。实机启动器适配 **Apple 芯片的 Mac**。

| 想怎么打 | 选择的启动器 | 出局后 |
| --- | --- | --- |
| 我要自己选牌组和注 | [小丑牌自选牌组（实机）.command](outputs/小丑牌自选牌组（实机）.command) | 等你再选，启动器不用重开 |
| 让它自己连打 | [小丑牌全自动（实机）.command](outputs/小丑牌全自动（实机）.command) | 自动开始下一局，优先方格白注，未解锁时尝试红牌组白注 |
| 先看看规则表现 | [小丑牌全自动（离线模拟）.command](outputs/小丑牌全自动（离线模拟）.command) | 在模拟器里连打，不打开游戏 |

> **第一次实机使用建议选自选模式。** 两个实机入口共用独立的 `BalatroBot-Auto` 存档。全自动会优先接着打其中未结束的牌局，包括你在自选模式里留下的那一局。要保留该局，请选「继续」或先备份该独立存档。不要同时打开两个启动器。

## 快速开始

需要 [Go 1.22 或更新版本](https://go.dev/dl/) 和 [Python 3](https://www.python.org/downloads/)（建议 3.11 或更新版本）。构建只用标准库。已下载源码并解压的用户，直接在包含 `build.py` 的目录打开终端即可。

```sh
git clone https://github.com/resplendent-ct/balatro-bot.git
cd balatro-bot
```

### 只跑离线模拟

不用安装 Steam、游戏或模组。以下命令先构建并检查离线程序，再从固定的模拟编号开始打第一局。

```sh
python3 build.py
./work/release-offline-fixed/rules-runner -deck CHECKERED -stake WHITE -runs 1 -seed 69278000 -tags=false
```

想看每一步可以加 `-trace`。想持续运行可以双击离线启动器，或在终端执行以下命令，在终端按 `Control + C` 停止。

```sh
./work/release-offline-fixed/rules-runner -deck RED -stake GREEN -tags=false -runs 0 -interval 700ms
```

### 在 Mac 上玩实机

1. 通过 Steam 安装 [Balatro](https://store.steampowered.com/app/2379780/Balatro/)，确认能正常打开，再退出游戏。
2. 解压 [Lovely v0.10.0](https://github.com/ethangreen-dev/lovely-injector/releases/tag/v0.10.0) 的 Apple 芯片版本和 [Steamodded 26.1002.0](https://github.com/Steamodded/smods/releases/tag/26.1002.0) 源码。仓库已带适配的 BalatroBot 接口。
3. 将下方两个路径改成解压后的实际位置。第一个指向文件，第二个指向直接包含 `version.lua` 的目录。也可以把它们拖进终端。

```sh
python3 build.py --live \
  --lovely "$HOME/Downloads/liblovely.dylib" \
  --smods "$HOME/Downloads/smods-26.1002.0"
```

4. 双击 `outputs` 里的**小丑牌自选牌组（实机）**，或在终端运行以下命令。

```sh
python3 'outputs/小丑牌自选牌组（实机）.command'
```

5. 进入游戏后选好已解锁的牌组和注，点击「开始」或「继续」。看到终端显示「纯规则版正在接手」就可以让机器人操作。出局后回到选局界面，选好下一局再点「开始」。

如果想全程无人操作，先退出之前的游戏窗口，再用 `zsh 'outputs/小丑牌全自动（实机）.command'`。实机模式会加快游戏并关闭该窗口的游戏声音。运行中保留游戏和终端窗口。**按 `Control + C` 停止接手，游戏窗口可以保留。**

[详细安装步骤、存档位置、开局重开设置和中途停顿排查 →](docs/play.md)

## 它怎样做决定

- **出牌时**，先算本手得分和离盲注目标还差多少。再把剩余手数、弃牌次数、补牌机会和 Boss 限制放在一起比较。能直接过关时，优先考虑可靠的出法。
- **进商店时**，同时估计即时得分、成长潜力、利息、卡槽和卖牌代价。例如卖掉信用卡后，下一笔购买必须按新的可用余额重新判断。
- **看不见的牌**按未知牌池处理。模拟器可以生成完整牌序，决策层只按可见信息评估。实机开局不指定种子。
- **切换画面时**，启动器会复查当前牌局和桌面状态。期间如果你暂停、换局或突然弹出卡包，旧动作会被拦下，等状态确认后再决定下一步。

开局标签筛选是可选功能。默认保留第一局。三批方格白注对照中，筛选分别多赢 2 局、多赢 2 局、少赢 6 局，收益不稳定，还会放弃大量开局。自选模式始终尊重你选好的这一局。

## 测试结果怎么看

通关指击败第 8 底注 Boss，之后输在无尽仍算一次通关。下列三批记录各自回答不同问题。

| 想了解什么 | 测试条件 | 结果 |
| --- | --- | --- |
| 策略改动有没有帮助 | 9 种牌组与注组合、5,600 对同编号模拟，不重开 | V3 为 1,166 胜，V4.1.1 为 1,702 胜，通关率从 20.82% 提高到 30.39% |
| 默认离线连打表现如何 | 另取 256 局方格白注，不重开，打到无尽出局 | 通关 239 局（93.36%），最高到达第 14 底注 |
| 实机能否得到相同提升 | 较早的 V3 与 V4.1，46 对完整实机记录 | 分别通关 16 局与 14 局，无法据此确认实机提升 |

**93.36% 只适用于上表那批方格白注模拟。** 游戏的随机数、动画、模组和部分效果与模拟器不同。当前没有足够的 V4.1.1 实机对照样本来估算长期通关率。

运行 `python3 tools/results.py` 可从仓库中的三份 CSV 重算结果。已构建离线版时，`python3 tools/results.py --replay` 可重新打完 256 局并逐局比对。[查看各牌组成绩、样本范围与复核方法](docs/benchmarks.md)。

## 项目导航

| 路径 | 内容 |
| --- | --- |
| [work/v411](work/v411/) | Go 规则、计分、搜索、商店策略、模拟器和实机客户端 |
| [work/offline](work/offline/) | 独立离线入口、测试和构建脚本 |
| [work/opening.py](work/opening.py) · [work/deck_connection.py](work/deck_connection.py) | 开局筛选、隔离存档和自选窗口验证 |
| [work/optional](work/optional/) · [outputs](outputs/) | 实机全自动控制与三个启动入口 |
| [work/automods](work/automods/) | 适配后的 Lua 接口和独立存档补丁 |
| [work/experiments](work/experiments/) · [tools](tools/) | 模拟接口、隐藏信息检查、离线程序审计和数据复核 |
| [docs/results](docs/results/) | 三份离线对照表，仅含模拟配置、编号与数值结果 |

修改策略前建议阅读[开发说明](docs/design.md)。反馈问题时，请说明启动模式、牌组、注、底注、停在哪个界面，以及最后几行脱敏后的提示。请勿附上存档、会话凭据或整份游戏日志。

## 致谢

感谢 **LocalThunk** 创作《小丑牌》，也感谢 **Playstack** 的发行工作。一个看似简单的选择，比如是用最后一次弃牌去追同花，还是留下已经够分的两对，正是这个项目想认真回答的问题。

感谢 **Balatro Bot V3 的原始开发者与贡献者**留下 Go 模拟器、计分逻辑、搜索和实机客户端。感谢 [Coder 和 BalatroBot 贡献者](https://github.com/coder/balatrobot) 提供连接游戏的接口，感谢 [Steamodded](https://github.com/Steamodded/smods)、[Lovely](https://github.com/ethangreen-dev/lovely-injector) 和 [LÖVE](https://love2d.org/) 社区提供运行基础，也感谢 Balatro Wiki 的规则整理者。

特别感谢提出「让我自己选牌组和注」「打完一局先等我」「通关后继续无尽」并参与实际试打的玩家。这些反馈决定了今天保留的两种实机玩法，也让暂停、换局和恢复成为需要单独测试的功能。

[完整致谢、上游贡献者名单、版本来源与许可证 →](ACKNOWLEDGMENTS.md)

本项目是非官方玩家工具，与游戏开发者和发行商没有隶属关系。仓库不包含游戏本体、美术、音乐、个人存档或第三方运行库。
