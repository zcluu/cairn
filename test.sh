#!/usr/bin/env bash
# 一条命令跑完所有能本地跑的测试：Go 单测 + 真实路由冒烟 + 桌面壳单测。
# 不启服务、不碰线上数据，全部用临时目录。
set -euo pipefail

cd "$(dirname "$0")"

echo "==> 1/2 Go：单元测试 + 接口冒烟（临时库）"
go test ./...

echo "==> 2/2 Rust：桌面壳单元测试"
RUSTUP_TOOLCHAIN="${RD_RUST_TOOLCHAIN:-1.92.0}" \
  cargo test --lib --manifest-path desktop/src-tauri/Cargo.toml

echo "全部通过"
