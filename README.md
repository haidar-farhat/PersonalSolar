# PersonalSolar

PersonalSolar runs on OpenWrt and serves a read-only API for solar production, load, grid status and estimated battery runtime. A router-native WhatsApp client can send grid and low-battery alerts to your Message Yourself chat. Send `!solar` there for a status reply.

## Install on OpenWrt

After a tagged release is published, run this in an interactive SSH session on the router:

```sh
curl -fsSL https://github.com/haidar-farhat/PersonalSolar/releases/latest/download/install.sh -o /tmp/personalsolar-install.sh && sh /tmp/personalsolar-install.sh
```

The installer selects a router build, asks which data source to use, offers WhatsApp pairing on supported builds, and enables the service at boot. See the [OpenWrt guide](deploy/README.md) for requirements, manual cross-builds and live validation.

## Try with sample data

Use Go 1.26 or newer.

```sh
go test ./...
go test -tags whatsapp ./...
go run . -config config.example.json
```

In another terminal:

```sh
curl -H 'Authorization: Bearer change-this-token' http://127.0.0.1:8080/api/status
```

The example reads simulated measurements from `mock.json`. Use a unique API token for installation and keep the API on localhost. The API uses GET and a bearer token. Routes include `/api/health`, `/api/status`, `/api/grid`, `/api/grid/events`, `/api/battery/estimate`, `/api/solar`, `/api/load`, `/api/history`, and `/api/simulate?watts=300`.
