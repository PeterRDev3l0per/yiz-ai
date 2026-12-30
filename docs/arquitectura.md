# Arquitectura y desarrollo

yiz-ai es un programa en Go. Lee lo que elegiste, arma un plan, guarda un respaldo y escribe la configuración de Claude Code y Antigravity. Si un paso falla, deshace los anteriores.

<picture><source media="(prefers-color-scheme: light)" srcset="diagramas/yiz-ai-light.svg"><img src="diagramas/yiz-ai-dark.svg" alt="yiz-ai configura tu asistente, que recuerda en yiz-brain y pasa por el guardia y el revisor" width="100%"></picture>

El camino de un cambio, desde que lo pides hasta que llega a `main`:

<picture><source media="(prefers-color-scheme: light)" srcset="diagramas/de-la-peticion-a-main-light.svg"><img src="diagramas/de-la-peticion-a-main-dark.svg" alt="La petición pasa por la exploración, tu aprobación, la construcción, el guardia, los documentos y tu OK final" width="100%"></picture>

Se dibujan con `yiz-ai diagrama docs/diagramas/<nombre>.json --svg`.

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
    antigravityrules/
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
  dirlink/         Enlaces a tus carpetas, también en Windows
  skillregistry/   Índice de skills por proyecto
  verify/          Revisión después de instalar
  doctor/          Diagnóstico y sus remedios
  guard/           Guardia de commits y push
  intake/          Revisor de extensiones
  diagrams/        Diagramas: guías y motor de dibujo (Node)
  panel/           Panel en vivo
scripts/           Compilar, instalar y probar
odd/tasks/         Bitácora de cada trabajo grande
odd/backlog.md     Ideas aprobadas que esperan turno
testdata/          Resultados esperados de las pruebas
```

## Agentes que se ofrecen

`internal/catalog/agents.go` tiene la lista `offeredAgents`. Hoy incluye Claude Code y Antigravity. El código y las pruebas de OpenCode, Gemini CLI y Codex se conservan; para ofrecer uno basta agregarlo a esa lista.

## Pruebas

Corre las pruebas siempre con una carpeta personal temporal, para que nada toque tu configuración:

```bash
./scripts/test.sh                    # yiz-ai
(cd brain && ../scripts/test.sh)     # yiz-brain
./scripts/test.sh ./internal/cli     # una sola carpeta
```

El script crea esa carpeta y la borra al terminar. El [guardia](uso.md#guardia-de-commits) lo corre antes de cada commit; la lista está en `.yiz-ai/guardia.json`. Enciéndelo una vez en tu clon con `yiz-ai guardia on`.

El instalador se revisa además con capturas de la terminal.

## Reglas del repositorio

- El trabajo va en una rama. `main` avanza solo con pruebas en verde y el visto bueno de quien mantiene el proyecto.
- Los commits siguen Conventional Commits.
- El código y lo que lee Claude van en inglés. El instalador y la documentación, en español.

## Motor de los diagramas

`internal/diagrams/engine` es una copia recortada de [Archify](https://github.com/tt-a1i/archify) 3.5.0 (Apache-2.0). [CHANGES.md](../internal/diagrams/engine/CHANGES.md) dice qué se quitó, qué cambió y cómo traer una versión nueva. Una prueba dibuja el ejemplo de cada guía y otra confirma que el motor no abra conexiones. Sin Node, las pruebas que dibujan se saltan.

## Relación con Gentle AI

La memoria, yiz-brain, vive en `brain/` como módulo aparte; está basada en Engram de Alan Buscaglia (MIT), y Engram es su marca.

yiz-ai partió de Gentle AI 5.4.0 y conserva su historial. No se actualiza desde ese proyecto: las mejoras que valgan la pena se traen a mano. Se quitaron la telemetría, el desarrollo guiado por recibos (RDD), gentle-shell, Pi, otros 13 agentes, el actualizador y la publicación de versiones.
