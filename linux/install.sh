#!/usr/bin/env bash
# Setup wizard for Phone Dashboard on a Linux server.
#   sudo bash install.sh             install or set up again
#   sudo bash install.sh --settings  open the settings window for a while
#   sudo bash install.sh --remove    remove everything
# The language follows the system, or choose it with TD_LANG=en, nl, de, fr, es, it, nb or sv.
# t() does not print a newline; echo adds it.
# shellcheck disable=SC2005
set -euo pipefail

NAME=phone-dashboard
ACCOUNT=phone-dashboard
OLD=telefoon-dashboard # the name up to and including 0.13.0
DATA=/var/lib/$NAME
CONFIG=$DATA/config.json
BIN=/usr/local/bin/$NAME
UNIT=/etc/systemd/system/$NAME.service
UDEV=/etc/udev/rules.d/70-$NAME.rules
# adb has no sign-in. Through a socket in our own folder only the service can reach it, and not every
# account on the server, as with port 5037.
ADB_SOCKET=$DATA/adb.sock
HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)

TD_LANG=${TD_LANG:-${LC_ALL:-${LANG:-}}}
case $TD_LANG in no* | nn*) TD_LANG=nb ;; *) TD_LANG=${TD_LANG:0:2} ;; esac
declare -A V=()
# The texts below are in English; the other languages are in lang/.
if [[ $TD_LANG =~ ^(nl|de|fr|es|it|nb|sv)$ && -f $HERE/lang/$TD_LANG.sh ]]; then
    # shellcheck source=/dev/null
    source "$HERE/lang/$TD_LANG.sh"
else TD_LANG=en
fi
export TD_LANG
t() { printf '%s' "${V[$1]-$1}"; }
step() { printf '\n\033[1m== %s\033[0m\n' "$*"; }
fail() { printf '\n%s: %s\n' "$(t Error)" "$*" >&2; exit 1; }
confirm() { # confirm "question" -> Enter means yes
    local a; read -r -p "$1 $(t "[Y/n]") " a || fail "$(t "no more input")"
    [[ -z $a || $a == [JjYyOoSs]* ]]
}
as_service() { runuser -u "$ACCOUNT" -- env HOME="$DATA" PATH="$PATH" TD_LANG="$TD_LANG" ${ADB_SOCKET:+"ADB_SERVER_SOCKET=localfilesystem:$ADB_SOCKET"} "$@"; }

# Removes an installation with the old name, except for the settings.
remove_old_name() {
    systemctl disable --now "$OLD" 2>/dev/null || true
    rm -f "/etc/systemd/system/$OLD.service" "/etc/udev/rules.d/70-$OLD.rules" "/usr/local/bin/$OLD"
    if id "$OLD" &>/dev/null; then userdel "$OLD" || true; fi
}

[[ $EUID -eq 0 ]] || fail "$(t "run this script with sudo:") sudo bash $0"
command -v systemctl >/dev/null || fail "$(t "this script needs systemd")"

if [[ ${1:-} == --remove ]]; then
    confirm "$(t "Remove the program, service and settings of $NAME?")" || exit 0
    systemctl disable --now "$NAME" 2>/dev/null || true
    rm -f "$UNIT" "$UDEV" "$BIN"
    remove_old_name
    systemctl daemon-reload
    if id "$ACCOUNT" &>/dev/null; then userdel "$ACCOUNT" || true; fi
    rm -rf "${DATA:?}" "/var/lib/$OLD"
    echo "$(t "Removed. adb was left in place.")"
    echo "$(t "Done with the phone? Turn off USB debugging and revoke its authorisations. If you turned off Auto Blocker, turn it back on.")"
    exit 0
fi

if [[ ${1:-} == --settings ]]; then
    [[ -x $BIN && -f $UNIT ]] || fail "$(t "not installed yet; run this script without options first")"
    grep -q ADB_SERVER_SOCKET "$UNIT" || ADB_SOCKET=''
    trap 'as_service adb kill-server &>/dev/null || true; systemctl start "$NAME"' EXIT
    systemctl stop "$NAME"
    echo "$(t "The settings window is available until you press Ctrl+C. The service then starts again.")"
    echo "$(t "While it is available, other accounts on this server can use it too.")"
    printf '\n%s\n  ssh -L 8790:localhost:8790 -L 8765:localhost:8765 user@server\n  http://localhost:8790\n\n' \
        "$(t "On your own computer (stop the app there first, it uses the same ports):")"
    as_service "$BIN" -no-window -config "$CONFIG" || true
    exit 0
