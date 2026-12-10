#!/usr/bin/env bash
# ==========================================================================
# Cairn · 安装 Agent 钩子（Linux / macOS）
#
#   curl -fsSL https://your-cairn-host/install.sh | bash
#
# 不需要令牌：开销最小的状态上报接口不校验鉴权。
#
# 可选环境变量：
#   CAIRN_URL      服务地址，默认取脚本所在服务
#   CAIRN_HARNESS  只装指定的，例如 claude,codex
#   CAIRN_HOME     目标 home（测试用）
# ==========================================================================
set -euo pipefail

BASE="${CAIRN_URL:-__CAIRN_BASE__}"
BASE_DIR="${CAIRN_HOME:-$HOME}"
HARNESS="${CAIRN_HARNESS:-}"

# 兼容两种写法：位置参数 <令牌>，或者 --token <令牌>
while [ $# -gt 0 ]; do
  case "$1" in
    --url)     BASE="$2"; shift 2 ;;
    --harness) HARNESS="$2"; shift 2 ;;
    --home)    BASE_DIR="$2"; HOME_SET=1; shift 2 ;;
    -*)        shift ;;
    *)         shift ;;
  esac
done

PY=""
for c in python3 python py; do
  if command -v "$c" >/dev/null 2>&1 && [ "$("$c" -c 'print(1)' 2>/dev/null)" = "1" ]; then
    PY="$c"; break
  fi
done
if [ -z "$PY" ]; then
  echo "没找到可用的 python，请先安装 Python 3.9+。" >&2
  exit 1
fi

DIR="$BASE_DIR/.cairn"
mkdir -p "$DIR"
echo "==> 从 $BASE 下载脚本"
for n in rd_hook.py cairn_mcp.py cairn_key.py; do
  curl -fsSL "$BASE/$n" -o "$DIR/$n"
done

ARGS=(install --url "$BASE")
[ -n "$HARNESS" ] && ARGS+=(--harness "$HARNESS")
if [ -n "${CAIRN_HOME:-}" ] || [ -n "${HOME_SET:-}" ]; then ARGS+=(--home "$BASE_DIR"); fi

exec "$PY" "$DIR/rd_hook.py" "${ARGS[@]}"
