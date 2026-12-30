# Memoria

La memoria usa [Engram](https://github.com/Gentleman-Programming/engram). Todo se guarda en una base de datos de tu máquina, en `~/.engram`. yiz-ai no configura la sincronización en la nube de Engram.

## Qué recuerda

Claude guarda por su cuenta decisiones, errores resueltos con su causa, convenciones, hallazgos y preferencias tuyas. Al empezar una sesión consulta lo reciente, y busca más cuando mencionas trabajo anterior.

Cada recuerdo pertenece a un proyecto, que se detecta por el repositorio de Git o el nombre de la carpeta.

## Consultarla tú

```bash
engram tui
engram search "autenticación"
```

## Proyectos con nombre repetido

Si el mismo proyecto aparece con dos nombres:

```bash
engram projects list
engram projects consolidate
```
