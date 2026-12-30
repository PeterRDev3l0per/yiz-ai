# Memoria

La memoria es `yiz-brain`, un programa propio que se compila desde este mismo clon. Está basado en [Engram](https://github.com/Gentleman-Programming/engram), de Alan Buscaglia (licencia MIT); Engram es su marca. Todo se guarda en una base de datos de tu máquina, en `~/.yiz-brain`. No hay sincronización en la nube.

## Instalación

`./scripts/install.sh` deja `yiz-ai` y `yiz-brain` en la misma carpeta. Si falta `yiz-brain`, `yiz-ai install` y `yiz-ai sync` se detienen antes de escribir y te piden correr el script.

En Claude Code se registra un servidor MCP llamado `yiz-brain` y el protocolo de memoria en `CLAUDE.md`. No se instala ningún plugin. En Antigravity el servidor va en `~/.gemini/config/mcp_config.json`, junto a los que ya tengas, y el protocolo en sus reglas globales.

Si ya usas Engram, yiz-ai no lee, cambia ni borra tu instalación, su plugin ni su servidor MCP. Para traer tus recuerdos:

```bash
yiz-brain import-engram
```

## Qué recuerda

Claude guarda por su cuenta decisiones, errores resueltos con su causa, convenciones, hallazgos y preferencias tuyas. Al empezar una sesión consulta lo reciente, y busca más cuando mencionas trabajo anterior.

Cada recuerdo pertenece a un proyecto, que se detecta por el repositorio de Git o el nombre de la carpeta.

## Consultarla tú

```bash
yiz-brain tui
yiz-brain search "autenticación"
```

## Proyectos con nombre repetido

Si el mismo proyecto aparece con dos nombres:

```bash
yiz-brain projects list
yiz-brain projects consolidate
```
