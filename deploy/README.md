# OpenWrt installation

Use a root SSH terminal on OpenWrt. The installer requires Internet access, `curl`, and the CA bundle. Install missing packages using the package manager on the router.

```sh
if command -v apk >/dev/null 2>&1; then
    apk update && apk add curl ca-bundle
else
    opkg update && opkg install curl ca-bundle
fi
```

Run the installer for the latest published release. To run features available only on `main`, use the cross-build instructions below.

```sh
curl -fsSL https://github.com/haidar-farhat/PersonalSolar/releases/latest/download/install.sh -o /tmp/personalsolar-install.sh && sh /tmp/personalsolar-install.sh
```

The installer selects a build, verifies checksums, prompts for mock or Deye data, offers optional WhatsApp QR pairing on supported builds, then starts the procd service and enables it at boot. Credentials stay in the private configuration directory at `/etc/personalsolar`. The API listens on localhost with a generated token. Use `logread -e personalsolar` for logs and `/etc/init.d/personalsolar stop` or `disable` to stop the process or turn off boot autostart. [OpenWrt procd reference](https://openwrt.org/docs/guide-developer/procd-init-scripts)

## Cross-build and install manually

Check `ubus call system board`, `uname -m`, `free`, and `df -h` for CPU, memory and persistent storage. Install Go 1.26 or newer on the build machine. Run `sh deploy/build-release.sh` to build all release assets or build a single target:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags='-s -w' -o personalsolar .
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -tags whatsapp -trimpath -ldflags='-s -w' -o personalsolar-whatsapp .
```

| Router target | Go settings | WhatsApp |
| --- | --- | --- |
| AArch64 | `GOARCH=arm64` | Supported build |
| x86-64 | `GOARCH=amd64` | Supported build |
| ARMv7 | `GOARCH=arm GOARM=7` | Supported build |
| ARMv5 (Kirkwood / `arm_xscale`) | `GOARCH=arm GOARM=5,softfloat` | Supported build |
| Little-endian MIPS32 | `GOARCH=mipsle GOMIPS=softfloat` | Core only |
| Big-endian MIPS32 | `GOARCH=mips GOMIPS=softfloat` | Core only |

Create `/etc/personalsolar` with mode 0700. Copy the binary to `/usr/bin/personalsolar` and the LF-formatted [procd template](personalsolar) to `/etc/init.d/personalsolar`, both with mode 0755. Save the example config as `/etc/personalsolar/config.json` with mode 0600. For mock mode, copy `mock.json` next to it, set `source` to its absolute path and replace the example token. Start with `/etc/init.d/personalsolar start` and enable at boot with `/etc/init.d/personalsolar enable`.

For manual updates, stop the service before replacing the binary and start it again afterward. Keep the protected config and WhatsApp session. The installer handles fresh installations.

## DeyeCloud configuration

To switch an existing installation from mock readings to live Deye, copy `deploy/configure-deye.sh` to the router and run it from a private SSH terminal with a build that supports `-deye-probe`. It checks for a fresh sample, lists the inverter's points, previews the normalized reading, and preserves the existing WhatsApp session.

Use `"source": "deye"` and a `deye` object. Set `region` to `eu` or `us` for the account's data center. Enter `app_id`, `app_secret`, `email`, `password`, and inverter `device_sn`. The adapter supports email login for personal accounts, hashes the password for Deye, and caches the bearer token in memory. [Official API reference](https://developer.deyecloud.com/api) · [Official request samples](https://github.com/DeyeCloudDevelopers/deye-openapi-client-sample-code/tree/master/clientcode)

Confirm the exact keys and units with Deye's device measure-points and latest-reading responses. Configure `soc_key`, `solar_key`, `load_key`, and `battery_power_key` where available. SOC is in percent. Power points must report W or kW. Set `discharge_sign` to `1` for positive battery power during discharge or `-1` for negative. For grid alerts, set an explicit status point in `grid_key`, plus its exact values in `grid_connected` and `grid_disconnected`. You can leave an unverified state value unset. An unmapped status is reported as unknown. [Official device response schema](https://developer.deyecloud.com/openmcp/docs/deye-open-mcp-tools.html#device_latest)

## WhatsApp pairing

For manual pairing, add `"whatsapp": {"session_db": "/etc/personalsolar/session/whatsapp.db", "low_battery_percent": 20}` to the config and use the WhatsApp build. With the service stopped, run this in a private SSH terminal:

```sh
umask 077
/usr/bin/personalsolar -config /etc/personalsolar/config.json -pair-whatsapp
/etc/init.d/personalsolar start
```

Open Linked Devices on the phone and scan the terminal QR. Send `!solar` in Message Yourself, then restart the service and confirm it reconnects. If the link is revoked, stop the service and move the old session directory aside before pairing again. Run one process per session database. The whatsmeow client uses the unofficial WhatsApp Web protocol. [Whatsmeow project](https://github.com/tulir/whatsmeow)

The first known grid sample sets a baseline. Later confirmed changes send the full status summary. After a reboot, the first usable reading is compared with the saved grid state. It sends either the resulting transition or a back-online status. Provider failures are retried every minute (or at the configured interval if shorter); successful polls use the normal interval.

A reading at or below the threshold generates a battery alert, which rearms after a two-point recovery capped at 100%. The grid baseline and up to 32 queued messages are saved beside the private WhatsApp session database. Failed sends retry every minute with the same WhatsApp message ID. The API's recent reading history remains in memory. A change that begins and ends while the router is offline may be missed.

## Verify the installation

- **Mock:** Query `/api/health` and `/api/status` with the configured bearer token on the router. With WhatsApp enabled, advance mock timestamps and change grid and SOC values to check the outage, low-battery and restoration messages. These readings are simulated.
- **Live Deye:** Compare sample times, SOC, load, power direction and grid state with DeyeCloud or the actual inverter. Delivery during an outage depends on the router and inverter data path retaining Internet connectivity.
- **Boot:** After an appropriate reboot, check the service status, API and WhatsApp reconnection. Actual router operation, Deye access and real WhatsApp delivery require live validation.
