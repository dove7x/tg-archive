# 贡献者 · tg-archive

本文件记录 tg-archive 的作者、前身项目与全部贡献者。**分发的每一份拷贝和修改版都必须保留本文件**，
依据见 [NOTICE](NOTICE) 中依据 AGPL 第 7 条附加的署名条款（[LICENSE](LICENSE) 版权头已引用该文件）。

## 作者与维护者

| 角色 | 人 | 范围 |
|---|---|---|
| 作者 / 维护者 | **emoeem**（emo666，<https://github.com/emoeem>） | 归档系统 `archive/`、Web 控制台、Android 客户端、在线授权体系、部署与构建 |
| 前身维护者 | **ConnectingEveryCorner**（Liam，<https://github.com/connectingeverycorner>） | Telegram 机器人模式 `app/tgbot/`、Fyne 桌面下载端 `app/desktop/` |
| 内核作者 | **iyear**（Junyu Liu，<https://github.com/iyear>） | MTProto 客户端、存储与下载核心 `core/`，`tdl` 命令行框架 |

## 项目历史

```
iyear/tdl                     2022-09-01 → 2026-04-01    947 个提交
  └ connectingeverycorner/telegram-download-bot
                              2026-06-16 → 2026-08-23     20 个提交
      └ emoeem/tg-archive     2026-10-17 → 至今           19 个提交（截至 2026-11-12）
```

- **tdl**：本仓库保留了它的提交历史与 module 路径（`github.com/iyear/tdl`），`tdl` 可执行名也沿用至今。
- **telegram-download-bot**：在 tdl 之上加了 Telegram 机器人服务与 Fyne 桌面下载端。
- **tg-archive**：重写了主体，归档系统、Web 控制台、Android 客户端与授权体系均为本阶段新增；
  前身只保留机器人模式与桌面下载端两处代码。

## 贡献者名单

### tdl 阶段（947 个提交）

| 贡献者 | 提交数 |
|---|---:|
| iyear（Junyu Liu） | 618 |
| XMLHexagram（Hexa） | 10 |
| Aleksandr Razumov | 3 |
| Lenny | 2 |
| SEA | 2 |
| 朱润根 | 2 |
| Benjamin Chris | 1 |
| Dmitrii Shelomentsev | 1 |
| F_TD5X | 1 |
| Jun Zhang | 1 |
| Kris Schneider | 1 |
| Lukáš Koszegy | 1 |
| Matt Robinson | 1 |
| angryPopcorn | 1 |
| powerfulsaber | 1 |
| thekoc | 1 |
| yzewei | 1 |
| 联盟少侠 | 1 |

另有 `dependabot[bot]` 的 298 个依赖升级提交，不计入人类贡献者。

### telegram-download-bot 阶段（20 个提交）

| 贡献者 | 提交数 |
|---|---:|
| Liam（ConnectingEveryCorner） | 20 |

### tg-archive 阶段（19 个提交）

| 贡献者 | 提交数 |
|---|---:|
| emoeem（emo666） | 19 |

## 重新生成本名单

名单按 git 历史分阶段聚合，任何人都可以用下面的命令复核或更新：

```bash
# tdl 阶段（到 Liam 第一个提交之前）
git shortlog -sne --no-merges 98f8c72^
# telegram-download-bot 阶段
git shortlog -sne --no-merges 98f8c72^..0ddae91^
# tg-archive 阶段
git shortlog -sne --no-merges 0ddae91^..HEAD
```

同一人使用多个邮箱或显示名时（iyear / Junyu Liu、XMLHexagram / Hexa、Aleksandr Razumov 的两个邮箱），
上表已合并计数；`git shortlog` 会分行显示，合并时以人为单位相加。

## 代码归属

| 目录 | 来源 |
|---|---|
| `archive/`、`archive/web/`、`webui/` | tg-archive（emoeem） |
| `license/`、`cmd/license*.go`、`scripts/license-tui.sh` | tg-archive（emoeem） |
| `mobile/`、`android/` | tg-archive（emoeem） |
| `deploy/`、`hack/`、`tools/` | tg-archive（emoeem） |
| `app/tgbot/` | telegram-download-bot（ConnectingEveryCorner） |
| `app/desktop/`、`desktop/` | telegram-download-bot（ConnectingEveryCorner） |
| `core/`、`cmd/` 框架、`pkg/` | tdl（iyear 与上表贡献者） |
| `archive/` 内的下载与 MTProto 调用 | 派生自 tdl `core/` |

## 署名要求摘要

- 保留全部版权声明、来源声明、本文件与 [NOTICE](NOTICE)；
- 注明作品基于 tg-archive（emoeem）、telegram-download-bot（ConnectingEveryCorner）与 tdl（iyear）；
- 修改版显著标注"修改版"并写明维护者，不得冒充官方或上述作者的作品；
- 未经书面许可，不得用作者姓名或 tg-archive / TG 归档 的名义宣传或背书修改版。

完整条款见 [NOTICE](NOTICE) 中的 "Additional terms under section 7 of the License"。
