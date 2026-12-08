#!/usr/bin/env bash
# ==========================================================================
# build-desktop.sh —— 打一个便携版目录
#   dist/Cairn/
#     Cairn.exe   桌面壳（Tauri）
#     researchd.exe           服务（Go）
#     config.json             入口与端口
#     data/                   第一次运行自动生成
# 默认构建便携版；传入 --installer 构建 Windows x64 NSIS 安装包。
# ==========================================================================
set -euo pipefail

cd "$(dirname "$0")"
ROOT="$(pwd)"
OUT="$ROOT/dist/Cairn"
TOOLCHAIN="${RD_RUST_TOOLCHAIN:-1.92.0}"

if [[ "${1:-}" == --installer ]]; then
  TARGET=x86_64-pc-windows-msvc
  BINARIES="$ROOT/desktop/src-tauri/binaries"
  mkdir -p "$BINARIES"
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w -H windowsgui" -o "$BINARIES/researchd-$TARGET.exe" .
  cd "$ROOT/desktop"
  NODE_TLS_REJECT_UNAUTHORIZED=1 RUSTUP_TOOLCHAIN="$TOOLCHAIN" npm exec --yes --package=@tauri-apps/cli@2.13.0 -- \
    tauri build --config src-tauri/tauri.installer.conf.json --features installer --target "$TARGET" --bundles nsis
  echo "完成：$ROOT/desktop/src-tauri/target/$TARGET/release/bundle/nsis"
  exit
fi

echo "==> 1/3 编译 Go 服务"
BIN="$ROOT/.tmp/bin"
mkdir -p "$BIN"
# 命令行版：手动启服务时能看日志
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -trimpath -ldflags="-s -w" -o "$BIN/researchd.exe" .
# 桌面版用：GUI 子系统，双击或被子进程拉起都不会有黑框
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -trimpath -ldflags="-s -w -H windowsgui" -o "$BIN/researchd-sidecar.exe" .

echo "==> 2/3 编译 Tauri 壳"
cd "$ROOT/desktop/src-tauri"
rustup run "$TOOLCHAIN" cargo build --release --features tauri/custom-protocol

echo "==> 3/3 组装便携目录"
mkdir -p "$OUT"
cp "$BIN/researchd-sidecar.exe" "$OUT/researchd.exe"
cp "$ROOT/desktop/src-tauri/target/release/cairn.exe" "$OUT/Cairn.exe"

if [ ! -f "$OUT/config.json" ]; then
  cat > "$OUT/config.json" <<'JSON'
{
  "mode": "local",
  "remote_url": "",
  "port": 20114,
  "remote_token": ""
}
JSON
fi

echo
echo "完成：$OUT"
ls -lh "$OUT"
