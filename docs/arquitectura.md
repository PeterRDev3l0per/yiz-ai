# Arquitectura y desarrollo

yiz-ai es un programa en Go. Lee lo que elegiste, arma un plan, guarda un respaldo y escribe la configuración de Claude Code. Si un paso falla, deshace los anteriores.

```
cmd/yiz-ai/        Entrada del programa
internal/
  app/             Comandos y ayuda
  cli/             Instalación, sincronización, diagnóstico y restauración
  tui/             Instalador con menús (Bubble Tea)
  model/           Tipos: agentes, piezas, paquetes, personas
  catalog/         Lo que se ofrece en los menús
  planner/         Orden y dependencias de las piezas
  pipeline/        Ejecución por etapas y regreso si algo falla
  backup/          Respaldos
  state/           Lo que elegiste al instalar
  assets/          Instrucciones, agentes, skills y personas que se instalan
  agents/          Rutas y formatos de cada agente
  components/
    agentguidance/
    agenthooks/
    communitytool/
    brain/
    filemerge/
    geminimodules/
    mcp/
    mutationjournal/
    nativeagents/
    opencodeagents/
    opencodedefault/
    opencodeplugin/
    opencoderuntimeplugins/
    permissions/
    persona/
    preferences/
    skills/
    statusline/
    theme/
    uninstall/
  skillregistry/   Índice de skills por proyecto
  verify/          Revisión después de instalar
  doctor/          Diagnóstico y sus remedios
  guard/           Guardia de commits y push
  intake/          Revisor de extensiones
  panel/           Panel en vivo
scripts/           Compilar e instalar
odd/tasks/         Bitácora de cada trabajo grande
odd/backlog.md     Ideas aprobadas que esperan turno
testdata/          Resultados esperados de las pruebas
```

## Agentes que se ofrecen

`internal/catalog/agents.go` tiene la lista `offeredAgents`. Hoy solo incluye Claude Code. El código y las pruebas de OpenCode, Gemini CLI y Codex se conservan; para ofrecer uno basta agregarlo a esa lista.

## Pruebas

Corre las pruebas siempre con una carpeta personal temporal, para que nada toque tu configuración:

```bash
HOME="$(mktemp -d)" GOPATH="$(go env GOPATH)" GOCACHE="$(go env GOCACHE)" go test ./...
```

El instalador se revisa además con capturas de la terminal.

## Reglas del repositorio

- El trabajo va en una rama. `main` avanza solo con pruebas en verde y el visto bueno de quien mantiene el proyecto.
- Los commits siguen Conventional Commits.
- El código y lo que lee Claude van en inglés. El instalador y la documentación, en español.

## Relación con Gentle AI

La memoria, yiz-brain, vive en `brain/` como módulo aparte; está basada en Engram de Alan Buscaglia (MIT), y Engram es su marca.

yiz-ai partió de Gentle AI 5.4.0 y conserva su historial. No se actualiza desde ese proyecto: las mejoras que valgan la pena se traen a mano. Se quitaron la telemetría, el desarrollo guiado por recibos (RDD), gentle-shell, Pi, otros 13 agentes, el actualizador y la publicación de versiones.
