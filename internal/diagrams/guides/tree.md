# tree: what is inside what (modules, menus, areas, a breakdown)

```json
{
  "diagram_type": "tree",
  "meta": { "title": "Módulos de la tienda" },
  "nodes": [
    { "id": "tienda", "label": "Tienda" },
    { "id": "ventas", "label": "Ventas", "parent": "tienda", "sublabel": "Pedidos y cobros" },
    { "id": "inventario", "label": "Inventario", "parent": "tienda", "sublabel": "Existencias" },
    { "id": "pagos", "label": "Pagos", "parent": "ventas" },
    { "id": "facturas", "label": "Facturas", "parent": "ventas", "sublabel": "CFDI" }
  ]
}
```

- One root, and one single `parent` for each other node. It shows belonging, never calls: use architecture for those.
- `"layout": { "direction": "right" }` suits long names or many children.
