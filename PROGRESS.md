# Project status

| Check | Result |
| --- | --- |
| Native OpenWrt service | Tested on a Linksys EA4500 running OpenWrt 23.05.6 with the ARMv5 build. Service startup and boot enablement verified |
| DeyeCloud | Live read-only authentication and telemetry verified against the inverter dashboard |
| WhatsApp | QR pairing, persistent session, self-chat replies, and server acceptance of a back-online message verified |
| Grid alerts | Both directions covered by automated tests. Both relay values were observed in Deye history for the tested inverter. End-to-end delivery during a real transition remains unverified |
| Battery runtime | Formula and message formatting covered by automated tests. Accuracy depends on configured battery capacity and changing draw |
| Outage recovery | Saved grid baseline and outbox reload covered by automated tests. Startup status sent after a service restart on the EA4500 |
| Release builds | GitHub Actions runs core and WhatsApp tests and cross-builds the supported OpenWrt binaries |

The latest published installer is **v0.1.2**. The expanded status and persistent alert queue are on `main`. Follow the [manual build guide](deploy/README.md#cross-build-and-install-manually) to install those features.
