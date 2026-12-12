#!/usr/bin/env bash
# Rebuild and install pitwall into ~/.local/bin
set -euo pipefail
cd "$(dirname "$0")"
"${GO:-$HOME/.local/go/bin/go}" build -trimpath -ldflags "-s -w" -o pitwall .
install -m 0755 pitwall "$HOME/.local/bin/pitwall"
echo "installed $HOME/.local/bin/pitwall"
