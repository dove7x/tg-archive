# 贡献指南 · tg-archive

欢迎提交 Issue、文档修正、测试与代码。开始之前请先读 [AUTHORS.md](AUTHORS.md)、
[NOTICE](NOTICE) 与 [LICENSE](LICENSE)：这不是一个可以"去署名"的项目，署名是分发的条件。

## 开发环境

| 项 | 要求 |
|---|---|
| Go | 1.26+（`go.mod` / `go.work` 为准） |
| 工作区 | 仓库根目录的 `go.work` 同时包含 `.`、`core`，桌面端另有 `desktop/go.mod` |
| 系统依赖 | Linux 下构建 Fyne 桌面端需要 GLFW/X11 头文件；纯 CLI 与服务端不需要 |
| 外部工具 | `yt-dlp` 仅用于正文外链视频，测试不依赖它 |

```bash
go build -trimpath -ldflags "-s -w" -o tdl .
go test ./archive/... ./license/... ./cmd -count=1     # 与 CI 一致
go vet ./archive/... ./license/... ./cmd
(cd core && go build ./...)
```

Web 前端改动走 `make web`（构建内嵌产物）与 `make web-check`（校验是否同步）；
用户手册改动后必须跑 `tools/gen_help.py`，否则 App 内置说明与 `docs/用户手册.md` 不一致，
CI 的 `--check` 会失败。

## 提交规范

遵循 Conventional Commits，作用域用目录名或子系统：

```
feat(archive): add topic-scoped search
fix(web): keep topic chip selection on reload
docs(readme): describe the tg-archive rebrand
test(store): cover idempotent message writes
```

- 一个提交只做一件事；不夹带无关格式化。
- 涉及行为变更要带测试；`archive/` 的存储与幂等写入路径尤其如此。
- **不要提交**：`tgarchive.db*`、`~/.tdl` 下的任何数据、session 文件、Bot Token、
  授权主密钥、`config.yaml`（用 `config.example.yaml`）。

## 署名与入站许可

提交即表示你同意以下条款：

1. 你的贡献以 **AGPL-3.0** 授权，并同时接受 [NOTICE](NOTICE) 中第 7 条附加的署名条款（[LICENSE](LICENSE) 版权头已引用该文件）；
2. 你保留自己贡献的版权，但同意在分发时保留项目现有的版权声明、来源声明、`NOTICE` 与 `AUTHORS.md`；
3. 你确认该贡献由你原创，或你已获得原作者允许以 AGPL-3.0 提交。

每次提交请带签署行：

```bash
git commit -s -m "fix(archive): ..."
```

`-s` 会追加 `Signed-off-by: Your Name <you@example.com>`，用 `git config user.name` /
`user.email` 配置真实身份。

## 拉取请求

1. 从 `main` 切分支：`feat/<topic>`、`fix/<topic>`、`docs/<topic>`；
2. 本地跑完上面的测试与 `go vet`；
3. PR 描述写清：动机、行为差异、验证方式（命令 + 实际回显）、影响的目录；
4. 涉及 Web UI 的改动附桌面与移动断点截图；涉及归档协议的改动说明幂等键或表结构影响；
5. 不合并会破坏 `(chat_id, message_id)` 幂等写入语义的改动。

## 二次开发与分支

- Fork 与商用允许，但**必须改名并显著标注为修改版**：保留 `LICENSE` 版权头、`NOTICE`、`AUTHORS.md`，
  在 README 顶部写明"基于 tg-archive 的修改版，维护者 XXX"，且不得使用 tg-archive / TG 归档 名义宣传。
- 修改版通过网络对外提供服务时，按 AGPL 第 13 条向使用者提供完整对应源码。
- 若你的改动值得回流，欢迎按上面的流程提 PR；上游会保留你的署名。

## 文档即产物

仓库里的文档不是装饰，几条硬约束：

- `docs/用户手册.md` 是 App 内置说明的唯一真相，改它必须跑 `tools/gen_help.py`；
- CLI 命令、HTTP 端点、环境变量（`TDL_DATA_DIR`、`TDL_MEDIA_THREADS`、`TGA_SESSION_PASSPHRASE`、
  `TGA_NOTIFY_BOT_TOKEN`）在 README 与 `docs/AI-QUICKSTART.md` 中的描述必须与实际代码一致；
- 新增命令时同时更新 README 命令表、`docs/AI-QUICKSTART.md` 决策树与 Web「❓ 说明」弹窗来源。
