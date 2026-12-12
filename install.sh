#!/usr/bin/env bash
# Build pitwall and install it into ~/.local/bin (override with PREFIX=/some/dir)
set -euo pipefail
cd "$(dirname "$0")"

GO="${GO:-$(command -v go || true)}"
if [ -z "$GO" ] && [ -x "$HOME/.local/go/bin/go" ]; then
	GO="$HOME/.local/go/bin/go"
fi
if [ -z "$GO" ]; then
	echo "install.sh: Go not found. Install Go or set GO=/path/to/go" >&2
	exit 1
fi

DEST="${PREFIX:-$HOME/.local/bin}"
"$GO" build -trimpath -ldflags "-s -w" -o pitwall .
mkdir -p "$DEST"
install -m 0755 pitwall "$DEST/pitwall"
echo "installed $DEST/pitwall"
case ":$PATH:" in
*":$DEST:"*) ;;
*) echo "note: $DEST is not on your PATH" ;;
esac
