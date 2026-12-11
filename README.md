# Cairn

A self-hosted research workbench: projects, tasks, lab meetings, decks, outputs, and the coding agents you have running — all in one place.

Cairn is a single Go binary serving a zero-build, multi-page static site, with an optional Windows desktop shell (Tauri) and an always-on-top overlay.

English | [中文](README.zh-CN.md)

## Features

- **Projects / tasks** — run several research threads in parallel with stage, progress, due dates and to-dos.
- **Meetings / decks** — build decks per meeting slot, write speaker notes, use your phone as a clicker; share a deck with a six-digit key and a read-only presentation page.
- **Outputs** — papers, patents, code and datasets in one index.
- **Agent sessions** — hooks for claude / codebuddy / codex / grok, showing running, waiting, done and error in real time; tray light and overlay share the same color.
- **File library** — uploads deduplicated by SHA and attached to a project or meeting.
- **Notifications and digests** — rules for due tasks, upcoming meetings, finished agents; delivered via DingTalk, email or tray.
- **MCP** — a built-in MCP server with 52 tools across projects, tasks, reminders, meetings, notes, decks, files and agents; a companion `cairn-key` server manages the access key.
- **Mobile** — `/mobile` gives a one-page overview and deck control.

## Layout

```
main.go                 service entry point
internal/api            HTTP routes, MCP, SSE
internal/store          SQLite storage and queries
internal/auth           access token
internal/assets         hook installer scripts and client
web/                    static site (multi-page + hash routing)
desktop/                Tauri shell (uses web/ as its frontend)
build-desktop.sh        portable / installer build script
design/                 brand sources (svg / png)
docs/                   sample files, e.g. idle-quotes.txt
```

## Run the service

Requires Go 1.25+.

```bash
go build -o researchd .
./researchd -data ./data -addr :20114
```

The first start creates the database and `token.txt` under `data/`. Open `http://127.0.0.1:20114` and sign in with the token, or go straight to `?key=<token>`.

| Flag | Description |
| --- | --- |
| `-addr` | listen address, default `:20114` |
| `-data` | data directory, default `./data` |

## Desktop

Requires Rust and Node.

```bash
./build-desktop.sh              # portable build → dist/Cairn/
./build-desktop.sh --installer  # Windows x64 installer
```

Settings let you switch between a local service and a remote one. Local mode starts the bundled `researchd`; remote mode only talks to the server.

Installed builds keep data in `%LOCALAPPDATA%\com.cairn.desktop`; the portable build keeps it next to the executable.

When idle with no sessions, the overlay picks a random line from `/assets/idle-quotes.txt` on the current server. The file lives in the data directory, one line per quote; edits apply on the next refresh without a restart. A sample is in `docs/idle-quotes.txt`:

```bash
cp docs/idle-quotes.txt data/idle-quotes.txt   # first time
$EDITOR data/idle-quotes.txt
```

## Agent hooks

The service serves its own installer scripts. No token needed:

```bash
# Linux / macOS
curl -fsSL https://your-cairn-host/install.sh | bash

# Windows PowerShell
irm https://your-cairn-host/install.ps1 | iex
```

The scripts default to the host they were served from. To point them elsewhere:

```bash
CAIRN_URL=https://your-cairn-host bash install.sh
```

Install only some harnesses:

```bash
CAIRN_HARNESS=claude,codex bash install.sh
```

When a harness keeps its config outside home, hooks follow its own environment variable: `CLAUDE_CONFIG_DIR`, `CODEBUDDY_CONFIG_DIR`, `CODEX_HOME`, `GROK_HOME`.

Uninstall:

```bash
curl -fsSL https://your-cairn-host/uninstall-hooks.sh | bash
irm https://your-cairn-host/uninstall.ps1 | iex
```

Uninstalling only removes entries containing `rd_hook.py`; your own hooks are untouched.

## MCP

The installer registers two MCP servers for CodeBuddy (`~/.codebuddy/.mcp.json`) and Codex (`~/.codex/config.toml`):

- `cairn` — the business bridge: 52 tools named `category_action`, e.g. `task_create`, `meeting_materials`, `deck_slide_write`, `note_append`.
- `cairn-key` — check, set, rotate and validate the access key.

Neither client config contains the token. Both servers read `url` and `token` from `~/.cairn/hook.json`, which the installer creates. To set or rotate the key, use `cairn-key`, or copy it from **Settings → Access token** in the web UI. Rotating the token invalidates the old one everywhere.

Old tool names (`guide`, `log_append`, `list_items`, `download_period`, …) still work as aliases. `sys_guide` explains how the tools fit together and is a good first call in a new session.

## Deployment

Cairn is a long-running process; run it under systemd:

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

Put Nginx or Cloudflare in front for TLS. Login, static assets, installer downloads and share pages are public. Share pages validate a six-digit key themselves and throttle failed attempts; revoking the share or letting the key expire invalidates the link immediately. The upload endpoint accepts a signed ticket instead of the access token. `/api/agent/hook` currently accepts reports without a token; keep it behind a trusted network boundary rather than exposing it publicly. Other application APIs require the access token.
