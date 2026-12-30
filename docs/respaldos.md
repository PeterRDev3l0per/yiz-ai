# Respaldos

Antes de instalar, sincronizar, actualizar o desinstalar, yiz-ai guarda una copia de los archivos que va a tocar en `~/.yiz-ai/backups`.

- Conserva los 5 más recientes y borra los demás.
- Si nada cambió desde el último, no crea otro igual.
- Un respaldo fijado no se borra solo.

## Desde el menú

Abre `yiz-ai` y entra a **Respaldos**. Con `enter` restauras, con `p` fijas, con `r` cambias el nombre y con `d` borras.

## Desde la terminal

```bash
yiz-ai restore --list
yiz-ai restore latest
```

Restaurar regresa cada archivo a como estaba y quita los que no existían antes. Pide confirmación, a menos que agregues `--yes`.

Si una instalación falla, yiz-ai deshace lo que alcanzó a escribir y te dice qué paso falló.
