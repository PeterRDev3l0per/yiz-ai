# workflow: who does what, step by step (business, B2B, approvals, end to end)

```json
{
  "diagram_type": "workflow",
  "meta": { "title": "Pedido entre empresas" },
  "lanes": [
    { "id": "cliente", "label": "Empresa cliente" },
    { "id": "ventas", "label": "Ventas" },
    { "id": "almacen", "label": "Almacén" }
  ],
  "nodes": [
    { "id": "pide", "lane": "cliente", "type": "frontend", "label": "Pide cotización", "icon": "person" },
    { "id": "cotiza", "lane": "ventas", "type": "backend", "label": "Cotiza", "sublabel": "Lista de precios" },
    { "id": "credito", "lane": "ventas", "type": "security", "label": "¿Tiene crédito?", "icon": "decision" },
    { "id": "surte", "lane": "almacen", "type": "backend", "label": "Surte y factura", "sublabel": "CFDI" },
    { "id": "recibe", "lane": "cliente", "type": "external", "label": "Recibe", "icon": "success" },
    { "id": "anticipo", "lane": "cliente", "type": "external", "label": "Paga anticipo" }
  ],
  "edges": [
    { "from": "pide", "to": "cotiza", "label": "Solicitud", "role": "main" },
    { "from": "cotiza", "to": "credito", "label": "Acepta", "role": "main" },
    { "from": "credito", "to": "surte", "label": "Sí", "role": "main" },
    { "from": "surte", "to": "recibe", "label": "Entrega", "role": "main" },
    { "from": "credito", "to": "anticipo", "label": "No", "role": "branch" }
  ],
  "mainPath": ["pide", "cotiza", "credito", "surte", "recibe"]
}
```

- One lane per person, area, company or system. Leave out `col`: the place is computed.
- `role`: main, branch, async, return, error. Every decision shows all its exits, with the condition in `label`.
- `type`: frontend, backend, database, cloud, security, messagebus, external.
- Up to 10 steps. A longer process reads better as two diagrams.
