# Preferencias separadas del núcleo

Estado: aprobado por el dueño el 2026-12-30.

## Para qué

Las reglas y skills propias deben vivir en una carpeta del dueño, con historial, y servir con cualquier modelo o programa. yiz-ai solo las conecta: nunca las escribe, y actualizarlo o desinstalarlo no las toca.

**Objetivos**

- Una sola fuente en archivos de texto, legible sin yiz-ai.
- Editar una regla o una skill vale desde la siguiente sesión, sin pasos extra.
- Mismo resultado para la misma entrada, sin IA ni tokens.
- Cada problema se reporta con su solución.

**Fuera de alcance**

- Editor de preferencias en el menú o en el panel.
- Subir la carpeta a GitHub. Nace local; publicarla es otra decisión.
- El conocimiento de cada proyecto: se queda en su repositorio y en yiz-brain.
- SDD: el dueño canceló ese trabajo el 30 de diciembre de 2026. Las mediciones están en `odd/archive/odd-sdd-benchmark.md`.
- Los agentes y comandos propios de Claude (`~/.claude/agents`, `~/.claude/commands`).

## Cómo está hoy

Medido el 2026-12-30 con yiz-ai `0.2.0+e58992517`.

| Hecho | Evidencia |
| --- | --- |
| Las reglas propias ocupan 28.8 KB de los 103.2 KB de `~/.claude/CLAUDE.md`. | Bytes antes y después de la marca `yiz-ai:persona`. |
| Instalar, sincronizar, cambiar de persona y desinstalar conservan una regla propia. | Ensayo en una carpeta personal temporal. |
| Si una skill propia enlazada se llama igual que una del núcleo, la instalación escribe a través del enlace y pisa la propia. | Mismo ensayo, con `skill-creator`. |
| Hay 14 skills propias y 8 del núcleo instaladas. | Comparación con `internal/assets/skills`. |
| Cuatro archivos de `_shared` ya no pertenecen al núcleo y las skills propias usan al menos tres. | Misma comparación y búsqueda de referencias. |
| Dos skills propias apuntan a archivos que no existen: `openspec-convention.md` y `sdd-phase-common.md`. | `ls` en `~/.claude/skills/_shared`. |

## Caminos considerados

| Camino | A favor | En contra |
| --- | --- | --- |
| **A. yiz-ai reparte las preferencias (elegido por el dueño)** | Sirve para otros programas; `doctor` puede revisarlo. | Más código y pruebas. |
| B. Solo enlaces de Claude | Casi sin código. | Solo sirve en Claude; nadie avisa si algo se rompe. |

## Diseño

### La carpeta

```
~/yiz/
  LEEME.md
  reglas/        Un archivo .md por regla
  skills/        Una carpeta por skill, con su SKILL.md
    _shared/     Textos que comparten las skills propias
  archivo/      Lo retirado; nunca se carga
```

- Es un repositorio git local, sin remoto.
- Está fuera de `~/.yiz-ai`, que pertenece al programa.
- yiz-ai no escribe dentro, salvo al crearla con `yiz-ai preferencias iniciar`. Ese comando no sobrescribe nada de lo que encuentre.
- Los commits los hace el dueño, o Claude cuando él lo pide.

### Reglas

En **Claude Code**, yiz-ai escribe una sección administrada al inicio de `~/.claude/CLAUDE.md`, con una línea por archivo y en orden alfabético:

```
<!-- yiz-ai:preferences -->
@~/yiz/reglas/como-me-hablas.md
@~/yiz/reglas/evidencia.md
<!-- /yiz-ai:preferences -->
```

