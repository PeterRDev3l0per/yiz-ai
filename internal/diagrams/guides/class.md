# class: types of the code and the contracts between them

```json
{
  "diagram_type": "class",
  "meta": { "title": "Cobro de pedidos" },
  "types": [
    { "id": "servicio", "label": "ServicioPedidos", "kind": "class", "row": 0, "col": 0,
      "attributes": [{ "name": "pasarela", "type": "Pasarela", "visibility": "private" }],
      "methods": [{ "name": "cobrar", "parameters": "pedido: Pedido", "returns": "Recibo", "visibility": "public" }] },
    { "id": "pasarela", "label": "Pasarela", "kind": "interface", "row": 0, "col": 1,
      "methods": [{ "name": "pagar", "parameters": "monto: Dinero", "returns": "Resultado", "visibility": "public" }] },
    { "id": "tarjeta", "label": "PagoTarjeta", "kind": "class", "row": 1, "col": 1 }
  ],
  "relationships": [
    { "from": "servicio", "to": "pasarela", "kind": "dependency", "label": "usa" },
    { "from": "tarjeta", "to": "pasarela", "kind": "realization" }
  ]
}
```

- `kind` of a type: class, abstract, interface, enum, record. Of a relation: dependency, association, inheritance, realization, composition, aggregation.
- Only the members that explain the design, with their real names. Up to 8 types.
