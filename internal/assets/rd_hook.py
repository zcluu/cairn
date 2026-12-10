#!/usr/bin/env python3
"""rd_hook.py —— Cairn 的 Agent 钩子

两个身份：
  1) 被 Agent 的 hook 调用：`rd_hook.py <harness>`
     从 stdin 读事件 JSON，映射成 work/wait/done/idle，POST 到 /api/agent/hook。
     永远 exit 0，绝不阻塞 Agent。
  2) 安装器：`rd_hook.py install|uninstall|status [--harness ...]`
     把上面的调用写进各 harness 自己的配置，只动自己那条。

支持的 harness：
  claude     ~/.claude/settings.json      事件表是 dict<事件, 组[]>
  codebuddy  ~/.codebuddy/settings.json   同结构，事件多一个 SessionStart
  codex      ~/.codex/hooks.json          独立文件，同结构
  grok       ~/.grok/config.toml          TOML，追加 [[hooks.<事件>]] 块

配置目录可用环境变量覆盖：CLAUDE_CONFIG_DIR / CODEBUDDY_CONFIG_DIR /
CODEX_HOME / GROK_HOME。
"""

import json
import os
import re
import socket
import subprocess
import sys
import urllib.request
from pathlib import Path

MARK = "rd_hook.py"
DEFAULT_URL = "http://127.0.0.1:20114"

# 事件 → 状态。各 harness 事件名基本对齐，没有的事件自然不会被触发。
EVENT_STATE = {
    "SessionStart": "idle",
    "UserPromptSubmit": "work",
    "PreToolUse": "work",
    "PostToolUse": "work",
    "PostToolUseFailure": "err",
    "Notification": "wait",
    "Stop": "done",
    "SubagentStop": "done",
    "SessionEnd": "idle",
}

HARNESS = {
    "claude": {
        "kind": "json",
        "dir": "~/.claude",
        "file": "settings.json",
        "env": ["CLAUDE_CONFIG_DIR"],
        "events": ["UserPromptSubmit", "PreToolUse", "PostToolUse", "Notification", "Stop", "SessionEnd"],
    },
    "codebuddy": {
        "kind": "json",
        "dir": "~/.codebuddy",
        "file": "settings.json",
        "env": ["CODEBUDDY_CONFIG_DIR"],
        "events": ["UserPromptSubmit", "PreToolUse", "PostToolUse", "Notification", "Stop",
                   "SessionStart", "SessionEnd"],
        "extra": {"statusMessage": "Cairn 状态灯"},
    },
    "codex": {
        "kind": "json",
        "dir": "~/.codex",
        "file": "hooks.json",
        "env": ["CODEX_HOME"],
        "events": ["UserPromptSubmit", "PreToolUse", "PostToolUse", "Stop", "SessionStart", "SessionEnd"],
    },
    "grok": {
        "kind": "toml",
        "dir": "~/.grok",
        "file": "config.toml",
        "env": ["GROK_HOME"],
        "events": ["UserPromptSubmit", "PreToolUse", "PostToolUse", "Stop", "SessionStart", "SessionEnd"],
    },
}

PERMISSION_HINT = re.compile(
    r"permission|approv|allow|permit|confirm|authoriz|needs your|"
    r"允许|确认|授权|批准",
    re.I,
)

TOML_BEGIN = "# >>> cairn hooks >>>"
TOML_END = "# <<< cairn hooks <<<"
MCP_TOML_BEGIN = "# >>> cairn mcp >>>"
MCP_TOML_END = "# <<< cairn mcp <<<"


# ---------------------------------------------------------------- 钩子端

def load_cfg(home=None):
    env_url = (os.environ.get("CAIRN_URL") or "").strip()
    if env_url:
        return env_url.rstrip("/"), (os.environ.get("CAIRN_TOKEN") or "").strip()

    base = Path(home).expanduser() if home else Path.home()
    try:
        d = json.loads((base / ".cairn" / "hook.json").read_text(encoding="utf-8"))
        return str(d.get("url") or DEFAULT_URL).rstrip("/"), str(d.get("token") or "")
    except Exception:
        return DEFAULT_URL, ""


def session_name(tool, payload):
    cwd = payload.get("cwd") or os.getcwd()
    project = os.path.basename(str(cwd).rstrip("\\/")) or socket.gethostname()
    return f"{tool} · {project}"[:80]


