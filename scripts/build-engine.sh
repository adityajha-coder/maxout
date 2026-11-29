#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ENGINE_DIR="$ROOT_DIR/engine"
OUT_DIR="$ROOT_DIR/desktop/src-tauri/binaries"

mkdir -p "$OUT_DIR"

build_target() {
  local goos="$1"
  local goarch="$2"
  local triple="$3"
  local ext=""
  if [[ "$goos" == "windows" ]]; then
    ext=".exe"
  fi
  local out="$OUT_DIR/engine-${triple}${ext}"
  echo "Building $out ($goos/$goarch)..."
  (cd "$ENGINE_DIR" && CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go build -ldflags="-s -w" -o "$out" ./cmd/maxout-server)
}

if [[ "${1:-}" == "--all" ]]; then
  build_target windows amd64 x86_64-pc-windows-msvc
  build_target linux amd64 x86_64-unknown-linux-gnu
  build_target linux arm64 aarch64-unknown-linux-gnu
  build_target darwin amd64 x86_64-apple-darwin
  build_target darwin arm64 aarch64-apple-darwin
  exit 0
fi

OS="$(uname -s)"
ARCH="$(uname -m)"

case "$OS" in
  Linux*)
    case "$ARCH" in
      x86_64|amd64) build_target linux amd64 x86_64-unknown-linux-gnu ;;
      aarch64|arm64) build_target linux arm64 aarch64-unknown-linux-gnu ;;
      *) echo "Unsupported Linux arch: $ARCH" >&2; exit 1 ;;
    esac
    ;;
  Darwin*)
    case "$ARCH" in
      x86_64) build_target darwin amd64 x86_64-apple-darwin ;;
      arm64) build_target darwin arm64 aarch64-apple-darwin ;;
      *) echo "Unsupported macOS arch: $ARCH" >&2; exit 1 ;;
    esac
    ;;
  MINGW*|MSYS*|CYGWIN*|Windows_NT*)
    case "$ARCH" in
      x86_64|amd64) build_target windows amd64 x86_64-pc-windows-msvc ;;
      *) echo "Unsupported Windows arch: $ARCH" >&2; exit 1 ;;
    esac
    ;;
  *)
    echo "Unsupported OS: $OS" >&2
    exit 1
    ;;
esac

