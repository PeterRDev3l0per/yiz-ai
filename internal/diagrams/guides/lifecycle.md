# lifecycle: the states of one thing and what moves it from one to another

```json
{
  "diagram_type": "lifecycle",
  "meta": { "title": "Vida de un pedido" },
  "mainPath": ["nuevo", "pagado", "enviado", "entregado"],
  "states": [
    { "id": "nuevo", "type": "start", "label": "Nuevo" },
    { "id": "pagado", "type": "active", "label": "Pagado" },
    { "id": "enviado", "type": "waiting", "label": "Enviado", "sublabel": "En camino" },
    { "id": "entregado", "type": "success", "label": "Entregado" },
    { "id": "cancelado", "type": "failure", "label": "Cancelado" }
  ],
  "transitions": [
    { "from": "nuevo", "to": "pagado", "label": "Pago confirmado" },
    { "from": "pagado", "to": "enviado", "label": "Sale del almacén" },
    { "from": "enviado", "to": "entregado", "label": "Firma de recibido" },
    { "from": "nuevo", "to": "cancelado", "label": "24 h sin pago" }
  ]
}
```

- `type`: start, active, waiting, decision, success, failure, neutral, external.
- One single thing (an order, a session, an invoice). `mainPath` is the normal way through; every other state hangs from it.
