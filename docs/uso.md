# Uso y comandos

## Cómo trabaja Claude con yiz-ai

El método se llama ODD (Organic Driven Development) y corre solo en cada petición:

1. **Autorización.** Distingue si pediste un cambio o solo una explicación. Sin permiso no escribe nada.
2. **Exploración.** Lee el código que necesita antes de proponer.
3. **Tamaño.** Lo pequeño lo hace directo. Un trabajo es grande cuando nadie podría retomarlo solo con tu petición y el `git diff`.
4. **Bitácora.** Para lo grande crea `odd/tasks/<nombre>.md` con tu petición textual, los requisitos, las tareas y el avance. Guarda una copia en la memoria.
5. **Tareas con pruebas.** Escribe primero la prueba cuando se puede, después el cambio, y marca una tarea como terminada solo con evidencia.
6. **Cierre.** Reporta qué quedó, qué falló y qué falta. Publicar, abrir un PR o integrar lo decides tú.

Usa agentes de apoyo solo cuando hacen falta: para explorar mucho código, para trabajo en paralelo o para verificar un cambio de alto riesgo.

## Comandos

| Comando | Qué hace |
| --- | --- |
| `yiz-ai` | Abre el instalador con menús. |
| `yiz-ai install` | Instala y configura. |
| `yiz-ai sync` | Vuelve a aplicar la configuración que elegiste. |
| `yiz-ai doctor` | Revisa que todo esté en su lugar. |
| `yiz-ai update` | Busca versiones nuevas de Engram y GGA. |
| `yiz-ai upgrade` | Las instala. |
| `yiz-ai compact` | Muestra o cambia cuándo se compacta la conversación. |
| `yiz-ai restore` | Regresa a un respaldo. |
| `yiz-ai uninstall` | Quita lo que instaló yiz-ai. |
| `yiz-ai skill-registry refresh` | Actualiza el índice de skills del proyecto. |
| `yiz-ai codegraph init` | Crea el mapa del código de un proyecto. |
| `yiz-ai version` | Muestra la versión. |

## Instalar sin menús

```bash
yiz-ai install --agent claude-code --dry-run
yiz-ai install --agent claude-code --preset ecosystem-only --persona neutral
yiz-ai install --agent claude-code --component persona,skills --skill judgment-day
```

| Opción | Valores |
| --- | --- |
| `--agent` | `claude-code` |
| `--preset` | `full-gentleman` (completo), `ecosystem-only` (desarrollo), `minimal` (solo memoria), `custom` |
| `--component` | `engram`, `skills`, `context7`, `persona`, `permissions`, `gga`, `statusline`, `claude-theme` |
| `--skill` | Una o varias skills, separadas por comas. Necesita la pieza `skills`. |
| `--persona` | `gentleman`, `neutral` o `custom`. Las dos primeras necesitan la pieza `persona`. |
| `--scope` | `global` o `workspace` (solo el proyecto actual) |
| `--dry-run` | Muestra el plan y no escribe nada. |

## Sincronizar

```bash
yiz-ai sync --dry-run
yiz-ai sync
```

Úsalo después de compilar una versión nueva de yiz-ai. Actualiza las partes que administra y conserva lo que agregaste fuera de sus marcas.

## Desinstalar

```bash
yiz-ai uninstall --agent claude-code
yiz-ai uninstall --all
```

Pide confirmación, a menos que agregues `--yes`. Antes de borrar guarda un respaldo.

## Actualizar yiz-ai

yiz-ai no se actualiza solo ni busca versiones en internet. Para tener la más reciente:

```bash
git pull
./scripts/install.sh
yiz-ai sync
```

## La barra de Claude Code

yiz-ai agrega una línea bajo la caja de texto:

```text
yiz-ai: listo  │  Opus 5.6 alto  │  contexto ▰▰▱▱▱▱▱▱▱▱ 23% (161k)  │  5 h 24% hasta 16:00  │  semana 41%
```

- **contexto:** cuánto falta para que Claude compacte la conversación de esta sesión.
- **5 h** y **semana:** lo que llevas usado de tu suscripción, sumando todas tus sesiones. Aparecen después de la primera respuesta.

Los datos los entrega Claude Code; la barra no gasta tokens. Si la terminal es angosta, se queda con lo esencial. Si ya tienes otra barra, yiz-ai la respeta.

## Cuándo compactar

Se cambia en el menú **Compactación** o con un comando:

```bash
yiz-ai compact
yiz-ai compact 40
yiz-ai compact auto
```

El porcentaje es sobre una ventana de 1 millón de tokens. `auto` es lo recomendado: Anthropic lo ajusta para cada modelo y hoy equivale a cerca de 400 mil. Un valor más alto conserva más detalle, pero cada respuesta vuelve a leer una conversación más larga y gasta más.
