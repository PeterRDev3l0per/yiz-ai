# timeline: what happened, or will happen, and when

```json
{
  "diagram_type": "timeline",
  "meta": { "title": "Plan de salida", "evidence": "illustrative" },
  "lanes": [{ "id": "producto", "label": "Producto" }, { "id": "ventas", "label": "Ventas" }],
  "events": [
    { "id": "prueba", "at": "2027-01-11", "title": "Prueba con 5 clientes", "lane": "producto" },
    { "id": "ajuste", "at": "2027-02-01", "title": "Ajustes", "lane": "producto", "kind": "change" },
    { "id": "salida", "at": "2027-03-01", "title": "Salida", "detail": "Abre para todos.", "lane": "ventas", "kind": "action" }
  ]
}
```

- `evidence`: `observed` only for dates taken from a record (logs, git, a ticket); `illustrative` for a plan or an example.
- `kind`: default, change, alert, action, recovery. With hours, write them in full: `2027-01-11T10:05:00-06:00`, and add `meta.timezone`.
