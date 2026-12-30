#!/usr/bin/env bash
# Builds yiz-ai from this clone and installs it for the current user.
set -euo pipefail

if [ "$#" -gt 0 ]; then
  echo "Uso: ./scripts/install.sh   (sin opciones; YIZ_AI_BIN_DIR cambia la carpeta de destino)" >&2
  exit 2
fi

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
bin_dir="${YIZ_AI_BIN_DIR:-$HOME/.local/bin}"

if ! command -v go >/dev/null 2>&1; then
  echo "yiz-ai necesita Go 1.25 o posterior: https://go.dev/dl/" >&2
  exit 1
fi

version="$(git -C "$root" describe --tags --match 'yiz-v*' --always --dirty 2>/dev/null || echo dev)"
mkdir -p "$bin_dir"
tmp="$(mktemp "$bin_dir/.yiz-ai.XXXXXX")"
trap 'rm -f "$tmp"' EXIT
(cd "$root" && go build -trimpath -ldflags "-s -w -X main.version=${version#yiz-v}" -o "$tmp" ./cmd/yiz-ai)
chmod 755 "$tmp"
mv -f "$tmp" "$bin_dir/yiz-ai"
trap - EXIT

echo "Listo: $bin_dir/yiz-ai ($version)"
case ":$PATH:" in
  *":$bin_dir:"*) ;;
  *) echo "Agrega $bin_dir a tu PATH para usar el comando yiz-ai." ;;
esac
