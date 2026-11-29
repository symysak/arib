#!/usr/bin/env bash
set -euo pipefail

GOOS="${1:?goos}"
GOARCH="${2:?goarch}"
BIN="${3:?本体バイナリのパス}"
shift 3

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$REPO_ROOT"

if [ "${GITHUB_REF_TYPE:-}" = "tag" ] && [ -n "${GITHUB_REF_NAME:-}" ]; then
    VERSION="$GITHUB_REF_NAME"
else
    VERSION="$(git describe --tags --always --dirty 2>/dev/null || echo dev)"
fi

BASE="$(basename "$BIN")"
BASE="${BASE%.exe}"
NAME="${BASE}-${VERSION}-${GOOS}-${GOARCH}"
PKG="pkg/$NAME"
ITU_SRC="third_party/T-REC-G.722.1-200505-I!!SOFT-ZST-E/Software/Fixed-200505-Rel.2.1"

rm -rf pkg "$NAME.zip"
mkdir -p "$PKG"

install -m 0755 "$BIN" "$PKG/$(basename "$BIN")"

for item in "$@"; do
    if [ -f "$item" ]; then
        install -m 0755 "$item" "$PKG/$(basename "$item")"
        continue
    fi
    dir="$item"
    [ -d "$dir" ] || { echo "同梱するものが無い: $dir" >&2; exit 1; }
    mkdir -p "$PKG/$(dirname "$dir")"
    cp -R "$dir" "$PKG/$dir"
    if [ "$dir" = "build/g7221" ]; then
        cp "$ITU_SRC/Readme.txt" "$PKG/build/g7221/ITU-G.722.1-Readme.txt"
    fi
done

cp readme.md "$PKG/readme.md"

for f in LICENSE THIRD_PARTY_NOTICES.md LEGAL.md; do
    src="$f"
    [ -f "$src" ] || src="scripts/public_assets/$f"
    [ -f "$src" ] || { echo "同梱するものが無い: $f" >&2; exit 1; }
    cp "$src" "$PKG/$f"
done

( cd pkg && zip -q -r "../$NAME.zip" "$NAME" )
rm -rf pkg

echo "作成: $NAME.zip"
unzip -l "$NAME.zip"