fi

step "$(t "1. Install the program")"
case $(uname -m) in
    x86_64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *) fail "$(t "unsupported processor type:") $(uname -m)" ;;
esac
binary=$HERE/$NAME-$arch
[[ -f $binary ]] || fail "$(t "missing; extract the whole archive:") $binary"
systemctl stop "$NAME" 2>/dev/null || true
remove_old_name
install -m 755 "$binary" "$BIN"
if ! id "$ACCOUNT" &>/dev/null; then
    useradd --system --user-group --home-dir "$DATA" --shell /usr/sbin/nologin "$ACCOUNT"
fi
# The settings and the key by which the phone knows this server move along.
if [[ -d /var/lib/$OLD && ! -e $DATA ]]; then
    mv "/var/lib/$OLD" "$DATA"
    chown -R "$ACCOUNT:$ACCOUNT" "$DATA"
fi
install -d -o "$ACCOUNT" -g "$ACCOUNT" -m 750 "$DATA"
echo "$(t Done): $BIN"

step "$(t "2. Check adb")"
if ! command -v adb >/dev/null; then
    confirm "$(t "adb is needed to talk to the phone. Install it now?")" || fail "$(t "it does not work without adb")"
    if command -v apt-get >/dev/null; then apt-get update && apt-get install -y adb
    elif command -v dnf >/dev/null; then dnf install -y android-tools
    elif command -v pacman >/dev/null; then pacman -S --needed --noconfirm android-tools
    elif command -v zypper >/dev/null; then zypper install -y android-tools
    else fail "$(t "unknown package manager; install adb yourself and run this script again")"; fi
    command -v adb >/dev/null || fail "$(t "adb was not found after installation")"
fi
echo "$(t Found): $(command -v adb)"

# Gives the service access to every USB device with an adb interface (class ff, 42, 01).
mkdir -p "$(dirname "$UDEV")"
printf 'SUBSYSTEM=="usb", ENV{DEVTYPE}=="usb_device", ENV{ID_USB_INTERFACES}=="*:ff4201:*", MODE="0660", GROUP="%s"\n' "$ACCOUNT" >"$UDEV"
if command -v udevadm >/dev/null; then
    udevadm control --reload || true
    udevadm trigger --subsystem-match=usb --action=add || true
    udevadm settle --timeout=5 || true
fi
# An adb server of another user keeps the phone occupied.
adb kill-server &>/dev/null || true
as_service adb kill-server &>/dev/null || true
rm -f "$ADB_SOCKET"
# Versions before 29 (Debian 11, Ubuntu 22.04) only know a TCP port.
if ! as_service adb start-server &>/dev/null || [[ ! -S $ADB_SOCKET ]]; then
    ADB_SOCKET=''
    echo "$(t "Note: this adb cannot use its own socket. Other accounts on this server can reach the phone through port 5037.")"
fi

step "$(t "3. Connect the phone")"
if declare -F help_phone >/dev/null; then help_phone
else cat <<'T'
On the phone (Android 5 or newer):
  a. Settings > About phone > Software information: tap Build number 7 times.
     (Pixel, OnePlus: About phone > Build number. Xiaomi: tap MIUI/OS version.)
  b. Turn on "USB debugging" in Developer options.
     Greyed out on a Samsung? Turn off Auto Blocker in Security and privacy.
  c. Connect the phone to this server with a data cable and unlock it.
  d. Tick "Always allow" and tap Allow.
T
fi
list=''
while :; do
    list=$(as_service "$BIN" phones) || list=
    if awk -F'\t' '$2=="device"{f=1} END{exit !f}' <<<"$list"; then
        if ! grep -q $'\tunauthorized\t' <<<"$list"; then break; fi
        confirm "$(t "Another phone is still waiting for permission. Continue anyway?")" && break
        continue
    fi
    if grep -q $'\tunauthorized\t' <<<"$list"; then echo "$(t "Phone found: tap Allow on its screen.")"
    elif grep -q $'\toffline\t' <<<"$list"; then echo "$(t "The phone is not responding: unplug the cable and connect it again.")"
    else echo "$(t "No phone found yet.")"; fi
    read -r -p "$(t "Press Enter to search again (Ctrl+C stops)") " _ || fail "$(t "no more input")"
done

