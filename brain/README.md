# yiz-brain

Memoria persistente y local para agentes de IA. Un solo binario en Go con SQLite: servidor MCP (herramientas `mem_*`), API HTTP local, interfaz de terminal y plugins para Claude Code, OpenCode y Codex.

Todo se queda en tu equipo. Los datos viven en `~/.yiz-brain/yiz-brain.db` y puede convivir con Engram: usa otra carpeta, otro puerto (7447), otro proceso y otro nombre MCP.

## Instalación

Se compila desde un clon:

```sh
cd brain
go install ./cmd/yiz-brain
yiz-brain setup claude-code   # o: codex, opencode
```

Para Claude Code se requieren `jq` y `curl`. `setup` escribe el marketplace local de plugins en `~/.yiz-brain/marketplace`, instala el plugin `yiz-brain` y registra el servidor MCP.

## Comandos

| Comando | Qué hace |
| --- | --- |
| `yiz-brain mcp [--tools=agent] [--workspace=required]` | Servidor MCP por stdio. Con `--workspace=required`, cada llamada dice su carpeta o proyecto |
| `yiz-brain serve [puerto]` | API HTTP local |
| `yiz-brain run -d`, `ps`, `stop`, `restart`, `logs` | Daemon local |
| `yiz-brain tui` | Interfaz de terminal |
| `yiz-brain search`, `save`, `context`, `timeline`, `stats`, `delete` | Trabajar con las memorias |
| `yiz-brain sync` | Sincronizar con la carpeta `.yiz-brain/` del proyecto (Git) |
| `yiz-brain export`, `import` | Respaldo en JSON |
| `yiz-brain import-engram [--from <carpeta>] [--dry-run]` | Copiar las memorias de Engram (por omisión `~/.engram`) sin modificarlas; se puede repetir |
| `yiz-brain projects`, `conflicts`, `doctor` | Mantenimiento y diagnóstico |
| `yiz-brain obsidian-export` | Exportar a una bóveda de Obsidian |
| `yiz-brain setup <agente>` | Conectar un agente |

`yiz-brain help` muestra todas las opciones y variables de entorno (`YIZ_BRAIN_*`).

## Créditos

yiz-brain deriva de [Engram](https://github.com/Gentleman-Programming/engram) v3.9.0, de Alan Buscaglia y sus colaboradores, bajo licencia MIT. Ver [LICENSE](LICENSE) y [TRADEMARKS.md](TRADEMARKS.md).
