#!/usr/bin/env bash
# ==========================================================================
# Cairn · 钩子卸载（Linux / macOS）
#
#   curl -fsSL https://your-cairn-host/uninstall-hooks.sh | bash
#
# 想连 ~/.cairn 里的配置和脚本一起删：
#   curl -fsSL https://your-cairn-host/uninstall-hooks.sh | bash -s -- --purge
#
# 只摘带 rd_hook.py 的条目，你原有的 hooks 一个不碰。
# ==========================================================================
set -euo pipefail

BASE="${CAIRN_BASE:-__CAIRN_BASE__}"
BASE_DIR="${CAIRN_HOME:-$HOME}"
EXTRA=()

while [ $# -gt 0 ]; do
  case "$1" in
    --url)    BASE="$2"; shift 2 ;;
    --home)   BASE_DIR="$2"; shift 2 ;;
    --purge)  EXTRA+=("--purge"); shift ;;
    *) shift ;;
  esac
done

# 找一个真能用的 python（Windows 上的 python3 常是商店占位程序）
PY=""
for c in python3 python py; do
  if command -v "$c" >/dev/null 2>&1 && [ "$("$c" -c 'print(1)' 2>/dev/null)" = "1" ]; then
    PY="$c"; break
  fi
done
if [ -z "$PY" ]; then
  echo "没找到可用的 python，无法卸载（配置文件需要手动清理）。" >&2
  exit 1
fi

DIR="$BASE_DIR/.cairn"
mkdir -p "$DIR"

# 本地有脚本就直接用，断网也能卸
if [ ! -f "$DIR/rd_hook.py" ]; then
  echo "==> 从 $BASE 下载 rd_hook.py"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$BASE/rd_hook.py" -o "$DIR/rd_hook.py"
  else
    "$PY" - "$BASE/rd_hook.py" "$DIR/rd_hook.py" <<'EOF'
import sys, urllib.request
req = urllib.request.Request(sys.argv[1], headers={"User-Agent": "Cairn-Hook/1.0"})
open(sys.argv[2], "wb").write(urllib.request.urlopen(req, timeout=20).read())
EOF
  fi
fi

exec "$PY" "$DIR/rd_hook.py" uninstall --url "$BASE" "${EXTRA[@]}"