def session_key(payload):
    """会话身份：优先 session_id；有些 harness 只在 transcript_path 里带。

    没有它就只能按名称认，两个窗口撞同名时会被记成同一段对话，
    缺了它同一段对话又会因为换了来源被记成两条。
    """
    sid = str(payload.get("session_id") or payload.get("thread_id") or "").strip()
    if not sid:
        path = str(payload.get("transcript_path") or "")
        if path:
            sid = os.path.splitext(os.path.basename(path.replace("\\", "/")))[0].strip()
    return sid


def device_name():
    """哪台机器在跑：背屏靠它把同一个 agent 拆成多个徽章。

    原来是 mi-rear-pet 自己配的 device，迁移后默认用主机名，
    想改名就设 CAIRN_DEVICE。
    """
    name = os.environ.get("CAIRN_DEVICE", "").strip() or socket.gethostname().split(".")[0]
    return name[:32]


def send(body):
    """真正发请求的那一半，在独立进程里跑。"""
    url, token = load_cfg()
    try:
        data = json.dumps(body).encode("utf-8")
        req = urllib.request.Request(url + "/api/agent/hook", data=data, method="POST")
        req.add_header("Content-Type", "application/json")
        # Cloudflare 默认会拦 Python-urllib 的 UA
        req.add_header("User-Agent", "Cairn-Hook/1.0")
        if token:
            req.add_header("Authorization", "Bearer " + token)
        urllib.request.urlopen(req, timeout=5).read()
    except Exception:
        pass


def run_hook(harness):
    """被 Agent 调用时走这里：立刻返回，HTTP 交给后台子进程。

    Agent 的 hook 有超时（常见 2 秒），同步发请求会被网络拖住，
    所以读完 stdin 就 fork 一个脱离的子进程去发，自己马上 exit 0。
    """
    try:
        raw = sys.stdin.read() if not sys.stdin.isatty() else ""
    except Exception:
        raw = ""

    payload = {}
    if raw.strip():
        try:
            payload = json.loads(raw)
        except Exception:
            payload = {}
    else:
        # 有些 harness 会不带任何事件内容地空跑一次钩子。
        # 那不是"在跑"，什么都不发——否则它会一直把状态续成 work。
        return 0

    event = str(payload.get("hook_event_name") or payload.get("event") or "")

    # Notification 不等于"在等你"：agent 也会为了各种提示发通知。
    # 只有真的要你授权/确认，才把灯打成黄色。
    if event == "Notification":
        msg = str(payload.get("message") or payload.get("notification") or "")
        if not PERMISSION_HINT.search(msg):
            return 0

    body = {
        "tool": harness,
        "session_id": session_key(payload),
        "name": session_name(harness, payload),
        "cmd": "",
        "state": EVENT_STATE.get(event, "work"),
        "device": device_name(),
    }

    try:
        flags = 0
        if os.name == "nt":
            flags = 0x00000008 | 0x00000200  # DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP
        subprocess.Popen(
            [sys.executable, str(Path(__file__).resolve()), "--send", json.dumps(body)],
            stdin=subprocess.DEVNULL,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            creationflags=flags,
            close_fds=True,
        )
    except Exception:
        send(body)  # fork 不出来就直接发，反正不能抛
    return 0


# ---------------------------------------------------------------- 工具

def load_json(path):
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except FileNotFoundError:
        return {}
    except Exception:
        raise SystemExit(f"{path} 不是合法 JSON，先修一下再来")


def is_ours(cmd):
    return MARK in str(cmd)


def command_for(harness):
    """拼出 agent 要执行的命令行。

    关键：路径一律用正斜杠并且加引号。
    Claude Code 在 Windows 上是通过 Git Bash 执行 hook 的，反斜杠会被
    bash 当转义吃掉 —— C:\\Tools\\python.exe 会变成 C:Toolspython.exe。
    正斜杠在 Windows 上同样有效，bash 也不会动它。
    """
    def norm(p):
        return '"' + str(p).replace("\\", "/") + '"'

    py = sys.executable or "python"
    script = Path(__file__).resolve()
    return f"{norm(py)} {norm(script)} {harness}"


def hook_entry(harness):
    e = {"type": "command", "command": command_for(harness), "timeout": 5}
    e.update(HARNESS[harness].get("extra") or {})
    return e


# ---------------------------------------------------------------- JSON 类

