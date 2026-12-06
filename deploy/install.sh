#!/bin/sh
set -e

ask() {
    printf '%s ' "$1" >&2
    IFS= read -r answer <&3 || exit 1
}

field() {
    ask "$2"
    json_add_string "$1" "$answer"
}

secret() {
    tty_state=$(stty -g <&3)
    stty -echo <&3
    field "$1" "$2"
    stty "$tty_state" <&3
    tty_state=
    printf '\n' >&2
}

die() { printf '%s\n' "$*" >&2; exit 1; }

fetch() {
    curl -fsSL --retry 2 "$release/$1" -o "$1"
    awk -v file="$1" '$2 == file { print }' SHA256SUMS | sha256sum -c - ||
        die "Checksum failed for $1."
}

configure_deye() {
    json_add_object deye
    ask "Deye region [eu/us, default eu]"
    case "${answer:-eu}" in eu|us) json_add_string region "${answer:-eu}";; *) die "Choose eu or us.";; esac
    field app_id "Deye app ID"
    secret app_secret "Deye app secret"
    field email "Deye account email"
    secret password "Deye account password"
    field device_sn "Inverter serial number"
    field soc_key "Deye SOC key (Enter to skip)"
    field solar_key "Deye solar power key (Enter to skip)"
    field load_key "Deye load power key (Enter to skip)"
    field battery_power_key "Deye battery power key (Enter to skip)"
    if [ -n "$answer" ]; then
        ask "Battery power sign during discharge [1/-1]"
        case "$answer" in 1|-1) json_add_int discharge_sign "$answer";; *) die "Choose 1 or -1.";; esac
    fi
    field grid_key "Deye grid status key (Enter to skip)"
    if [ -n "$answer" ]; then
        field grid_connected "Exact grid-connected value"
        field grid_disconnected "Exact grid-disconnected value"
    fi
    json_close_object
}

cleanup() {
    if [ -n "$tty_state" ]; then stty "$tty_state" <&3; printf '\n' >&2; fi
    cd /
    rm -rf "$work"
}

main() {
    release=https://github.com/haidar-farhat/PersonalSolar/releases/latest/download
    cfg=/etc/personalsolar
    service=/etc/init.d/personalsolar
    bin=/usr/bin/personalsolar
    [ "$(id -u)" = 0 ] && [ -r /etc/openwrt_release ] && [ -r /usr/share/libubox/jshn.sh ] ||
        die "Run as root in an OpenWrt SSH terminal."
    [ ! -e "$cfg" ] && [ ! -L "$cfg" ] && [ ! -e "$service" ] && [ ! -e "$bin" ] ||
        die "An installation already exists. See the guide for manual updates."
    . /etc/openwrt_release
    . /usr/share/libubox/jshn.sh
    exec 3<>/dev/tty
    umask 077
    work=$(mktemp -d)
    tty_state=
    trap cleanup EXIT
    trap 'exit 1' HUP INT TERM
    cd "$work"
    case "$(uname -m)" in
        aarch64) target=arm64 ;;
        x86_64) target=amd64 ;;
        armv7l) target=armv7 ;;
        mips|mipsel)
            case "${DISTRIB_ARCH:-}" in
                mipsel_*) target=mipsle ;;
                mips_*) target=mips ;;
                *) die "Cannot determine MIPS endianness." ;;
            esac ;;
        *) die "No release build for this router architecture." ;;
    esac
    json_init
    json_add_string listen 127.0.0.1:8080
    token=$(hexdump -n 32 -v -e '1/1 "%02x"' /dev/urandom)
    [ "${#token}" = 64 ] || die "Could not generate an API token."
    json_add_string token "$token"
    json_add_int poll_seconds 420
    json_add_int stale_seconds 900
    ask "Data source [mock/deye, default mock]"
    source=${answer:-mock}
    case "$source" in
        mock) json_add_string source "$cfg/mock.json" ;;
        deye) json_add_string source deye; configure_deye ;;
        *) die "Choose mock or deye." ;;
    esac
    ask "Battery capacity in kWh [0 skips runtime estimates]"
    capacity=${answer:-0}
    case "$capacity" in *[!0-9.]*|.*|*.*.*|*.) die "Enter a nonnegative capacity in kWh.";; esac
    json_add_double capacity_kwh "$capacity"
    ask "Battery reserve percent [20]"
    reserve=${answer:-20}
    case "$reserve" in *[!0-9]*) die "Enter a whole percent.";; esac
    [ "$reserve" -le 100 ] || die "Reserve must be between 0 and 100."
    json_add_int reserve_percent "$reserve"
    asset=personalsolar-$target
    pair=0
    case "$target" in
        mips|mipsle) printf 'This router target uses the core build.\n' ;;
        *)
            ask "Enable WhatsApp self-chat alerts? [y/N]"
            case "$answer" in
                y|Y|yes|YES)
                    pair=1
                    asset=$asset-whatsapp
                    json_add_object whatsapp
                    json_add_string session_db "$cfg/session/whatsapp.db"
                    ask "Low battery alert percent [20]"
                    low=${answer:-20}
                    case "$low" in *[!0-9]*) die "Enter a whole percent.";; esac
                    [ "$low" -gt 0 ] && [ "$low" -lt 100 ] || die "Choose a percent between 1 and 99."
                    json_add_int low_battery_percent "$low"
                    json_close_object ;;
            esac ;;
    esac
    json_dump > config.json
    curl -fsSL --retry 2 "$release/SHA256SUMS" -o SHA256SUMS
    fetch "$asset"
    fetch personalsolar.init
    if [ "$source" = mock ]; then fetch mock.json; fi
    chmod 0700 "$asset"
    "./$asset" -config config.json -check-config
    mkdir "$cfg"
    if [ "$pair" = 1 ]; then
        printf 'Open WhatsApp Linked Devices and scan the QR.\n'
        "./$asset" -config config.json -pair-whatsapp <&3 ||
            printf 'Pairing did not finish. The core will start and you can pair later.\n' >&2
    fi
    cp config.json "$cfg/config.json"
    if [ "$source" = mock ]; then cp mock.json "$cfg/mock.json"; fi
    cp "$asset" "$bin"
    cp personalsolar.init "$service"
    chmod 0755 "$bin" "$service"
    "$service" enable
    "$service" start
    printf 'PersonalSolar started and enabled at boot. Logs are available via logread -e personalsolar.\n'
    if [ "$source" = mock ]; then printf 'Data source: simulated readings.\n'; fi
}

main "$@"
