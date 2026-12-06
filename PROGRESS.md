# Status

The router-only executable includes the mock and HTTPS providers, a read-only DeyeCloud adapter, the authenticated REST API, and an optional native WhatsApp build. Automated tests use simulated Deye responses and a fake message sender. Tagged tests cover self-chat filtering and reopening the local session database.

The release workflow builds the router binaries and packages the interactive installer. Live Deye credentials and measure points, real WhatsApp pairing and delivery, and operation on the target router require live validation. See the [OpenWrt guide](deploy/README.md).
