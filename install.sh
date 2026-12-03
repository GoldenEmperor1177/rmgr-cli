#!/bin/sh
# Installs rmgr, the Resource Manager command line, into ~/.local/bin.
# Usage: curl -fsSL https://raw.githubusercontent.com/GoldenEmperor1177/rmgr-cli/main/install.sh | sh
set -eu

repo="GoldenEmperor1177/rmgr-cli"
dir="${RMGR_INSTALL_DIR:-$HOME/.local/bin}"

[ "$(uname -s)" = "Linux" ] || { echo "rmgr runs on Linux and in WSL." >&2; exit 1; }
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) echo "No rmgr build for $(uname -m)." >&2; exit 1 ;;
esac
command -v curl >/dev/null || { echo "curl is needed." >&2; exit 1; }
command -v sha256sum >/dev/null || { echo "sha256sum is needed." >&2; exit 1; }

name="rmgr-linux-$arch"
base="https://github.com/$repo/releases/latest/download"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "Downloading $name..."
curl -fsSL -o "$tmp/$name" "$base/$name"
curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt"
grep " $name\$" "$tmp/checksums.txt" > "$tmp/expected" || { echo "The release has no checksum for $name." >&2; exit 1; }
(cd "$tmp" && sha256sum -c --quiet expected) || { echo "Checksum mismatch; nothing was installed." >&2; exit 1; }

mkdir -p "$dir"
install -m 755 "$tmp/$name" "$dir/rmgr"
echo "Installed $("$dir/rmgr" version) to $dir/rmgr"

case ":$PATH:" in
  *":$dir:"*) ;;
  *) echo "Add $dir to your PATH, for example: echo 'export PATH=\"$dir:\$PATH\"' >> ~/.bashrc" ;;
esac
echo "Next: rmgr login --server <address from the Docs page>"