def json_install(path, harness):
    cfg = load_json(path)
    hooks = cfg.get("hooks")
    if not isinstance(hooks, dict):
        # CodeBuddy 有些版本里 hooks 是空数组，统一成对象
        cfg["hooks"] = {}
        hooks = cfg["hooks"]

    entry = hook_entry(harness)
    added = 0
    for event in HARNESS[harness]["events"]:
        groups = hooks.setdefault(event, [])
        if not isinstance(groups, list):
            groups = []
            hooks[event] = groups
        exists = any(
            any(is_ours(h.get("command", "")) for h in g.get("hooks", []) if isinstance(h, dict))
            for g in groups if isinstance(g, dict)
        )
        if exists:
            continue
        groups.append({"matcher": "*", "hooks": [dict(entry)]})
        added += 1

    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(cfg, ensure_ascii=False, indent=2), encoding="utf-8")
    return added


def json_uninstall(path):
    if not path.exists():
        return 0
    cfg = load_json(path)
    hooks = cfg.get("hooks")
    if not isinstance(hooks, dict):
        return 0

    removed = 0
    for event in list(hooks.keys()):
        groups = hooks.get(event)
        if not isinstance(groups, list):
            continue
        kept = []
        for g in groups:
            if not isinstance(g, dict):
                kept.append(g)
                continue
            inner = [h for h in g.get("hooks", []) if isinstance(h, dict)]
            ours = [h for h in inner if is_ours(h.get("command", ""))]
            if ours and len(ours) == len(inner):
                removed += 1
                continue
            if ours:
                g["hooks"] = [h for h in inner if not is_ours(h.get("command", ""))]
                removed += 1
            kept.append(g)
        if kept:
            hooks[event] = kept
        else:
            hooks.pop(event, None)

    if not hooks:
        cfg.pop("hooks", None)
    path.write_text(json.dumps(cfg, ensure_ascii=False, indent=2), encoding="utf-8")
    return removed


def json_present(path):
    cfg = load_json(path)
    hooks = cfg.get("hooks")
    if not isinstance(hooks, dict):
        return []
    out = []
    for event, groups in hooks.items():
        if not isinstance(groups, list):
            continue
        for g in groups:
            if not isinstance(g, dict):
                continue
            for h in g.get("hooks", []):
                if isinstance(h, dict) and is_ours(h.get("command", "")):
                    out.append(event)
    return sorted(set(out))


# ---------------------------------------------------------------- TOML 类（grok）

def toml_block(harness):
    # TOML 的 '...' 是字面量字符串，反斜杠不转义——Windows 路径必须原样写进去。
    # 路径里真出现单引号才退化成基本字符串（那时才需要转义）。
    raw = command_for(harness)
    if "'" in raw:
        cmd = '"' + raw.replace("\\", "\\\\").replace('"', '\\"') + '"'
    else:
        cmd = "'" + raw + "'"
    lines = [TOML_BEGIN, "# 由 cairn install-hooks.sh 生成，卸载会整块移除"]
    for event in HARNESS[harness]["events"]:
        lines += [
            f"[[hooks.{event}]]",
            'matcher = "*"',
            f"  [[hooks.{event}.hooks]]",
            '  type = "command"',
            f"  command = {cmd}",
            "  timeout = 5",
            "",
        ]
    lines.append(TOML_END)
    return "\n".join(lines)


def toml_install(path, harness):
    text = path.read_text(encoding="utf-8") if path.exists() else ""
    if TOML_BEGIN in text:
        return 0
    path.parent.mkdir(parents=True, exist_ok=True)
    if text and not text.endswith("\n"):
        text += "\n"
    path.write_text(text + "\n" + toml_block(harness) + "\n", encoding="utf-8")
    return len(HARNESS[harness]["events"])


def toml_uninstall(path):
    if not path.exists():
        return 0
    text = path.read_text(encoding="utf-8")
    pattern = re.compile(re.escape(TOML_BEGIN) + r".*?" + re.escape(TOML_END) + r"\n?", re.S)
    hits = len(pattern.findall(text))
    if hits:
        path.write_text(pattern.sub("", text), encoding="utf-8")
    return hits * len(HARNESS["grok"]["events"])


def toml_present(path):
    if not path.exists():
        return []
    return "已安装（整块）" if TOML_BEGIN in path.read_text(encoding="utf-8") else []


# ---------------------------------------------------------------- 入口

