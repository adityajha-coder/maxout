#!/usr/bin/env bash
set -euo pipefail

REPO="adityajha-coder/maxout"
API_URL="https://api.github.com/repos/${REPO}/releases/latest"

OS="$(uname -s)"
ARCH="$(uname -m)"

echo "Fetching latest MaxOut release metadata..."
JSON="$(curl -fsSL -H "User-Agent: maxout-installer" "$API_URL")" || {
  echo "No published release found yet at https://github.com/${REPO}/releases." >&2
  echo "Push a release tag (e.g. v0.1.5) to publish a release." >&2
  exit 1
}

extract_url() {
  local pattern="$1"
  {
    printf '%s\n' "$JSON" \
      | grep -Eo '"browser_download_url":[[:space:]]*"[^"]+"' \
      | sed -E 's/.*"browser_download_url":[[:space:]]*"([^"]+)"/\1/' \
      | grep -E "$pattern" \
      | head -n 1
  } || true
}

TMP_DIR="$(mktemp -d)"
cleanup() { rm -rf "$TMP_DIR"; }
trap cleanup EXIT

case "$OS" in
  Darwin)
    case "$ARCH" in
      arm64) ASSET_URL="$(extract_url 'aarch64.*\.dmg$|arm64.*\.dmg$|\.dmg$')" ;;
      x86_64) ASSET_URL="$(extract_url 'x64.*\.dmg$|x86_64.*\.dmg$|\.dmg$')" ;;
      *) echo "Unsupported macOS architecture: $ARCH" >&2; exit 1 ;;
    esac
    if [ -z "${ASSET_URL:-}" ]; then
      echo "No macOS .dmg asset found in latest release." >&2
      exit 1
    fi
    FILE="${TMP_DIR}/MaxOut.dmg"
    echo "Downloading ${ASSET_URL}..."
    curl -fsSL "$ASSET_URL" -o "$FILE"
    echo "Opening ${FILE} (drag MaxOut.app into Applications)..."
    open "$FILE"
    ;;

  Linux)
    if command -v apt-get >/dev/null 2>&1; then
      ASSET_URL="$(extract_url '\.deb$')"
      if [ -n "${ASSET_URL:-}" ]; then
        FILE="${TMP_DIR}/maxout.deb"
        echo "Downloading ${ASSET_URL}..."
        curl -fsSL "$ASSET_URL" -o "$FILE"
        echo "Installing via dpkg/apt..."
        sudo apt-get install -y "$FILE" || (sudo dpkg -i "$FILE" && sudo apt-get install -f -y)
        echo "MaxOut installed."
        exit 0
      fi
    fi

    ASSET_URL="$(extract_url '\.AppImage$')"
    if [ -z "${ASSET_URL:-}" ]; then
      echo "No Linux .AppImage or .deb asset found in latest release." >&2
      exit 1
    fi
    INSTALL_DIR="${HOME}/.local/bin"
    mkdir -p "$INSTALL_DIR"
    DEST="${INSTALL_DIR}/maxout.AppImage"
    echo "Downloading ${ASSET_URL}..."
    curl -fsSL "$ASSET_URL" -o "$DEST"
    chmod +x "$DEST"
    echo "Installed to ${DEST}"
    ;;

  *)
    echo "Unsupported OS: $OS. On Windows use scripts/install.ps1." >&2
    exit 1
    ;;
esac

