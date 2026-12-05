# PersonalSolar
Router-only solar monitor. No Windows PC, Node.js, browser or hosting required.
See PLAN.md for scope. The core is a standard-library Go binary, cross-compiled off-device, with an optional router-native WhatsApp companion planned using whatsmeow. Mock mode is implemented; live Deye field mapping and WhatsApp pairing remain unverified.
## Run development core
Install Go 1.22+; copy config.example.json to config.json, then run:
```
go test ./...
go run . -config config.json
curl -H 'Authorization: Bearer change-this-token' http://127.0.0.1:8080/api/status
```
Change the token before LAN deployment. The example binds to localhost. For OpenWrt see deploy/README.md. Never expose the API to WAN.