def resolve(harness, home):
    """harness 的配置文件位置。--home 只用于测试，优先级最高。"""
    spec = HARNESS[harness]
    if home:
        return Path(home).expanduser() / spec["dir"][2:] / spec["file"]
    for var in spec.get("env", ()):
        v = (os.environ.get(var) or "").strip()
        if v:
            return Path(v).expanduser() / spec["file"]
    return Path(spec["dir"]).expanduser() / spec["file"]


# ---------------------------------------------------------------- MCP 注册

def mcp_entries(cfgdir):
    """客户端只配脚本路径；地址和令牌由脚本自己从 hook.json 读。"""
    py = (sys.executable or "python").replace("\\", "/")

    def entry(name):
        return {"command": py, "args": [(cfgdir / name).as_posix()]}

    return {
        "cairn": entry("cairn_mcp.py"),
        "cairn-key": entry("cairn_key.py"),
    }


def mcp_config_path(harness, home=None):
    """CodeBuddy 的 MCP 不读 settings.json，只认 .mcp.json / .codebuddy.json。"""
    base = Path(home).expanduser() if home else Path.home()
    if harness == "codebuddy":
        return base / ".codebuddy" / ".mcp.json"
    if harness == "claude":
        return base / ".claude.json"
    if harness == "codex":
        return base / ".codex" / "config.toml"
    return None


def toml_str(value):
    """Codex 的 config.toml 用字面量字符串，路径里的反斜杠不能转义。"""
    s = str(value)
    if "'" not in s:
        return "'" + s + "'"
    bs = chr(92)
    return '"' + s.replace(bs, bs + bs).replace('"', bs + '"') + '"'


def mcp_install(cfgdir, harness, home=None):
    path = mcp_config_path(harness, home)
    if path is None or not (cfgdir / "cairn_mcp.py").exists() or not (cfgdir / "cairn_key.py").exists():
        return 0

    if path.suffix == ".toml":
        # Codex：独立一段，卸载时整块摘掉，不碰你原有的 mcp_servers
        text = path.read_text(encoding="utf-8") if path.exists() else ""
        if MCP_TOML_BEGIN in text:
            return 0
        py = (sys.executable or "python").replace(chr(92), "/")
        lines = [MCP_TOML_BEGIN]
        for name, script in (("cairn", "cairn_mcp.py"), ("cairn-key", "cairn_key.py")):
            lines += [
                "[mcp_servers." + name + "]",
                "command = " + toml_str(py),
                "args = [" + toml_str((cfgdir / script).as_posix()) + "]",
                "",
            ]
        lines.append(MCP_TOML_END)
        path.parent.mkdir(parents=True, exist_ok=True)
        if text and not text.endswith("\n"):
            text += "\n"
        path.write_text(text + "\n" + "\n".join(lines) + "\n", encoding="utf-8")
        return 2

    cfg = load_json(path)
    servers = cfg.get("mcpServers")
    if not isinstance(servers, dict):
        servers = {}
    added = 0
    for name, ent in mcp_entries(cfgdir).items():
        if servers.get(name) == ent:
            continue
        servers[name] = ent
        added += 1
    cfg["mcpServers"] = servers
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(cfg, ensure_ascii=False, indent=2), encoding="utf-8")
    return added


def mcp_uninstall(harness, home=None):
    path = mcp_config_path(harness, home)
    if path is None or not path.exists():
        return 0
    text = path.read_text(encoding="utf-8")
    if path.suffix == ".toml":
        if MCP_TOML_BEGIN not in text:
            return 0
        pattern = re.compile(re.escape(MCP_TOML_BEGIN) + r".*?" + re.escape(MCP_TOML_END) + r"\n?", re.S)
        new, n = pattern.subn("", text)
        if n:
            path.write_text(new, encoding="utf-8")
        return n * 2

    cfg = load_json(path)
    servers = cfg.get("mcpServers")
    if not isinstance(servers, dict):
        return 0
    removed = 0
    for name in ("cairn", "cairn-key"):
        ent = servers.get(name)
        if not isinstance(ent, dict):
            continue
        cmd = " ".join([str(ent.get("command") or "")] + [str(a) for a in ent.get("args") or []])
        if "cairn_mcp.py" in cmd or "cairn_key.py" in cmd:
            servers.pop(name, None)
            removed += 1
    if servers:
        cfg["mcpServers"] = servers
    else:
        cfg.pop("mcpServers", None)
    path.write_text(json.dumps(cfg, ensure_ascii=False, indent=2), encoding="utf-8")
    return removed


