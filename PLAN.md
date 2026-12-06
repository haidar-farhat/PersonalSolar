# Router-only plan

- OpenWrt runs one Go executable for provider polling, cache, read-only REST API, runtime calculations and grid events.
- Use a mock JSON file, normalized HTTPS feed, or the official DeyeCloud read-only API. Unknown or stale measurements cannot establish a grid transition.
- The optional WhatsApp build uses whatsmeow and a private SQLite linked-device session on the router. The core build works independently.
- A release installer configures the data source, offers WhatsApp pairing, and enables the router service at boot.
- Confirm router architecture and resources, per-device Deye measure points, and WhatsApp pairing and restart behavior during live validation.
