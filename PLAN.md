# Revised router-only plan
- OpenWrt hosts polling, cache, REST API, battery calculations, grid events and eventually WhatsApp client. No always-on PC.
- One Go core executable using standard library only; no interpreter or web server dependency. This replaces shell/uHTTPd to simplify safe JSON, concurrency and cross-compilation.
- Poll immediately and every 420 seconds; cache in RAM; distinguish unknown/stale from confirmed outage.
- Read-only API with bearer token, bounded history and event IDs; no inverter control.
- Provider modes: mock JSON file and normalized HTTPS feed. Deye-specific authentication and mapping require legitimate developer access and exact device data; never infer grid state from zero power.
- Optional native Go WhatsApp companion using whatsmeow (unofficial; account risk). Persistent protected session, QR via SSH, strict self-chat filtering, commands and deduplicated alerts. SQLite only for WhatsApp session if required. No Chromium. Router architecture, available RAM/flash and self-chat support must be verified before enabling. If unsupported, keep REST API working; no Windows fallback required.
- First build core and tests, then verify live provider and messaging, then deploy with procd. No actual hardware changes without approval.
- Targets: small memory and disk footprint, measure on hardware. Go binaries may be too large for old routers; shell-only fallback possible for core.
