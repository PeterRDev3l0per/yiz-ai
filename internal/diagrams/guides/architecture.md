# architecture: the parts of a system and how they talk

```json
{
  "diagram_type": "architecture",
  "meta": { "title": "Tienda en línea" },
  "components": [
    { "id": "web", "type": "frontend", "label": "Tienda", "sublabel": "Next.js" },
    { "id": "api", "type": "backend", "label": "API de pedidos", "sublabel": "Go", "icon": "gateway" },
    { "id": "pagos", "type": "external", "label": "Pasarela de pago", "sublabel": "Tarjeta y SPEI" },
    { "id": "base", "type": "database", "label": "Pedidos", "sublabel": "PostgreSQL" },
    { "id": "avisos", "type": "messagebus", "label": "Cola de avisos", "sublabel": "Correo y WhatsApp" }
  ],
  "connections": [
    { "from": "web", "to": "api", "label": "Crea el pedido", "variant": "emphasis" },
    { "from": "api", "to": "pagos", "label": "Cobra", "variant": "security" },
    { "from": "api", "to": "base", "label": "Guarda" },
    { "from": "api", "to": "avisos", "label": "Avisa", "variant": "dashed" }
  ],
  "boundaries": [{ "kind": "region", "label": "Servidor propio", "wraps": ["api", "base", "avisos"] }]
}
```

- `type`: frontend, backend, database, cloud, security, messagebus, external.
- `variant`: emphasis for the main path, security for permissions and money, dashed for what does not wait.
- High level: 5 to 8 parts, one per system, no libraries. Detailed: 10 to 14, with the real name of each module in `sublabel`. Above that, make two diagrams.
- `boundaries` only for a real border: a server, a network, a company (`region` or `security-group`).
