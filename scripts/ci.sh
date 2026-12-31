#!/usr/bin/env bash
# The checks that GitHub runs on every push, which also run on any computer:
#   scripts/ci.sh codigo            format, vet for Linux and Windows, scripts
#   scripts/ci.sh secretos <base>   secrets in the commits after <base>
#   scripts/ci.sh pruebas <module>  the tests of yiz-ai or of yiz-brain
#   scripts/ci.sh recorrido         installs, uses and uninstalls yiz-ai
#   scripts/ci.sh paquetes <folder> the programs of a release, for each system
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"
windows=""
case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) windows=1 ;; esac

fail() { echo "FALLA: $*" >&2; exit 1; }

codigo() {
  local bad module script
  bad="$(gofmt -l cmd internal e2e brain)"
  [ -z "$bad" ] || fail "falta dar formato. Corrígelo con: gofmt -w $bad"
  for script in scripts/*.sh; do bash -n "$script"; done
  for module in . brain; do
    (cd "$module" && go mod verify >/dev/null && go vet ./... && GOOS=windows CGO_ENABLED=0 go vet ./...)
  done
  echo "Código en orden."
}

secretos() {
  local base="${1:?falta el commit base}" head
  head="$(git rev-parse HEAD)"
  # The guard reads what git gives to a pre-push hook.
  echo "refs/heads/x $head refs/heads/x $base" | go run ./cmd/yiz-ai guardia push origin
}

pruebas() {
  local module="${1:?falta el módulo: yiz-ai o yiz-brain}"
  local options=(-timeout 40m)
  [ "$module" = yiz-ai ] || cd brain
  if [ -n "$windows" ] && [ "$module" = yiz-brain ]; then
    # yiz-ai does not offer Codex yet, and its adapters need their own tools.
    # Git Bash gives its programs the right to open locked files, so the tests
    # that lock one run without it, in the workflow.
    options+=(-skip '^TestCodex|^TestLifecycleScriptsUse|SharingViolation$|^TestGenerationStatMetadataOnlyAccess$')
  fi
  "$root/scripts/test.sh" "${options[@]}" ./...
}

recorrido() {
  scratch="$(mktemp -d)"
  trap 'rm -rf "$scratch" 2>/dev/null || true' EXIT
  export GOPATH="$(go env GOPATH)" GOCACHE="$(go env GOCACHE)" GOMODCACHE="$(go env GOMODCACHE)"
  unset XDG_RUNTIME_DIR DBUS_SESSION_BUS_ADDRESS XDG_CONFIG_HOME XDG_DATA_HOME XDG_STATE_HOME XDG_CACHE_HOME CLAUDE_CONFIG_DIR
  export HOME="$scratch/home"
  mkdir -p "$HOME/yiz/reglas" "$HOME/yiz/skills/mia" "$HOME/.claude" "$HOME/.gemini/config/rules"
  if [ -n "$windows" ]; then
    export USERPROFILE="$(cygpath -wl "$HOME")"
    export APPDATA="$USERPROFILE\\AppData\\Roaming" LOCALAPPDATA="$USERPROFILE\\AppData\\Local"
  fi
  export YIZ_AI_BIN_DIR="$scratch/bin" PATH="$scratch/bin:$PATH"

  echo "La primera regla." > "$HOME/yiz/reglas/mia.md"
  printf -- '---\nname: mia\ndescription: Prueba.\n---\n\nMi skill.\n' > "$HOME/yiz/skills/mia/SKILL.md"
  echo "Mi regla de Antigravity." > "$HOME/.gemini/config/rules/mia.md"
  mine() { (cd "$HOME" && find yiz .gemini/config/rules/mia.md -type f -not -path '*/.git/*' | sort | xargs sha256sum); }
  local before
  before="$(mine)"

  echo "== Instalar, y otra vez con el programa ya instalado"
  ./scripts/install.sh
  ./scripts/install.sh >/dev/null
  yiz-ai version
  yiz-ai install --agent claude-code,antigravity > "$scratch/install.txt" 2>&1 || { tail -30 "$scratch/install.txt"; fail "la instalación"; }
  yiz-ai sync > "$scratch/sync.txt" 2>&1 || { tail -30 "$scratch/sync.txt"; fail "la sincronización"; }
  grep -q "No cambió ningún archivo" "$scratch/sync.txt" || { cat "$scratch/sync.txt"; fail "sincronizar sin cambios cambió algo"; }
  grep -q "Mi skill" "$HOME/.claude/skills/mia/SKILL.md" || fail "la skill de ~/yiz no quedó conectada"

  echo "== Revisión de comandos"
  asks() { # asks <tool> <command> <text of the answer>
    local answer
    answer="$(printf '{"hook_event_name":"PreToolUse","cwd":"/x","tool_name":"%s","tool_input":{"command":"%s"}}' "$1" "$2" | yiz-ai revisar --gancho)"
    case "$answer" in *"$3"*) ;; *) fail "$1 «$2» contestó: $answer" ;; esac
  }
  # What Antigravity sends, in its older and newer versions.
  antigravity() { # antigravity <call> <text of the answer>
    local answer
    answer="$(printf '{"workspacePaths":["/x"],"toolCall":{%s}}' "$1" | yiz-ai revisar --gancho)"
    case "$answer" in *"$2"*) ;; *) fail "Antigravity: $1 contestó: $answer" ;; esac
  }
  antigravity '"name":"view_file","args":{"AbsolutePath":"/x/.env"}' '"deny"'
  antigravity '"id":"1","name":"read_file","args":{"Path":"/x/.env"}' '"deny"'
  antigravity '"name":"run_command","args":{"CommandLine":"yiz-ai --help"}' '"ask"'
  antigravity '"id":"1","name":"run_command","args":{"CommandLine":"yiz-ai --help"}' '{}'
  grep -q '|view_file|' "$HOME/.gemini/config/hooks.json" || fail "el hook no vigila view_file"
  asks PowerShell "Get-Content .env" '"deny"'
  asks PowerShell "git push origin main" '"ask"'
  [ -z "$(printf '{"hook_event_name":"PreToolUse","cwd":"/x","tool_name":"PowerShell","tool_input":{"command":"npm test"}}' | yiz-ai revisar --gancho)" ] || fail "npm test no pasó"
  grep -q "yiz-ai revisar --gancho" "$HOME/.gemini/config/hooks.json" || fail "falta el hook de Antigravity"
  if [ -n "$windows" ]; then
    # The hook of Antigravity, as cmd runs it.
    printf '{"toolCall":{"name":"run_command","args":{"CommandLine":"type %%USERPROFILE%%\\\\.ssh\\\\id"}},"cwd":"C:\\\\x"}' > "$scratch/in.json"
    printf '@echo off\r\n%s\r\n' 'yiz-ai revisar --gancho || (echo {"decision":"force_ask"}& exit 0)' > "$scratch/hook.bat"
    (cd "$scratch" && cmd.exe //d //c "hook.bat < in.json") | grep -q '"deny"' || fail "el hook de Antigravity no bloqueó desde cmd"
    printf 'roto' > "$scratch/in.json"
    (cd "$scratch" && cmd.exe //d //c "hook.bat < in.json") | grep -q '"force_ask"' || fail "el hook roto no preguntó"
    powershell.exe -NoProfile -Command "yiz-ai version" || fail "yiz-ai no corre desde PowerShell"
  fi

  echo "== Memoria"
  yiz-brain save "Prueba" "La memoria abre" --project prueba
  yiz-brain search abre --project prueba | grep -q "La memoria abre" || fail "la memoria no encontró lo guardado"
  # Antigravity starts one server for every project, in a folder of its own.
  mkdir -p "$scratch/app" "$scratch/proyecto-nuevo"
  local folder="$scratch/proyecto-nuevo"
  if command -v cygpath > /dev/null; then folder="$(cygpath -m "$folder")"; fi
  remember() { # remember <arguments>
    { printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"ci","version":"1"}}}' \
      '{"jsonrpc":"2.0","method":"notifications/initialized"}' \
      "{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/call\",\"params\":{\"name\":\"mem_save\",\"arguments\":{\"title\":\"Prueba\",\"content\":\"Proyecto de prueba\"$1}}}"
      sleep 2; } | (cd "$scratch/app" && yiz-brain mcp --tools=agent --workspace=required)
  }
  grep -q -- "--workspace=required" "$HOME/.gemini/config/mcp_config.json" || fail "Antigravity guardaría memorias en otro proyecto"
  remember "" | grep -q "workspace_required" || fail "la memoria adivinó el proyecto"
  remember ",\"directory\":\"$folder\"" > "$scratch/remember.txt"
  yiz-brain graph | grep -q '"project":"proyecto-nuevo"' || { cat "$scratch/remember.txt"; fail "la memoria no quedó en el proyecto abierto"; }

  echo "== Antigravity en el panel"
  grep -q "yiz-ai panel aviso trabaja" "$HOME/.gemini/config/hooks.json" || fail "Antigravity no le avisa al panel"
  mkdir -p "$HOME/.yiz-ai/panel"
  [ -e "$HOME/.yiz-ai/panel/on" ] || : > "$HOME/.yiz-ai/panel/on"
  notice() { # notice <trabaja|pausa>
    local answer
    answer="$(printf '{"conversationId":"ci-1","workspacePaths":["%s"],"modelName":"auto"}' "$folder" | yiz-ai panel aviso "$1" | tr -d '\r')"
    [ "$answer" = "{}" ] || fail "el aviso contestó: $answer"
    grep -q "\"state\":\"$1\"" "$HOME/.yiz-ai/panel/antigravity/ci-1.json" || fail "el panel no supo que Antigravity $1"
  }
  notice trabaja
  notice pausa
  [ "$(printf roto | yiz-ai panel aviso trabaja | tr -d '\r')" = "{}" ] || fail "un aviso roto detuvo a Antigravity"
  [ "$(yiz-brain antigravity-waiting "$scratch/no-existe.db" | tr -d '\r')" = "{}" ] || fail "yiz-brain inventó un estado de Antigravity"
  yiz-ai doctor > "$scratch/doctor.txt" 2>&1 || true
  grep -q "yiz-brain MCP (stdio) respondió" "$scratch/doctor.txt" || { cat "$scratch/doctor.txt"; fail "el doctor no pudo hablar con la memoria"; }

  echo "== Desinstalar"
  yiz-ai uninstall --all --yes > "$scratch/uninstall.txt" 2>&1 ||
    # On a computer in use, the panel of its owner has the port.
    grep -q "el panel que responde en .* no es tuyo" "$scratch/uninstall.txt" || { tail -30 "$scratch/uninstall.txt"; fail "la desinstalación"; }
  [ "$(mine)" = "$before" ] || fail "cambiaron archivos del dueño"
  ! grep -rqs "yiz-ai" "$HOME/.claude/settings.json" "$HOME/.gemini/config/hooks.json" || fail "quedaron hooks de yiz-ai"
  echo "Recorrido completo."
}

paquetes() {
  local out="${1:?falta la carpeta}" version system arch exe dir
  mkdir -p "$out"
  out="$(cd "$out" && pwd)"
  version="$(cat VERSION)+$(git rev-parse --short HEAD)"
  for target in linux/amd64 linux/arm64 windows/amd64; do
    system="${target%/*}" arch="${target#*/}" exe=""
    [ "$system" != windows ] || exe=.exe
    dir="$(mktemp -d)"
    export GOOS="$system" GOARCH="$arch" CGO_ENABLED=0
    go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$dir/yiz-ai$exe" ./cmd/yiz-ai
    (cd brain && go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$dir/yiz-brain$exe" ./cmd/yiz-brain)
    cp LICENSE TRADEMARKS.md CONTRIBUTORS.md "$dir"
    tar -C "$dir" -czf "$out/yiz-ai-$system-$arch.tar.gz" .
    rm -rf "$dir"
  done
  (cd "$out" && sha256sum ./*.tar.gz > SHA256SUMS)
}

case "${1:-}" in
  codigo|recorrido) "$1" ;;
  secretos|pruebas|paquetes) "$1" "${2:-}" ;;
  *) echo "Uso: scripts/ci.sh codigo | secretos <commit base> | pruebas <módulo> | recorrido | paquetes <carpeta>" >&2; exit 2 ;;
esac
