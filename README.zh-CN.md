# Cairn

一个自托管的科研工作台：课题、任务、组会、演示、产出，以及正在跑的编码 Agent，都放在同一个地方。

Cairn 是一个 Go 单二进制服务，前端是零构建的多页静态站点，另带一个 Windows 桌面壳（Tauri）和置顶浮窗。

[English](README.md) | 中文

## 功能

- **课题 / 任务**：多条研究线并行，记录阶段、进度、截止日和待办。
- **组会 / 演示**：按组会时段组织 deck，写讲稿，手机当遥控器翻页；也能生成六位密钥的分享链接，对方只看到放映页。
- **产出**：论文、专利、代码、数据集统一归档。
- **Agent 会话**：接入 claude / codebuddy / codex / grok 的 hook，实时显示运行、等待、完成、出错；托盘灯与浮窗同色。
- **文件库**：上传的文件按 SHA 去重，挂在课题或组会下。
- **通知与摘要**：任务到期、组会临近、Agent 结束等规则，可走钉钉、邮件或托盘。
- **MCP**：内置一个 MCP server，52 个工具覆盖课题、任务、提醒、组会、日志、演示、文件与 Agent；另有 `cairn-key` 专门管理访问密钥。
- **手机端**：`/mobile` 一页看全局，也能遥控演示。

## 目录

```
main.go                 服务入口
internal/api            HTTP 路由、MCP、SSE
internal/store          SQLite 存储与查询
internal/auth           访问令牌
internal/assets         钩子安装脚本与客户端
web/                    静态站点（多页 + hash 路由）
desktop/                Tauri 桌面壳（前端就是 web/）
build-desktop.sh        便携版 / 安装包构建脚本
design/                 品牌源文件（svg / png）
docs/                   示例文件，例如 idle-quotes.txt
```

## 运行服务

需要 Go 1.25+。

```bash
go build -o researchd .
./researchd -data ./data -addr :20114
```

首次启动会在 `data/` 下生成数据库和 `token.txt`。浏览器打开 `http://127.0.0.1:20114`，用令牌登录。也可以直接用 `?key=<token>` 进入。

常用参数：

| 参数 | 说明 |
| --- | --- |
| `-addr` | 监听地址，默认 `:20114` |
| `-data` | 数据目录，默认 `./data` |

## 桌面端

需要 Rust 与 Node。

```bash
./build-desktop.sh              # 便携版 → dist/Cairn/
./build-desktop.sh --installer  # Windows x64 安装包
```

桌面端可在「设置」里切换本地服务或远程服务。本地模式会拉起同目录的 `researchd`；远程模式只连服务器，不启动本地进程。

安装版的数据目录在 `%LOCALAPPDATA%\com.cairn.desktop`，便携版在程序同目录。

浮窗在空闲且没有会话时，会从当前服务的 `/assets/idle-quotes.txt` 随机取一句。这个文件放在数据目录下，一行一条，改完下一轮刷新就生效，不用重启。示例在 `docs/idle-quotes.txt`：

```bash
cp docs/idle-quotes.txt data/idle-quotes.txt   # 第一次
$EDITOR data/idle-quotes.txt
```

## 接入 Agent 钩子

钩子安装脚本由服务自己提供，不需要令牌：

```bash
# Linux / macOS
curl -fsSL https://your-cairn-host/install.sh | bash

# Windows PowerShell
irm https://your-cairn-host/install.ps1 | iex
```

默认连脚本所在的这台服务；也可以显式指定：

```bash
CAIRN_URL=https://your-cairn-host bash install.sh
```

只装其中几个 harness：

```bash
CAIRN_HARNESS=claude,codex bash install.sh
```

配置目录不在 home 下时，按环境变量定位：`CLAUDE_CONFIG_DIR`、`CODEBUDDY_CONFIG_DIR`、`CODEX_HOME`、`GROK_HOME`。

卸载：

```bash
curl -fsSL https://your-cairn-host/uninstall-hooks.sh | bash
irm https://your-cairn-host/uninstall.ps1 | iex
```

卸载只摘掉带 `rd_hook.py` 的条目，不动你原有的 hooks。

## MCP

安装脚本会为 CodeBuddy（`~/.codebuddy/.mcp.json`）和 Codex（`~/.codex/config.toml`）注册两个 MCP server：

- `cairn` —— 业务桥，52 个工具统一用 `类别_动作` 命名，例如 `task_create`、`meeting_materials`、`deck_slide_write`、`note_append`。
- `cairn-key` —— 专门检查、写入、轮换和验证访问密钥。

客户端配置里不放令牌。两个 server 都从安装脚本生成的 `~/.cairn/hook.json` 读 `url` 和 `token`。要设置或轮换密钥，用 `cairn-key`，或者从网页「设置 → 访问令牌」复制。令牌轮换后旧值在所有端同时失效。

旧工具名（`guide`、`log_append`、`list_items`、`download_period` 等）仍作为别名可用。新会话先调一次 `sys_guide`，它会说明这套工具怎么配合。

## 部署

Cairn 是一个常驻进程，放到 systemd 里即可：

```ini
[Unit]
Description=Cairn
After=network.target

[Service]
User=www
WorkingDirectory=/srv/cairn
ExecStart=/srv/cairn/researchd -addr 127.0.0.1:20114 -data /srv/cairn/data
Restart=always

[Install]
WantedBy=multi-user.target
```

可用 Nginx 或 Cloudflare 提供 TLS。登录、静态资源、安装脚本和分享页允许公开访问；分享页用六位密钥自行校验并限制错误次数，关闭分享或密钥过期后立即失效。上传接口可使用签名票据代替访问令牌。`/api/agent/hook` 目前接受无令牌上报，应限制在可信网络内，不要直接暴露到公网。其他业务 API 需要访问令牌。
