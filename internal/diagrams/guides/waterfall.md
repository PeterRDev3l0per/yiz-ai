# waterfall: how long each step takes, and what waits for what

```json
{
  "diagram_type": "waterfall",
  "meta": { "title": "Cobro, paso por paso", "evidence": "illustrative", "unit": "ms" },
  "spans": [
    { "id": "total", "name": "POST /cobro", "service": "api", "start": 0, "duration": 900 },
    { "id": "sesion", "name": "Valida la sesión", "service": "api", "start": 0, "duration": 60, "parent": "total" },
    { "id": "pasarela", "name": "Cobra la tarjeta", "service": "pasarela", "start": 60, "duration": 700, "parent": "total" },
    { "id": "guarda", "name": "Guarda el recibo", "service": "base", "start": 760, "duration": 140, "parent": "total" }
  ]
}
```

- `evidence`: `measured` only for times that a tool reported; `illustrative` for the rest. Never invent a measured time.
- `status`: ok, error, cancelled, incomplete. `unit`: us, ms, s.
