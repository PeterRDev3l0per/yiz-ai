<h1 align="center"><img src="docs/img/banner.webp" alt="yiz-ai: tu arnés de desarrollo con IA" width="100%"></h1>

Configura Claude Code y Google Antigravity para que trabajen con método, recuerden lo importante y respeten tus reglas en cada proyecto. Todo vive en tu equipo.

[![Presentación de yiz-ai](docs/img/presentacion.jpg)](docs/img/presentacion.mp4)

<p align="center"><a href="docs/img/presentacion.mp4">Ver la presentación (con sonido)</a> · <a href="#instalación">Instalar</a> · <a href="docs/uso.md">Uso y comandos</a></p>

## Tu trabajo, en vivo

`yiz-ai panel` abre una página local que se actualiza sola: qué hace cada sesión de Claude Code y de [Antigravity](docs/uso.md#antigravity), cuáles te esperan, el avance de cada proyecto y cuánto llevas de tu suscripción de Claude.

![El panel mientras una sesión termina una tarea y guarda una memoria](docs/img/panel.webp)

| Tablero | Memoria |
| --- | --- |
| ![Tablero con las tareas en Backlog, En curso, Te toca a ti y Listo](docs/img/tablero.jpg) | ![Memorias conectadas, con una abierta](docs/img/memorias.jpg) |
| Las tarjetas se mueven solas conforme avanza el trabajo. | Decisiones y hallazgos de todos tus proyectos, con un color para cada uno y buscador. |

La barra de Claude Code te da lo esencial sin salir de la conversación:

![Barra con el modelo, el contexto y el uso de la suscripción](docs/img/barra.png)

## Explica tu producto con diagramas

Pide «explícame la arquitectura» o «dibuja el flujo de una compra» y tu asistente lo dibuja: arquitectura, procesos de negocio, secuencias, tablas y seis tipos más. Con `yiz-ai diagrama codigo` ves cómo se conecta todo tu código, en un mapa de estrellas y en un árbol 3D. Se hacen en tu equipo y sin internet. [Cómo se usan](docs/uso.md#diagramas).

<picture><source media="(prefers-color-scheme: light)" srcset="docs/diagramas/yiz-ai-light.svg"><img src="docs/diagramas/yiz-ai-dark.svg" alt="yiz-ai por dentro, dibujado con yiz-ai" width="100%"></picture>

## Qué instala

| Pieza | Para qué sirve |
| --- | --- |
| Orquestador ODD | Claude explora antes de escribir, divide el trabajo grande en tareas, prueba cada cambio y lleva bitácora. |
| Agentes de apoyo | Exploración, escritura y verificación por separado, solo cuando hacen falta. |
| Skills | Documentos siempre al día, diagramas del proyecto, commits por unidad de trabajo, revisión adversarial (Judgment Day), documentación clara, triage de issues y creación de skills. |
| Memoria local | Decisiones y hallazgos guardados con yiz-brain en tu máquina. Nada se sube a la nube. |
| Herramientas | Documentación al día con Context7 y mapa del código con CodeGraph, si las eliges. |
| Barra y temas | Modelo, contexto y uso de tu suscripción a la vista, con dos temas propios: Acero y Cromo. |
| Panel en vivo | Sesiones, tareas, avance, uso de tu suscripción y memoria en una página local que se actualiza sola. |
| Permisos | Claude trabaja solo en lo normal y te pregunta antes de lo delicado: publicar, borrar, instalar o entrar a servidores. |

yiz-ai no envía telemetría.

La memoria también se consulta desde la terminal, con `yiz-brain tui`:

![yiz-brain en la terminal, con una memoria abierta](docs/img/yiz-brain.png)

## Instalación

Necesitas Go 1.25 o posterior, Git y tu asistente: Claude Code, [Antigravity](docs/uso.md#antigravity) o los dos. Los diagramas usan además Node 18 o posterior. Funciona en Linux y en Windows, donde se instala desde [Git Bash](docs/uso.md#windows).

```bash
git clone https://github.com/PeterRDev3l0per/yiz-ai.git
cd yiz-ai
./scripts/install.sh
```

El script compila `yiz-ai` y su memoria, `yiz-brain`, y los deja en `~/.local/bin`. Después abre el instalador:

```bash
yiz-ai
```

![El instalador, con el plan completo antes de confirmar](docs/img/instalador.png)

Si prefieres hacerlo sin menús:

```bash
yiz-ai install --agent claude-code --dry-run
yiz-ai install --agent claude-code
```

Con `--dry-run` ves el plan completo y no se escribe nada.

## Uso diario

| Comando | Qué hace |
| --- | --- |
| `yiz-ai` | Abre el instalador con menús. |
| `yiz-ai panel` | Abre tu panel en vivo. |
| `yiz-ai revisar <origen>` | Dice si una skill, un plugin o un paquete es seguro antes de instalarlo. Sin IA. En Claude Code y Antigravity se usa solo. |
| `yiz-ai diagrama <archivo>` | Dibuja un diagrama del proyecto, sin internet. |
| `yiz-ai diagrama codigo` | Dibuja cómo se conecta el código del proyecto. Sin IA. |
| `yiz-ai guardia on` | Revisa cada commit y cada push de ese proyecto: contraseñas y pruebas. Sin IA. |
| `yiz-ai sync` | Vuelve a aplicar tu configuración. |
| `yiz-ai doctor` | Revisa que todo esté en su lugar. |
| `yiz-ai restore` | Regresa a un respaldo anterior. |
| `yiz-ai uninstall` | Quita lo que instaló yiz-ai y deja lo tuyo. |

Antes de cada cambio se guarda un respaldo en `~/.yiz-ai/backups`.

## Estado

Esta versión trabaja con Claude Code y Antigravity. El panel muestra las sesiones de los dos. La barra de estado y los temas son solo de Claude Code. No se ofrecen otros asistentes.

## Documentación

- [Uso y comandos](docs/uso.md)
- [Piezas que instala](docs/piezas.md)
- [Memoria](docs/memoria.md)
- [Respaldos](docs/respaldos.md)
- [Arquitectura y desarrollo](docs/arquitectura.md)

## Créditos y licencia

yiz-ai está basado en [Gentle AI](https://github.com/Gentleman-Programming/gentle-ai) 5.4.0, de Gentleman Programming. No es un producto oficial de ese proyecto ni tiene su respaldo.

Licencia [MIT](LICENSE). Conserva los derechos de autor de Gentleman Programming y de quienes [contribuyeron a Gentle AI](CONTRIBUTORS.md). La memoria, `yiz-brain`, está basada en Engram de Alan Buscaglia (MIT). Los diagramas usan una copia modificada de [Archify](https://github.com/tt-a1i/archify), de tt-a1i y Cocoon AI ([Apache-2.0](internal/diagrams/engine/LICENSE)), y el mapa del código sigue el diseño de su análisis de código, de theshyfan ([MIT](internal/diagrams/codemap/LICENSE)). Gentle AI y Engram son marcas de Alan Buscaglia; consulta la [política de marcas](TRADEMARKS.md).
