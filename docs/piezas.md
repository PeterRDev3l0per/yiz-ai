# Piezas que instala

| Pieza | ID | Qué hace |
| --- | --- | --- |
| Memoria | `brain` | Conecta yiz-brain para que Claude recuerde decisiones, errores resueltos y convenciones entre sesiones. |
| Skills | `skills` | Instrucciones especializadas que Claude carga solo cuando las necesita. |
| Documentación al día | `context7` | Consulta la documentación vigente de librerías y frameworks. |
| Persona | `persona` | Define el tono de la conversación. `mexicana` te habla de tú, como un colega de aquí; `neutral` no tiene tono regional. Lo técnico queda en inglés. |
| Permisos | `permissions` | Modo de trabajo y archivos bloqueados. |
| Revisión con GGA | `gga` | Revisa los cambios antes de cada commit, en los proyectos donde la actives. |
| Barra de estado | `statusline` | Modelo, contexto y uso de tu suscripción bajo la caja de texto. |
| Temas yiz-ai | `claude-theme` | Acero y Cromo. Acero queda activo si no habías elegido un tema; cámbialo con `/theme`. |

El método ODD, los agentes de apoyo y las reglas para trabajar en servidores remotos se instalan siempre.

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
- **Lo que pregunta:** publicar (`git push`, pull requests, paquetes), borrar (`rm`, `git clean`, `git reset --hard`), instalar (`npm install`, `pip install`, `sudo` y similares) y trabajar en servidores (`ssh`, `scp`, `kubectl apply`).
- **Lo que bloquea:** leer o editar archivos `.env`, llaves privadas, credenciales de AWS y GitHub, `~/.ssh` y carpetas `secrets`, y borrar tu carpeta personal o el disco completo.

Las reglas reconocen la forma común de cada comando, no todas las maneras de lograr lo mismo. Ayudan a que no se te pase algo; no sustituyen a un entorno aislado.

Si ya elegiste un modo, o ya tienes tus propias listas, se respetan. yiz-ai solo agrega lo que falta.

## GGA

La instalación deja el programa en tu equipo, pero no lo activa en ningún proyecto. Para activarlo en uno:

```bash
gga init
gga install
```

## Dónde queda todo

| Ruta | Contenido |
| --- | --- |
| `~/.claude/CLAUDE.md` | Instrucciones, entre marcas `<!-- yiz-ai:... -->`. Lo que escribas fuera de ellas se conserva. |
| `~/.claude/skills/` | Skills |
| `~/.claude/agents/` | Agentes de apoyo |
| `~/.claude/themes/` | Temas Acero y Cromo |
| `~/.claude/output-styles/` | Estilo de la persona |
| `~/.claude/settings.json` | Hooks, permisos y estilo activo |
| `~/.yiz-ai/` | Lo que elegiste al instalar y los respaldos |

GGA respeta el proveedor de IA que ya tengas configurado. Si tu archivo de GGA tiene algo que yiz-ai no reconoce, no lo modifica y te avisa.