step "$(t "4. Choose metrics")"
echo "$(t "Reading sensors...")"
mapfile -t lines < <(as_service "$BIN" metrics)
((${#lines[@]})) || fail "$(t "no metrics found")"
ids=() names=()
preset='' preset_large='' previous=''
for i in "${!lines[@]}"; do
    IFS=$'\t' read -r id mark group name value <<<"${lines[i]}"
    ids+=("$id") names+=("$name")
    [[ $group == "$previous" ]] || { printf '\n%s\n' "$group"; previous=$group; }
    printf '  %3d  %-32s %s\n' $((i + 1)) "$name" "$value"
    [[ $mark == - ]] || preset+=" $((i + 1))"
    [[ $mark != G ]] || preset_large=$((i + 1))
done

# Asks for numbers and puts the chosen ids, separated by commas, in CHOICE.
CHOICE=''
choose() { # choose "question" "default" "allowed ids (empty = all)"
    local input n ok
    while :; do
        read -r -p "$1 [${2:-$(t none)}] " input || fail "$(t "no more input")"
        input=${input:-$2}
        CHOICE='' ok=1
        for n in ${input//,/ }; do
            if ! [[ $n =~ ^[0-9]{1,4}$ ]] || ((10#$n < 1 || 10#$n > ${#ids[@]})); then
                echo "'$n' $(t "is not in the list.")"; ok=; break
            fi
            local id=${ids[10#$n - 1]}
            if [[ -n $3 && ",$3," != *",$id,"* ]]; then
                echo "$n (${names[10#$n - 1]}) $(t "is not one you chose.")"; ok=; break
            fi
            [[ ",$CHOICE," == *",$id,"* ]] || CHOICE+=${CHOICE:+,}$id
        done
        [[ -z $ok ]] || return 0
    done
}

count=0
while IFS=$'\t' read -r -u 3 _ status serial model; do
    [[ $status == device ]] || continue
    printf '\n%s: %s (%s)\n' "$(t Phone)" "${model:-?}" "$serial"
    confirm "$(t "Use this phone as a screen?")" || continue
    read -r -p "$(t Name) [${model:-$(t Phone)}] " name || fail "$(t "no more input")"
    echo "$(t "Type the numbers in the order you want to see them, separated by spaces.")"
    while :; do
        choose "Metrics" "${preset# }" ""
        [[ -n $CHOICE ]] && break
    done
    chosen=$CHOICE
    large=
    [[ -n $preset_large && ",$chosen," == *",${ids[preset_large - 1]},"* ]] && large=$preset_large
    choose "$(t "Which of those large")" "$large" "$chosen"
    as_service "$BIN" set -config "$CONFIG" -serial "$serial" -name "${name:-${model:-$(t Phone)}}" -items "$chosen" -big "$CHOICE"
    count=$((count + 1))
done 3<<<"$list"
if ((count == 0)) && [[ ! -f $CONFIG ]]; then fail "$(t "no phone set up")"; fi

step "$(t "5. Start the service")"
cat >"$UNIT" <<U
[Unit]
Description=Phone Dashboard

[Service]
User=$ACCOUNT
Environment=HOME=$DATA
Environment=PATH=$(dirname "$(command -v adb)"):/usr/local/bin:/usr/bin:/bin
${ADB_SOCKET:+Environment=ADB_SERVER_SOCKET=localfilesystem:$ADB_SOCKET}
ExecStart=$BIN -no-settings -no-window -config $CONFIG
Restart=on-failure
RestartSec=5
# Only the program itself gets the stop signal, so that it can let go of the phone properly.
KillMode=mixed
TimeoutStopSec=15
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
ReadWritePaths=$DATA

[Install]
WantedBy=multi-user.target
U
as_service adb kill-server &>/dev/null || true
systemctl daemon-reload
systemctl enable "$NAME"
systemctl restart "$NAME"
sleep 3
systemctl is-active --quiet "$NAME" || fail "$(t "the service does not start; see:") journalctl -u $NAME -n 30"

if declare -F help_done >/dev/null; then help_done
else cat <<T

Done. The dashboard opens on the phone and from now on starts with the server.
Tap the screen for full screen.

To change it later:
  - run this script again, or
  - open the settings window for a while, for example to change the colours:
      sudo bash $0 --settings

Status:   systemctl status $NAME
Messages: journalctl -u $NAME
Remove:   sudo bash $0 --remove
T
fi
