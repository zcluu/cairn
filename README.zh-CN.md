# Cairn

一个自托管的科研工作台：课题、任务、组会、演示、产出，以及正在跑的编码 Agent，都放在同一个地方。

Cairn 是一个 Go 单二进制服务，前端是零构建的多页静态站点，另带一个 Windows 桌面壳（Tauri）和置顶浮窗。

[English](README.md) | 中文

## 功能

- **课题 / 任务**：多条研究线并行，记录阶段、进度、截止日和待办。
- **组会 / 演示**：按组会时段组织 deck，写讲稿，手机当遥控器翻页。
- **产出**：论文、专利、代码、数据集统一归档。
- **Agent 会话**：接入 claude / codebuddy / codex / grok 的 hook，实时显示运行、等待、完成、出错；托盘灯与浮窗同色。
- **文件库**：上传的文件按 SHA 去重，挂在课题或组会下。
- **通知与摘要**：任务到期、组会临近、Agent 结束等规则，可走托盘或邮件。
- **MCP**：内置一个 MCP server，把课题、任务、文件等能力暴露给 Agent。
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

需要 Go 1.22+。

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

前面套一层 Nginx 或 Cloudflare 做 TLS 即可。`/api/agent/hook` 不校验令牌，其余接口都要。
