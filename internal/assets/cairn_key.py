#!/usr/bin/env python3
"""cairn_key.py —— 只管令牌的 MCP

和 cairn_mcp.py 分开：那个负责转发业务工具，这个只回答三件事：
  1. 本机有没有令牌（key_status）
  2. 这个令牌现在能不能用（key_check）
  3. 写一个新的 / 换一个（key_set / key_rotate）

令牌固定放在 `~/.cairn/hook.json` 的 `token` 字段，和钩子共用一份。
工具不会把令牌原文打出来，只给长度和指纹。

用法：
    python cairn_key.py                      # 作为 stdio MCP server
    python cairn_key.py status|check
    python cairn_key.py set <token> [url]
    python cairn_key.py rotate
"""

import hashlib
import json
import os
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

DEFAULT_URL = "http://127.0.0.1:20114"
UA = "Cairn-Key/1.0"
NAME = "cairn-key"
VERSION = "1.0.0"


def cfg_path(home=None):
    return (Path(home).expanduser() if home else Path.home()) / ".cairn" / "hook.json"


def read_cfg(home=None):
    p = cfg_path(home)
    try:
        d = json.loads(p.read_text(encoding="utf-8"))
    except Exception:
        d = {}
    return p, str(d.get("url") or DEFAULT_URL).rstrip("/"), str(d.get("token") or "")


def write_cfg(url, token, home=None):
    p = cfg_path(home)
    p.parent.mkdir(parents=True, exist_ok=True)
    p.write_text(json.dumps({"url": url.rstrip("/"), "token": token}, ensure_ascii=False, indent=2),
                 encoding="utf-8")
    try:
        os.chmod(p, 0o600)
    except Exception:
        pass  # Windows 上不强制
    return p


def fingerprint(token):
    if not token:
        return ""
    return hashlib.sha256(token.encode()).hexdigest()[:12]


def http(url, token, method="GET", body=None, timeout=15):
    req = urllib.request.Request(url, data=body, method=method)
    req.add_header("User-Agent", UA)
    if body is not None:
        req.add_header("Content-Type", "application/json")
    if token:
        req.add_header("Authorization", "Bearer " + token)
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return resp.read()


def probe(url, token, timeout=8):
    """问一下 /api/bootstrap：能过鉴权就说明令牌可用。"""
    started = time.time()
    try:
        raw = http(url + "/api/bootstrap", token, timeout=timeout)
        data = json.loads(raw)
    except urllib.error.HTTPError as e:
        if e.code == 401:
            return False, "令牌被拒绝（401）"
        return False, "服务返回 %d" % e.code
    except Exception as e:
        return False, "连不上：%s" % e
    ms = int((time.time() - started) * 1000)
    counts = {k: len(data.get(k) or []) for k in ("tasks", "decks", "files", "sessions") if k in data}
    return True, "%d ms · %s" % (ms, json.dumps(counts, ensure_ascii=False))


# ---------------------------------------------------------------- 工具实现

def do_status():
    p, url, token = read_cfg()
    ok = None
    if token:
        ok, detail = probe(url, token)
    return {
        "path": str(p),
        "exists": p.exists(),
        "url": url,
        "configured": bool(token),
        "token_length": len(token),
        "token_fingerprint": fingerprint(token),
        "usable": ok,
        "detail": detail if token else "文件里没有 token",
    }


def do_check():
    _, url, token = read_cfg()
    if not token:
        return {"ok": False, "url": url, "detail": "还没有令牌，先 key_set 或 key_rotate"}
    ok, detail = probe(url, token)
    return {"ok": ok, "url": url, "detail": detail}


def do_set(token, url=None):
    token = str(token or "").strip()
    if not token:
        raise ValueError("token 不能为空")
    if len(token) > 256 or any(c in token for c in "\r\n\t "):
        raise ValueError("token 不像个令牌（含空白或太长）")
    p, cur_url, _ = read_cfg()
    url = (url or cur_url or DEFAULT_URL).strip().rstrip("/")
    write_cfg(url, token)
    ok, detail = probe(url, token)
    return {"ok": ok, "path": str(p), "url": url, "detail": detail,
            "token_length": len(token), "token_fingerprint": fingerprint(token)}


def do_rotate(confirm):
    if confirm is not True:
        raise ValueError("要传 confirm=true。换令牌会让旧令牌立刻失效：浏览器要重新登录，桌面端要重填")
    p, url, token = read_cfg()
    if not token:
        raise ValueError("本机还没有令牌，没法用旧令牌去换新的；先在网页设置页复制一个，用 key_set 写进来")
    try:
        raw = http(url + "/api/token/rotate", token, method="POST", body=b"{}")
    except urllib.error.HTTPError as e:
        if e.code == 401:
            raise ValueError("旧令牌已经失效，换不了；去服务器上取新令牌，或用 key_set 写入")
        raise ValueError("服务返回 %d" % e.code)
    data = json.loads(raw)
    new = str(data.get("token") or "")
    if not new:
        raise ValueError("服务没有返回新令牌")
    write_cfg(url, new)
    ok, detail = probe(url, new)
    return {"ok": ok, "path": str(p), "url": url, "detail": detail,
            "token_length": len(new), "token_fingerprint": fingerprint(new),
            "warning": "旧令牌已失效，浏览器/桌面端要用新令牌"}


