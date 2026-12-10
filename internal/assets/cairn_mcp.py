#!/usr/bin/env python3
"""cairn_mcp.py —— 把本机 MCP 客户端接到 Cairn 的桥

客户端配置里只写这个脚本的路径，不写地址也不写令牌。每次转发都从
`~/.cairn/hook.json` 读 `{url, token}`：

    {"url": "https://cairn.example.com", "token": "……"}

所以换令牌只需要改这一个文件，所有 harness 的配置都不用动。
环境变量 CAIRN_URL / CAIRN_TOKEN 优先级更高，方便临时指向本地服务。

用法：
    python cairn_mcp.py            # 作为 stdio MCP server
    python cairn_mcp.py --check    # 检查文件里的地址和令牌能不能用
"""

import json
import os
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

DEFAULT_URL = "http://127.0.0.1:20114"
UA = "Cairn-MCP/1.0"
TIMEOUT = 120


def cfg_path(home=None):
    return (Path(home).expanduser() if home else Path.home()) / ".cairn" / "hook.json"


def load_cfg(home=None):
    url = (os.environ.get("CAIRN_URL") or "").strip()
    token = (os.environ.get("CAIRN_TOKEN") or "").strip()
    if url:
        return url.rstrip("/"), token
    try:
        d = json.loads(cfg_path(home).read_text(encoding="utf-8"))
        return str(d.get("url") or DEFAULT_URL).rstrip("/"), str(d.get("token") or "")
    except Exception:
        return DEFAULT_URL, ""


class CairnError(RuntimeError):
    pass


def post_mcp(body, home=None):
    url, token = load_cfg(home)
    if not token:
        raise CairnError(
            "还没有令牌：把访问令牌写进 %s 的 token 字段，"
            "或者运行 cairn_key.py 让它检查/生成" % cfg_path(home)
        )
    req = urllib.request.Request(url + "/mcp", data=body, method="POST")
    req.add_header("Content-Type", "application/json")
    req.add_header("Accept", "application/json")
    req.add_header("Authorization", "Bearer " + token)
    # Cloudflare 会拦 Python-urllib 的默认 UA
    req.add_header("User-Agent", UA)
    try:
        with urllib.request.urlopen(req, timeout=TIMEOUT) as resp:
            return resp.read()
    except urllib.error.HTTPError as e:
        detail = ""
        try:
            detail = e.read().decode("utf-8", "replace")[:200]
        except Exception:
            pass
        if e.code == 401:
            raise CairnError("令牌被拒绝（401）：检查 %s 里的 token 是否和服务一致" % cfg_path(home))
        raise CairnError("服务返回 %d：%s" % (e.code, detail or e.reason))
    except urllib.error.URLError as e:
        raise CairnError("连不上 %s：%s" % (url, e.reason))


def err_response(req_id, message):
    return {
        "jsonrpc": "2.0",
        "id": req_id,
        "error": {"code": -32603, "message": message},
    }


def handle(raw):
    """把一条客户端消息原样转给 Cairn，返回要写回客户端的字节。"""
    try:
        msg = json.loads(raw)
    except Exception:
        return json.dumps(err_response(None, "parse error"), ensure_ascii=False).encode()

    if not isinstance(msg, dict):
        return json.dumps(err_response(None, "invalid message"), ensure_ascii=False).encode()

    # 通知没有 id，服务端会回 202，不产生响应
    if "id" not in msg:
        try:
            post_mcp(raw)
        except CairnError as e:
            print("cairn: " + str(e), file=sys.stderr)
        return b""

    try:
        return post_mcp(raw)
    except CairnError as e:
        return json.dumps(err_response(msg.get("id"), str(e)), ensure_ascii=False).encode()


def read_message(stream):
    """MCP stdio 正常是行分隔 JSON；也兼容 Content-Length 分帧。"""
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
        reply = handle(raw)
        if reply:
            out.write(reply + b"\n")
            out.flush()


def check(home=None):
    url, token = load_cfg(home)
    print("配置文件：%s" % cfg_path(home))
    print("服务地址：%s" % url)
    print("令牌：%s" % ("已配置（%d 位）" % len(token) if token else "缺失"))
    if not token:
        return 2
    body = json.dumps({"jsonrpc": "2.0", "id": 1, "method": "tools/list"}).encode()
    req = urllib.request.Request(url + "/mcp", data=body, method="POST")
    req.add_header("Content-Type", "application/json")
    req.add_header("Authorization", "Bearer " + token)
    req.add_header("User-Agent", UA)
    started = time.time()
    try:
        with urllib.request.urlopen(req, timeout=15) as resp:
            data = json.loads(resp.read())
    except urllib.error.HTTPError as e:
        print("结果：HTTP %d（%s）" % (e.code, "令牌不对" if e.code == 401 else e.reason))
        return 1
    except Exception as e:
        print("结果：连不上（%s）" % e)
        return 1
    except urllib.error.HTTPError as e:
        print("结果：HTTP %d（%s）" % (e.code, "令牌不对" if e.code == 401 else e.reason))
        return 1
    except Exception as e:
        print("结果：连不上（%s）" % e)
        return 1
    tools = (data.get("result") or {}).get("tools") or []
    print("结果：可用，%d 个工具，%d ms" % (len(tools), int((time.time() - started) * 1000)))
    return 0


if __name__ == "__main__":
    if "--check" in sys.argv:
        sys.exit(check())
    try:
        sys.exit(serve())
    except KeyboardInterrupt:
        sys.exit(0)
