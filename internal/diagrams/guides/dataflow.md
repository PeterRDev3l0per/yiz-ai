# dataflow: where each piece of data is born, changes and ends

```json
{
  "diagram_type": "dataflow",
  "meta": { "title": "De la venta al reporte" },
  "stages": [{ "label": "Origen" }, { "label": "Proceso" }, { "label": "Destino" }],
  "nodes": [
    { "id": "caja", "stage": 0, "type": "frontend", "label": "Punto de venta" },
    { "id": "web", "stage": 0, "type": "frontend", "label": "Tienda en línea" },
    { "id": "limpia", "stage": 1, "type": "backend", "label": "Une y limpia", "sublabel": "Cada noche" },
    { "id": "almacen", "stage": 2, "type": "database", "label": "Ventas" },
    { "id": "tablero", "stage": 2, "type": "external", "label": "Tablero" }
  ],
  "flows": [
    { "from": "caja", "to": "limpia", "label": "Tickets" },
    { "from": "web", "to": "limpia", "label": "Pedidos", "classification": "datos personales", "variant": "security" },
    { "from": "limpia", "to": "almacen", "label": "Ventas del día", "variant": "emphasis" },
    { "from": "almacen", "to": "tablero", "label": "Totales" }
  ]
}
```

- 2 to 5 stages, numbered from 0. Every flow names its data, not the action.
- `classification` says what the data is (personal, public, money); use `variant: "security"` for private data.
