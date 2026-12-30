# sequence: who calls whom, in order (one end-to-end request)

```json
{
  "diagram_type": "sequence",
  "meta": { "title": "Inicio de sesión" },
  "participants": [
    { "id": "persona", "type": "external", "label": "Persona", "icon": "person" },
    { "id": "app", "type": "frontend", "label": "Aplicación" },
    { "id": "api", "type": "backend", "label": "API" },
    { "id": "base", "type": "database", "label": "Usuarios" }
  ],
  "messages": [
    { "id": "entra", "from": "persona", "to": "app", "label": "Correo y contraseña" },
    { "id": "pide", "from": "app", "to": "api", "label": "POST /sesion", "variant": "emphasis" },
    { "id": "busca", "from": "api", "to": "base", "label": "Busca la cuenta" },
    { "id": "cuenta", "from": "base", "to": "api", "label": "Cuenta", "variant": "return" },
    { "id": "compara", "from": "api", "to": "app", "label": "Sesión de 15 min", "variant": "return" },
    { "id": "ve", "from": "app", "to": "persona", "label": "Su panel", "variant": "return" }
  ],
  "activations": [{ "participant": "api", "from": "pide", "to": "compara" }]
}
```

- Messages run in the order in which you write them: leave out `y`.
- `variant`: default, emphasis, security, dashed (does not wait), return (an answer).
- `segments` name a stretch: `{ "from": "<message id>", "to": "<message id>", "label": "…" }`.
- Up to 6 participants and 14 messages. For the case that fails, make another diagram.