def main(argv):
    args = list(argv[1:])
    home = None
    if "--home" in args:
        i = args.index("--home")
        home = args[i + 1]
        del args[i:i + 2]

    if args and args[0] == "--send":
        send(json.loads(args[1]))
        return 0

    if args and args[0] not in ("install", "uninstall", "status"):
        return run_hook(args[0])

    action = args[0] if args else "status"
    if args:
        args = args[1:]

    url, token = DEFAULT_URL, ""
    for flag, key in (("--url", "url"), ("--token", "token")):
        if flag in args:
            i = args.index(flag)
            val = args[i + 1]
            del args[i:i + 2]
            if key == "url":
                url = val
            else:
                token = val

    only = []
    if "--harness" in args:
        i = args.index("--harness")
        only = args[i + 1].split(",")
        del args[i:i + 2]

    targets = [h for h in HARNESS if (not only or h in only)]

    if action == "install":
        cfgdir = (Path(home).expanduser() if home else Path.home()) / ".cairn"
        cfgdir.mkdir(parents=True, exist_ok=True)
        # 重装时不要把已有的令牌冲掉：hook.json 现在也存 MCP 的 key
        try:
            old = json.loads((cfgdir / "hook.json").read_text(encoding="utf-8"))
        except Exception:
            old = {}
        if not token:
            token = str(old.get("token") or "")
        if url == DEFAULT_URL and old.get("url"):
            url = str(old["url"])
        (cfgdir / "hook.json").write_text(
            json.dumps({"url": url.rstrip("/"), "token": token}, ensure_ascii=False, indent=2),
            encoding="utf-8",
        )
        print(f"配置：{cfgdir / 'hook.json'}\n")

        for h in targets:
            path = resolve(h, home)
            if not path.parent.exists():
                print(f"  {h:10} 跳过（没装：{path.parent}）")
                continue
            n = toml_install(path, h) if HARNESS[h]["kind"] == "toml" else json_install(path, h)
            print(f"  {h:10} {'新增 %d 条' % n if n else '已装过，跳过'}  {path}")
            if h in ("codebuddy", "claude", "codex"):
                m = mcp_install(cfgdir, h, home)
                if m:
                    print(f"  {'':10} 顺手注册了 {m} 个 MCP：cairn / cairn-key")
        print("\n装好了。新开一个会话就会上报状态；MCP 会从 hook.json 读令牌。")
        if not token:
            print("提示：hook.json 里 token 还是空的。去网页「设置 → 外观 → 访问令牌」复制一个，"
                  "\n      或者运行 python ~/.cairn/cairn_key.py set <令牌>")
        return 0

    if action == "uninstall":
        total = 0
        for h in targets:
            path = resolve(h, home)
            if not path.exists():
                continue
            n = toml_uninstall(path) if HARNESS[h]["kind"] == "toml" else json_uninstall(path)
            total += n
            print(f"  {h:10} 移除 {n} 条  {path}")
            if h in ("codebuddy", "claude", "codex"):
                m = mcp_uninstall(h, home)
                if m:
                    print(f"  {'':10} 移除 {m} 个 MCP")

        if "--purge" in args:
            base = (Path(home).expanduser() if home else Path.home()) / ".cairn"
            for name in ("hook.json", "rd_hook.py", "cairn_mcp.py", "cairn_key.py"):
                f = base / name
                try:
                    if f.exists():
                        f.unlink()
                except Exception:
                    pass
            try:
                base.rmdir()  # 空了才删得掉，里面还有别的文件就留着
            except Exception:
                pass
            print("\n已清掉 " + str(base) + "（配置 + 脚本）")

        print("\n共移除 %d 条钩子，你原有的 hooks 没动。" % total)
        if total == 0:
            print("（没找到 Cairn 的钩子，可能已经卸过了）")
        return 0

    url, token = load_cfg(home)
    print(f"服务：{url}{'（已带令牌）' if token else '（没有令牌）'}\n")
    for h in targets:
        path = resolve(h, home)
        if not path.parent.exists():
            print(f"  {h:10} 未安装（{path.parent} 不存在）")
            continue
        got = toml_present(path) if HARNESS[h]["kind"] == "toml" else json_present(path)
        if isinstance(got, list) and got:
            print(f"  {h:10} 已装：{'、'.join(got)}")
        elif isinstance(got, str):
            print(f"  {h:10} {got}  {path}")
        else:
            print(f"  {h:10} 未安装  {path}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
