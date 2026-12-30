# yiz-ai

Arnés personal de desarrollo con IA. Configura Claude Code para que trabaje con método, recuerde lo importante y respete tus reglas en cada proyecto.

Está basado en [Gentle AI](https://github.com/Gentleman-Programming/gentle-ai) 5.4.0, de Gentleman Programming. No es un producto oficial de ese proyecto ni tiene su respaldo.

## Qué instala

| Pieza | Para qué sirve |
| --- | --- |
| Orquestador ODD | Claude explora antes de escribir, divide el trabajo grande en tareas, prueba cada cambio y lleva bitácora. |
| Agentes de apoyo | Exploración, escritura y verificación por separado, solo cuando hacen falta. |
| Skills | Commits por unidad de trabajo, revisión adversarial (Judgment Day), documentación, triage de issues y creación de skills. |
| Memoria local | Decisiones y hallazgos guardados con yiz-brain en tu máquina. Nada se sube a la nube. |
| Herramientas | Documentación al día con Context7 y mapa del código con CodeGraph, si las eliges. |
| Barra y temas | Modelo, contexto y uso de tu suscripción a la vista, con dos temas propios: Acero y Cromo. |
| Panel en vivo | Sesiones, tareas, avance, uso de tu suscripción y memoria en una página local que se actualiza sola. |
| Permisos | Claude trabaja solo en lo normal y te pregunta antes de lo delicado: publicar, borrar, instalar o entrar a servidores. |

yiz-ai no envía telemetría.

## Instalación

Necesitas Go 1.25 o posterior, Git y Claude Code.

```bash
git clone https://github.com/PeterRDev3l0per/yiz-ai.git
cd yiz-ai
./scripts/install.sh
```

El script compila `yiz-ai` y su memoria, `yiz-brain`, y los deja en `~/.local/bin`. Después abre el instalador:

```bash
yiz-ai
```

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
| `yiz-ai sync` | Vuelve a aplicar tu configuración. |
| `yiz-ai doctor` | Revisa que todo esté en su lugar. |
| `yiz-ai restore` | Regresa a un respaldo anterior. |
| `yiz-ai uninstall` | Quita lo que instaló yiz-ai y deja lo tuyo. |

Antes de cada cambio se guarda un respaldo en `~/.yiz-ai/backups`.

## Estado

Esta versión trabaja solo con Claude Code. El código de OpenCode, Gemini CLI y Codex se conserva, pero todavía no se ofrece.

## Documentación

- [Uso y comandos](docs/uso.md)
- [Piezas que instala](docs/piezas.md)
- [Memoria](docs/memoria.md)
- [Respaldos](docs/respaldos.md)
- [Arquitectura y desarrollo](docs/arquitectura.md)

## Créditos y licencia

Licencia [MIT](LICENSE). Conserva los derechos de autor de Gentleman Programming y de quienes [contribuyeron a Gentle AI](CONTRIBUTORS.md). La memoria, `yiz-brain`, está basada en Engram de Alan Buscaglia (MIT). Gentle AI y Engram son marcas de Alan Buscaglia; consulta la [política de marcas](TRADEMARKS.md).
