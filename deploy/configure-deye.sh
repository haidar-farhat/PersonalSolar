#!/bin/sh
set -e

if [ ! -t 0 ]; then
    printf 'Run this from a private router terminal.\n' >&2
    exit 1
fi
umask 077
cd /etc/personalsolar
candidate=$(mktemp ./deye-candidate.XXXXXX)
trap 'rm -f "$candidate"' EXIT
trap 'exit 1' HUP INT TERM
. /usr/share/libubox/jshn.sh

ask() {
    printf '%s ' "$1" >&2
    IFS= read -r answer || exit 1
}

field() {
    ask "$2"
    json_add_string "$1" "$answer"
}

secret() {
    printf '%s ' "$2" >&2
    IFS= read -r -s answer || exit 1
    printf '\n' >&2
    if [ -z "$answer" ]; then
        printf '%s is required.\n' "$2" >&2
        exit 1
    fi
    json_add_string "$1" "$answer"
}

json_init
json_load "$(cat config.json)"
json_add_string source deye
json_add_object deye
ask "Deye data center [eu/us, default eu]"
region=${answer:-eu}
case "$region" in eu|us) ;; *) printf 'Choose eu or us.\n' >&2; exit 1 ;; esac
json_add_string region "$region"
field app_id "Deye developer app ID"
secret app_secret "Deye developer app secret"
field email "Deye account email"
secret password "Deye account password"
field device_sn "Inverter serial number"
for key in region app_id app_secret email password device_sn; do
    json_get_var value "$key"
    if [ -z "$value" ]; then
        printf 'Missing Deye field: %s\n' "$key" >&2
        exit 1
    fi
done
json_close_object
json_dump > "$candidate"

printf '\nChecking live Deye credentials and listing inverter measure points…\n'
/usr/bin/personalsolar -config "$candidate" -deye-probe
printf '\nEnter the exact point keys shown above, or press Enter to skip a measurement.\n'
json_select deye
field soc_key "Battery SOC point key"
field solar_key "Solar power point key"
field load_key "Load power point key"
field battery_power_key "Battery power point key"
if [ -n "$answer" ]; then
    ask "Battery power sign while discharging [1/-1]"
    case "$answer" in
        1|-1) json_add_int discharge_sign "$answer" ;;
        *) printf 'Enter 1 or -1.\n' >&2; exit 1 ;;
    esac
fi
field grid_key "Explicit grid-status key (skip if the inverter only shows grid power)"
if [ -n "$answer" ]; then
    field grid_connected "Exact value for grid connected"
    field grid_disconnected "Exact value for grid disconnected"
fi
json_select ..
ask "Battery capacity in kWh [0 skips runtime estimates]"
capacity=${answer:-0}
case "$capacity" in *[!0-9.]*|.*|*.*.*|*.) printf 'Enter a nonnegative capacity.\n' >&2; exit 1;; esac
json_add_double capacity_kwh "$capacity"
json_dump > "$candidate"

printf '\nChecking the mapped live reading (shown as JSON on the final line)…\n'
/usr/bin/personalsolar -config "$candidate" -deye-probe
ask "Activate this configuration and restart PersonalSolar? [y/N]"
case "$answer" in y|Y|yes|YES) ;; *) exit 0 ;; esac
backup=$(mktemp ./config.before-deye.XXXXXX)
cp config.json "$backup"
mv "$candidate" config.json
if ! /etc/init.d/personalsolar restart; then
    cp "$backup" config.json
    /etc/init.d/personalsolar start
    exit 1
fi
printf 'Live Deye settings saved. WhatsApp will reconnect using its existing session.\n'