TOOLS = [
    {
        "name": "key_status",
        "description": "看本机令牌放在哪、有没有、以及当前能不能用。只给长度和指纹，不回显令牌。",
        "inputSchema": {"type": "object", "properties": {}},
    },
    {
        "name": "key_check",
        "description": "用本机令牌访问一次 Cairn，确认鉴权通过、服务可达。",
        "inputSchema": {"type": "object", "properties": {}},
    },
    {
        "name": "key_set",
        "description": "把一个已有的令牌写进 ~/.cairn/hook.json（可同时改服务地址），并立刻验证。",
        "inputSchema": {
            "type": "object",
            "properties": {
                "token": {"type": "string", "description": "访问令牌，从网页设置页复制"},
                "url": {"type": "string", "description": "服务地址，留空保留原来的"},
            },
            "required": ["token"],
        },
    },
    {
        "name": "key_rotate",
        "description": "用当前令牌换一个新的（服务端轮换）。旧令牌立刻失效：浏览器要重新登录，桌面端要重填。",
        "inputSchema": {
            "type": "object",
            "properties": {
                "confirm": {"type": "boolean", "description": "必须显式传 true，避免顺手换掉"},
            },
            "required": ["confirm"],
        },
    },
]


def run_tool(name, args):
    try:
        if name == "key_status":
            return json.dumps(do_status(), ensure_ascii=False, indent=2), False
        if name == "key_check":
            return json.dumps(do_check(), ensure_ascii=False, indent=2), False
        if name == "key_set":
            return json.dumps(do_set(args.get("token"), args.get("url")), ensure_ascii=False, indent=2), False
        if name == "key_rotate":
            return json.dumps(do_rotate(args.get("confirm")), ensure_ascii=False, indent=2), False
        return "未知工具：" + name, True
    except Exception as e:
        return str(e), True


# ---------------------------------------------------------------- MCP stdio

def reply(req_id, result=None, error=None):
    msg = {"jsonrpc": "2.0", "id": req_id}
    if error:
        msg["error"] = {"code": -32603, "message": error}
    else:
        msg["result"] = result
    return json.dumps(msg, ensure_ascii=False).encode()


def handle(raw):
    try:
        msg = json.loads(raw)
    except Exception:
        return reply(None, error="parse error")
    method = msg.get("method") or ""
    req_id = msg.get("id")
    params = msg.get("params") or {}

    if req_id is None:
        return b""  # 通知不需要回复

    if method == "initialize":
        return reply(req_id, {
            "protocolVersion": params.get("protocolVersion") or "2025-06-18",
            "capabilities": {"tools": {}},
            "serverInfo": {"name": NAME, "version": VERSION},
        })
    if method == "ping":
        return reply(req_id, {})
    if method == "tools/list":
        return reply(req_id, {"tools": TOOLS})
    if method == "tools/call":
        text, is_err = run_tool(params.get("name") or "", params.get("arguments") or {})
        return reply(req_id, {"content": [{"type": "text", "text": text}], "isError": is_err})
    return reply(req_id, error="method not found: " + method)


def read_message(stream):
    line = stream.readline()
    if not line:
        return b""
    if line.lower().startswith(b"content-length:"):
        try:
            size = int(line.split(b":", 1)[1].strip())
        except Exception:
            return b""
        while True:
            h = stream.readline()
            if not h or h in (b"\r\n", b"\n"):
                break
        return stream.read(size)
    return line


def serve():
    out = sys.stdout.buffer
    while True:
        raw = read_message(sys.stdin.buffer)
        if not raw:
            return 0
        raw = raw.strip()
        if not raw:
            continue
        out.write(handle(raw) + b"\n")
        out.flush()


def main(argv):
    if len(argv) > 1:
        cmd = argv[1]
        if cmd == "status":
            print(json.dumps(do_status(), ensure_ascii=False, indent=2))
            return 0
        if cmd == "check":
            print(json.dumps(do_check(), ensure_ascii=False, indent=2))
            return 0
        if cmd == "set" and len(argv) > 2:
            print(json.dumps(do_set(argv[2], argv[3] if len(argv) > 3 else None), ensure_ascii=False, indent=2))
            return 0
        if cmd == "rotate":
            print(json.dumps(do_rotate(True), ensure_ascii=False, indent=2))
            return 0
        print(__doc__)
        return 1
    return serve()


if __name__ == "__main__":
    try:
        sys.exit(main(sys.argv))
    except KeyboardInterrupt:
        sys.exit(0)
