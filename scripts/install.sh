#!/usr/bin/env bash
# Builds yiz-ai and its memory engine, yiz-brain, from this clone and installs
# them for the current user. Nothing is downloaded besides Go modules.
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

version="$(cat "$root/VERSION")"
commit="$(git -C "$root" rev-parse --short HEAD 2>/dev/null || true)"
version="$version${commit:++$commit}"
exe=""
case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) exe=".exe" ;; esac
mkdir -p "$bin_dir"
tmp=""
trap '[ -z "$tmp" ] || rm -f "$tmp"' EXIT

# build_program <module dir> <package> <name>: replaces the program in one step,
# so a failed build leaves the installed one as it was.
build_program() {
  tmp="$(mktemp "$bin_dir/.$3.XXXXXX")"
  (cd "$1" && go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$tmp" "$2")
  chmod 755 "$tmp"
  if [ -n "$exe" ]; then
    # Windows does not replace a program in use, but lets it change its name.
    rm -f "$bin_dir/$3".*.old 2>/dev/null || true
    [ ! -f "$bin_dir/$3$exe" ] || mv -f "$bin_dir/$3$exe" "$bin_dir/$3.$$.old"
  fi
  mv -f "$tmp" "$bin_dir/$3$exe"
  tmp=""
  echo "Listo: $bin_dir/$3$exe ($version)"
}

build_program "$root" ./cmd/yiz-ai yiz-ai

if [ -f "$root/brain/go.mod" ]; then
  package=./cmd/yiz-brain
  [ -d "$root/brain/cmd/yiz-brain" ] || package=./cmd/engram
  build_program "$root/brain" "$package" yiz-brain
else
  echo "Este clon no trae brain/: solo se instaló yiz-ai. La memoria necesita yiz-brain en tu PATH." >&2
fi

case ":$PATH:" in
  *":$bin_dir:"*) ;;
  *)
    if [ -n "$exe" ]; then
      echo "Falta un paso. En Inicio busca «variables de entorno», elige Path en las variables de tu usuario y agrega: $(cygpath -w "$bin_dir")"
      echo "Después abre otra terminal para usar los comandos yiz-ai y yiz-brain."
    else
      echo "Agrega $bin_dir a tu PATH para usar los comandos yiz-ai y yiz-brain."
    fi
    ;;
esac
