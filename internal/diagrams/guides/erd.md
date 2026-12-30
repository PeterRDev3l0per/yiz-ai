# erd: tables, their fields and their relations

```json
{
  "diagram_type": "erd",
  "meta": { "title": "Datos de la tienda" },
  "entities": [
    { "id": "cliente", "label": "cliente", "row": 0, "col": 0, "attributes": [
      { "name": "id", "type": "bigint", "key": "pk" }, { "name": "correo", "type": "text", "key": "uk" }] },
    { "id": "pedido", "label": "pedido", "row": 0, "col": 1, "attributes": [
      { "name": "id", "type": "bigint", "key": "pk" },
      { "name": "cliente_id", "type": "bigint", "key": "fk", "references": "cliente.id" },
      { "name": "total", "type": "numeric(12,2)" }] }
  ],
  "relationships": [
    { "from": "pedido", "to": "cliente", "label": "lo hace", "fromCardinality": "many", "toCardinality": "one" }
  ]
}
```

- `row` and `col` start at 0; put related tables side by side. Copy names and types from the real schema.
- `key`: pk, fk, uk. Cardinality: one or many, with `fromOptional` or `toOptional` when it may be missing.
- Up to 8 tables. With more, make one diagram per topic and keep only the key fields.