Claude Code documenta esta forma de importar y, en el archivo personal, la carga sin pedir permiso ([documentación](https://code.claude.com/docs/en/memory)). Editar una regla vale en la siguiente sesión. Agregar, renombrar o quitar un archivo requiere `yiz-ai sync`.

En **los demás programas**, la misma sección lleva el texto completo de las reglas y se renueva con cada `sync`. Funciona aunque no sepan importar. Se prueba con los adaptadores que ya existen, y se activa cuando el instalador los ofrezca.

Importar no ahorra tokens: Claude carga los archivos completos. El ahorro viene de la limpieza.

### Skills

- Cada carpeta de `~/yiz/skills` se conecta con un enlace en la carpeta de skills del programa.
- Los archivos de `~/yiz/skills/_shared` se enlazan uno por uno, porque el núcleo tiene su propia carpeta `_shared`.
- **Mismo nombre que una skill del núcleo:** gana la del dueño. El núcleo no instala la suya y `doctor` lo informa.
- **Mismo nombre que un archivo de `_shared` del núcleo:** gana el núcleo, porque sus skills dependen de él. `doctor` pide renombrar el propio.
- **Protección general:** al instalar skills, yiz-ai nunca escribe a través de un enlace.
- **Carpeta real en el lugar del enlace:** si es la copia del núcleo sin cambios, se reemplaza. Si no, se deja intacta y se explica cómo moverla.

### Comandos

| Comando | Qué hace |
| --- | --- |
| `yiz-ai preferencias` | Lista reglas y skills, su peso en KB y los problemas encontrados. |
| `yiz-ai preferencias iniciar` | Crea la carpeta y su historial. |
| `yiz-ai sync` e `install` | Conectan lo que haya en la carpeta. |
| `yiz-ai doctor` | Revisa la conexión. |
| `yiz-ai uninstall` | Quita la sección y los enlaces que apuntan a `~/yiz`. Nunca toca la carpeta. |

`doctor` avisa cuando:

- falta la carpeta, una regla sin conectar o un enlace roto;
- un nombre está repetido con el núcleo;
- una skill propia menciona un archivo que no existe;
- una regla contiene un `@ruta` que Claude importaría sin querer;
- hay cambios sin guardar en el historial.

### Si algo falla

- **Sin `~/yiz` y sin conexión previa:** yiz-ai trabaja igual que hoy.
- **La carpeta desaparece después de conectarla:** `sync` no borra la conexión, avisa cómo recuperar la carpeta y termina el resto.
- **Un paso falla a la mitad:** se deshace como cualquier otro paso de la instalación. Los respaldos de yiz-ai cubren `CLAUDE.md`; los enlaces se recrean con `sync`.

## La mudanza

Se hace una sola vez, a mano y con respaldo previo. No necesita código propio.

1. Respaldar `~/.claude/CLAUDE.md` y `~/.claude/skills`.
2. Copiar cada regla a su archivo, **sin cambiar una letra**, y comprobar que juntas son idénticas al original.
3. Copiar las 14 skills propias y los cuatro archivos de `_shared`, y comparar byte por byte.
4. Hacer el primer commit en `~/yiz`. Así el texto original queda en el historial.
5. Retirar los originales, correr `sync` y `doctor`, y abrir una sesión nueva para confirmar que Claude carga las reglas y skills.

`~/.claude/skills/synced` la administra Claude y no se mueve.

## Qué pasa con las reglas de SDD

Las reglas actuales ya no se pueden cumplir: las skills de la cadena SDD no están instaladas y `sdd-attempt` no existe en yiz-ai. Aun así se cargan en cada sesión y contradicen a ODD.

yiz-ai sigue solo con ODD. Si algún día se retoma SDD, sus instrucciones se cargarán únicamente cuando se elija para una tarea.

| Regla actual | Bytes | Propuesta |
| --- | ---: | --- |
| SDD es la ruta por defecto | 1,999 | Retirar. Se conserva su idea útil: cambiar el alcance requiere aprobación antes de escribir código. |
| Presupuesto de `sdd-attempt` | 1,147 | Retirar. |
| SDD sobre las skills de planeación de superpowers | 667 | Adaptar: manda ODD. |
| Dónde puede vivir una regla | 500 | Reemplazar: viven en `~/yiz`. |
| Reconciliar documentos antes de archivar | 1,224 | Adaptar: antes de pasar a `main`. |
| Entrega con `commit-documentado` | 929 | Adaptar los nombres. Aclarar la regla de no publicar, que hoy no contempla los `push` que el dueño autoriza. |
| Medir el impacto antes de clasificar | 2,247 | Conservar; no depende de SDD. |
| Un hecho medido no prueba su consecuencia | 1,953 | Conservar. |
| No pagar una revisión que ya se sabe que fallará | 1,539 | Conservar; quitar los nombres viejos. |
| No depurar al proveedor con tiempo del cliente | 2,104 | Conservar; quitar los nombres viejos. |

Las demás reglas no son de SDD: español de México, evidencia, decisiones con impacto medido, opción reforzada, pantallas contra el diseño y auditoría de seguridad solo cuando se pide. Se conservan y solo pierden las menciones a gentle-ai.

En las skills:

- `model-audit` y `sdd-qa-auto-test` dependen de las fases de SDD. Pasan a `archivo/`. *(Después el dueño decidió otra cosa: se archivaron `model-audit` y `project-knowledge-base`, y la segunda se adaptó como `qa-auto-test`.)*
- `artifact-catchup`, `commit-documentado`, `project-knowledge-base`, `database-change-governance` y `security-audit-gate` se adaptan a ODD y yiz-brain.
- Las referencias a skills o textos del núcleo se escriben por nombre, no por ruta, para que funcionen desde cualquier carpeta.

Cada texto se muestra antes y después, y cambia solo con aprobación.

## Etapas

Cada etapa termina con pruebas y el visto bueno del dueño.

1. **Código.** Rama, pruebas, ensayo en una carpeta temporal y documentación. No toca la configuración real.
2. **Mudanza.** Los mismos textos, en su nuevo lugar.
3. **Limpieza.** Reglas de SDD y gentle-ai, revisadas por grupos.

## Cómo se comprueba

- Sin `~/yiz`, los archivos generados son idénticos a los de la versión anterior.
- Instalar, sincronizar dos veces, cambiar de persona y desinstalar dejan `~/yiz` sin un solo byte distinto.
- El segundo `sync` seguido no cambia nada.
- Una skill propia con el nombre de una del núcleo sobrevive a instalar y sincronizar. Esta prueba falla con el código actual.
- Una carpeta real con cambios nunca se reemplaza.
- Desinstalar quita solo los enlaces que apuntan a `~/yiz`.
- Cada aviso de `doctor` tiene una prueba y dice cómo corregirlo.
- La suite completa pasa con una carpeta personal aislada.
- Una sesión real de Claude carga una regla y una skill desde `~/yiz`. Es lo único que gasta tokens y ocurre una vez.

## Riesgos

| Riesgo | Cómo se cierra |
| --- | --- |
| El núcleo escribe sobre una skill propia. | Protección contra enlaces y prueba que hoy falla. |
| Se pierde texto en la mudanza. | Respaldo, comparación byte por byte y primer commit antes de retirar los originales. |
| Borrar `~/yiz` deja a Claude sin reglas. | `doctor` lo detecta. El respaldo de la mudanza no incluye cambios posteriores; una copia remota privada lo cerraría y queda como decisión del dueño. |
| Reglas privadas en un repositorio. | Es local y sin remoto. |

## Decisiones que quedan a quien lo construya

Nombres internos, reparto entre paquetes y redacción final de los mensajes, siempre en español y con la marca yiz-ai.
