# Piezas que instala

| Pieza | ID | Qué hace |
| --- | --- | --- |
| Memoria | `brain` | Conecta yiz-brain para que Claude recuerde decisiones, errores resueltos y convenciones entre sesiones. |
| Skills | `skills` | Instrucciones especializadas que Claude carga solo cuando las necesita. |
| Documentación al día | `context7` | Consulta la documentación vigente de librerías y frameworks. |
| Persona | `persona` | Define el tono de la conversación. `mexicana` te habla de tú, como un colega de aquí; `neutral` no tiene tono regional. Lo técnico queda en inglés. |
| Permisos | `permissions` | Modo de trabajo y archivos bloqueados. |
| Barra de estado | `statusline` | Modelo, contexto y uso de tu suscripción bajo la caja de texto. |
| Temas yiz-ai | `claude-theme` | Acero y Cromo. Acero queda activo si no habías elegido un tema; cámbialo con `/theme`. |

El método ODD, los agentes de apoyo, las [reglas de seguridad](uso.md#reglas-de-seguridad), la de [documentos al día](uso.md#documentos-al-día) y las reglas para trabajar en servidores remotos se instalan siempre.

El guardia de commits viene incluido, apagado. Lo enciendes en cada proyecto con `yiz-ai guardia on`; cómo funciona está en [Uso](uso.md#guardia-de-commits).

También viene el [revisor de extensiones](uso.md#revisar-antes-de-instalar), `yiz-ai revisar`. En Claude Code y Antigravity se instala con un hook que lo usa solo antes de instalar algo. En Antigravity, ese hook también le avisa al [panel](uso.md#antigravity) en qué va cada sesión.

## Paquetes

| Paquete | ID | Incluye |
| --- | --- | --- |
| Completo | `full-yiz` | Todas las piezas |
| Desarrollo | `ecosystem-only` | Todas, menos permisos |
| Solo memoria | `minimal` | Memoria y persona |
| A la medida | `custom` | Lo que elijas |

## Skills

| Skill | Para qué sirve |
| --- | --- |
| `judgment-day` | Dos jueces revisan el mismo cambio sin ver la opinión del otro. |
| `artifact-catchup` | Pone al día todos los documentos del proyecto antes de entregar. |
| `diagrams` | Dibuja la arquitectura, los flujos, los datos y el código del proyecto con [`yiz-ai diagrama`](uso.md#diagramas). |
| `work-unit-commits` | Divide el trabajo en commits que se entienden solos. |
| `branch-pr` | Prepara ramas y pull requests. |
| `chained-pr` | Parte un cambio grande en varios pull requests. |
| `issue-creation` | Redacta issues con evidencia. |
| `systemic-issue-triage` | Agrupa issues por su causa raíz. |
| `cognitive-doc-design` | Escribe documentación fácil de leer. |
| `comment-writer` | Redacta comentarios claros y amables. |
| `go-testing` | Pruebas en Go. |
| `skill-creator` | Crea skills nuevas. |
| `skill-improver` | Mejora skills existentes. |
| `skill-registry` | Mantiene el índice de skills del proyecto. |

## Permisos

Esta pieza escribe tres cosas en `~/.claude/settings.json`:

- **Modo `auto`:** Claude lee, edita y corre pruebas sin preguntarte. Un revisor de Claude Code bloquea las acciones que considera riesgosas.
- **Lo que pregunta:** publicar (`git push`, pull requests, paquetes), borrar (`rm`, `git clean`, `git reset --hard`), instalar (`npm install`, `pip install`, `sudo` y similares), trabajar en servidores (`ssh`, `scp`, `kubectl apply`), apagar el guardia, aprobar una extensión revisada y cambiar la carpeta de hooks de git.
- **Lo que bloquea:** saltarse el guardia (`--no-verify`), leer o editar archivos `.env`, llaves privadas, credenciales de AWS y GitHub, `~/.ssh` y carpetas `secrets`, cambiar a mano lo que aprobaste, y borrar tu carpeta personal o el disco completo.

Las reglas reconocen la forma común de cada comando, no todas las maneras de lograr lo mismo. Ayudan a que no se te pase algo; no sustituyen a un entorno aislado.

Si ya elegiste un modo, o ya tienes tus propias listas, se respetan. yiz-ai solo agrega lo que falta. Una lista que conserva todo lo que yiz-ai puso recibe también las reglas nuevas, y si quitas una de ellas vuelve en la siguiente sincronización.

En Windows, Claude Code también puede usar PowerShell, que esta lista no cubre. Ahí el [hook de yiz-ai](uso.md#windows) aplica los mismos criterios a las formas comunes de cada comando.

En Antigravity no se escribe ninguna lista de permisos: su app guarda los tuyos aparte. El [hook de yiz-ai](uso.md#antigravity) aplica ahí lo mismo que pregunta y bloquea esta lista, y se instala siempre.

## Dónde queda todo

| Ruta | Contenido |
| --- | --- |
| `~/.claude/CLAUDE.md` | Instrucciones, entre marcas `<!-- yiz-ai:... -->`. Lo que escribas fuera de ellas se conserva. |
| `~/.claude/skills/` | Skills |
| `~/yiz/` | Tus reglas y skills. Es tuya: yiz-ai la lee y nunca la modifica. |
| `~/.claude/agents/` | Agentes de apoyo |
| `~/.claude/themes/` | Temas Acero y Cromo |
| `~/.claude/output-styles/` | Estilo de la persona |
| `~/.claude/settings.json` | Hooks, permisos y estilo activo |
| `~/.gemini/config/` | En Antigravity: reglas `rules/yiz-ai-*.md`, `skills/`, `agents/`, el servidor de memoria en `mcp_config.json` y la entrada `yiz-ai` de `hooks.json` |
| `~/.yiz-ai/` | Lo que elegiste al instalar, los respaldos, las extensiones que aprobaste y el motor de los diagramas |
