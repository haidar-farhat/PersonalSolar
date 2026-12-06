# PersonalSolar

**Monitor your Deye solar system from an OpenWrt router and get updates in your WhatsApp self-chat.**

[![Latest release](https://img.shields.io/github/v/release/haidar-farhat/PersonalSolar?label=release)](https://github.com/haidar-farhat/PersonalSolar/releases/latest)
[![Go 1.26+](https://img.shields.io/badge/Go-1.26%2B-00ADD8)](go.mod)

PersonalSolar polls DeyeCloud, estimates battery runtime during outages, and serves a read-only local API. The optional WhatsApp client runs on the router alongside the monitor. Once installed, the system runs without an always-on computer.

## What you get

| Feature | Behavior on `main` |
| --- | --- |
| Live solar status | Battery charge and draw, grid state and power, solar output and daily production, inverter-reported load, and sample time |
| WhatsApp status | Send `!solar` in **Message Yourself** for the latest usable reading |
| Grid notifications | A confirmed change in either direction sends the same full summary as `!solar` |
| Battery reserve | Estimates time to your configured reserve from rated battery capacity, charge level, and current discharge power |
| Low-battery alerts | Sends a warning at the configured threshold and rearms after the battery recovers |
| Recovery after power loss | Saves the last confirmed grid state and pending alerts. Sends a transition or back-online summary when readings return |

### Example WhatsApp reply

```text
PersonalSolar Deye — grid disconnected, battery 64.0% (discharging 480 W),
grid power 0 W, solar 120 W, inverter load 600 W, solar today 2.70 kWh
Battery ETA: ~14h 40m to 20% reserve at current draw
Sample: 2026-12-06 12:30 UTC
```

This is a simulated example using a 16 kWh battery. The ETA changes with load and solar input.

## Install on OpenWrt

This command installs the [latest published release](https://github.com/haidar-farhat/PersonalSolar/releases/latest). **v0.1.2** includes the interactive installer and Kirkwood support. The expanded summaries and persistent recovery described above are available from `main`. Use the [manual build guide](deploy/README.md#cross-build-and-install-manually) to install the current source.

Run in a root SSH terminal on OpenWrt with `curl`, a CA bundle, and Internet access.

```sh
curl -fsSL https://github.com/haidar-farhat/PersonalSolar/releases/latest/download/install.sh -o /tmp/personalsolar-install.sh && sh /tmp/personalsolar-install.sh
```

1. Choose **mock** to test with simulated readings or **Deye** for live data. Live setup needs a Developer app ID and secret, Deye account credentials, and the inverter serial number. [Deye Developer Portal](https://developer.deyecloud.com/app)
2. Configure your inverter’s measurement keys and exact grid states. Enter the battery bank’s rated capacity in kWh to enable runtime estimates. [Deye configuration guide](deploy/README.md#deyecloud-configuration)
3. To enable WhatsApp, scan the terminal QR from **WhatsApp → Linked Devices** and send `!solar` in **Message Yourself**. The installer starts the service and enables it at boot. [Pairing and troubleshooting](deploy/README.md#whatsapp-pairing)

| OpenWrt platform | Monitor and API | WhatsApp |
| --- | --- | --- |
| ARM64, x86-64, ARMv7 | ✓ | ✓ |
| ARMv5 Kirkwood, including Linksys EA4500 | ✓ | ✓ |
| MIPS32, little- or big-endian | ✓ | Core only |

See the [OpenWrt guide](deploy/README.md) for package prerequisites, manual upgrades, and hardware checks. WhatsApp uses the unofficial WhatsApp Web protocol through [whatsmeow](https://github.com/tulir/whatsmeow).

## What happens during an outage

On `main`, PersonalSolar checks Deye every **7 minutes** by default. It retries failed polls and undelivered WhatsApp alerts every **minute**. After restarting, the first usable reading produces either a grid-transition alert or a back-online summary. The router can only report transitions that appear in the samples it receives. An interruption that begins and ends entirely while it is offline may be missed.

## Local API

The API binds to `127.0.0.1:8080` by default. Requests use `GET` and the bearer token in the router’s private configuration.

| Route | Data |
| --- | --- |
| `/api/status` | Latest snapshot, grid state, runtime estimate, and freshness |
| `/api/health` | Last poll, last success, staleness, and provider errors |
| `/api/grid`, `/api/grid/events` | Current grid state and recent transitions |
| `/api/battery/estimate` | Charge level, discharge power, reserve, and estimated runtime |
| `/api/solar`, `/api/load` | Production and inverter-reported load |
| `/api/history` | Recent readings held in memory |
| `/api/simulate?watts=300` | Estimated runtime at a specified battery draw |

## Try it locally

Use Go 1.26 or newer from the repository root. The example config reads `mock.json`.

```sh
go test ./...
go test -tags whatsapp ./...
go run . -config config.example.json
```

From another terminal, query the example API with the sample token.

```sh
curl -H 'Authorization: Bearer change-this-token' http://127.0.0.1:8080/api/status
```

For cross-builds, pairing, and live validation, see the [OpenWrt guide](deploy/README.md). For what has been tested on hardware, see [Project status](PROGRESS.md).
