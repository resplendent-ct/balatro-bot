# 致谢与来源

[返回项目首页](README.md) · [决策原理](docs/design.md) · [验证记录](docs/benchmarks.md)

## 从一局小丑牌开始

感谢 **LocalThunk** 设计并开发 [《Balatro》](https://www.playbalatro.com/)，感谢 **Playstack** 将它[发行给世界各地的玩家](https://store.steampowered.com/app/2379780/Balatro/)。一张牌什么时候该卖，一手能赢的牌要不要拆开，甚至两个小丑牌谁站在左边，都可能改变整局结果。把这些判断一条条写成规则，是开发这个机器人的乐趣所在。

感谢 **Balatro Bot V3 的原始开发者与贡献者**。这份代码给了项目一个能够实际对局、也能反复检验的起点。原有的 Go 模拟器、牌型与计分逻辑、卡牌规则表、出牌与弃牌搜索、商店估值、实机客户端和测试框架，至今仍是当前版本的基础。V4.1.1 的各项改动可以和 V3 在相同模拟编号下逐局比较，也得益于这些工作。

本项目以随源码提供的 《Balatro bot: guide》（Version 3，2026 年 12 月 24 日） 为原始版本依据。该版本没有列出可核实的个人署名，因此在此按项目与版本致谢。文档中的 V3 指这套 Go 机器人。下文的 BalatroBot 是独立开发的游戏接口，两者有各自的贡献。

## 让程序读懂游戏的项目

| 项目与贡献者 | 在这里发挥的作用 |
| --- | --- |
| [Coder / BalatroBot](https://github.com/coder/balatrobot) | 通过本机 JSON-RPC 接口提供游戏状态与操作，让 Go 程序可以在游戏中读牌、出牌、处理卡包和逛商店。 |
| [Steamodded / SMODS](https://github.com/Steamodded/smods) | 提供《小丑牌》的模组框架，负责在运行中加载接口和连接游戏对象。 |
| [Lovely Injector](https://github.com/ethangreen-dev/lovely-injector) | 为基于 LÖVE 的游戏提供运行时 Lua 补丁机制。本项目用它设置独立的机器人存档目录。 |
| [LÖVE](https://love2d.org/) 与 [Lua](https://www.lua.org/) 社区 | 提供游戏运行环境及脚本基础，支撑状态观察、回调和存档隔离。 |
| [Balatro Wiki](https://balatrowiki.org/) 的编辑、校对和社区贡献者 | 原始 V3 指南注明的规则资料来源。牌型、效果与限制条件的整理给模拟和计分实现提供了参考。 |
| [Go](https://go.dev/) 与 [Python](https://www.python.org/) 社区 | 标准库支持本地搜索、测试、进程控制、构建与对照实验，复核时不需要安装训练框架。 |

特别感谢 BalatroBot 上游[模组清单](work/automods/balatrobot/balatrobot.json)列出的五位作者 **S1M0N38、stirby、phughesion、besteon、giewev**，以及参与接口维护、测试和文档编写的其他贡献者。可重复地读取同一局面，让我们得以判断一次停顿究竟发生在出牌决策、界面切换，还是游戏响应上。

## 玩家与测试反馈

特别感谢项目发起人 **[resplendent-ct](https://github.com/resplendent-ct)** 提供原始版本、参与试打并持续反馈。最有用的反馈往往来自具体的一局牌。

- 想自己挑牌组和注，又不想每局重开终端，于是有了选好再接手、出局后继续等待的自选模式。
- 想通关后看看这套阵容究竟能走多远，于是把第 8 底注通关和无尽最终出局分开记录。
- 想知道坏标签值不值得重开，于是把每个放弃的开局也记入成本，保留可选筛选，默认先打第一局。
- 指出中途会停下来，促使我们把暂停、动画、卡包插入、连接中断和动作结果不明分开测试。
- 坚持只使用规则，促使决策依据、对照结果和局限都可以在源码与记录中逐项追踪。

感谢所有愿意描述出错画面、复验特定操作和分享失败对局的玩家。能定位一次错误的失败记录，和一次顺利通关同样有用。

开发中使用 **OpenAI Codex** 辅助实现、排查、测试和整理文档。运行时的出牌、弃牌、购买与开局决策由本地程序完成，没有模型调用。

## 上游代码与本地改动

- **接口来源**　仓库内的 [Lua 适配目录](work/automods/balatrobot/) 基于 [coder/balatrobot v1.5.2](https://github.com/coder/balatrobot/releases/tag/v1.5.2) 的源码归档，对应提交 `9052d76f14723293f6c6b2cecaa791a5c4ae68f3`。归档中的模组清单仍标为 `1.5.1`，这里保留其原始标记。
- **保留声明**　该接口采用 MIT 许可证。原文和版权声明 **Copyright (c) 2025 Coder** 保存在 [LICENSE](work/automods/balatrobot/LICENSE) 中。复制或分发适用代码时请一并保留。
- **本地适配**　裁剪注册的操作，增加独立自动模式的切换确认，补充局次、暂停及结算状态，调整买卖、卡包、出牌和胜利后继续无尽的处理，隐藏请求日志里的会话凭据。改动由本项目维护，遇到适配问题请先在本仓库反馈。
- **外部依赖**　[Lovely v0.10.0](https://github.com/ethangreen-dev/lovely-injector/releases/tag/v0.10.0) 与 [Steamodded 26.1002.0](https://github.com/Steamodded/smods/releases/tag/26.1002.0) 由使用者自行获取，各自的许可与说明见上游项目。仓库只提供配套的[存档隔离补丁](work/automods/isolated/lovely.toml)和启动配置。

《Balatro》的名称、商标和游戏内容归相应权利人所有。本项目为独立的非官方玩家工具，未获得上述项目或公司的官方背书。这里的致谢不代表上游参与了本项目的策略设计或认可测试结论。仓库没有为整个项目另行指定统一开源许可证，接口目录中的 MIT 声明仅适用于其覆盖的代码。
