#!/usr/bin/env bash
# Stappenplan voor Phone Dashboard op een Linux-server / setup wizard for a Linux server.
#   sudo bash installeer.sh               installeren of opnieuw instellen
#   sudo bash installeer.sh --instellingen  het instellingenscherm tijdelijk openzetten (--settings)
#   sudo bash installeer.sh --verwijder   alles weer weghalen (--remove)
# Taal / language: volgt het systeem, of kies zelf met TD_LANG=nl, en, de, fr, es, it, nb of sv.
# t() drukt geen regeleinde af; echo voegt dat toe.
# shellcheck disable=SC2005
set -euo pipefail

NAAM=phone-dashboard
GEBRUIKER=phone-dashboard
OUD=telefoon-dashboard # de naam tot en met 0.13.0
DATA=/var/lib/$NAAM
CONFIG=$DATA/config.json
BIN=/usr/local/bin/$NAAM
UNIT=/etc/systemd/system/$NAAM.service
UDEV=/etc/udev/rules.d/70-$NAAM.rules
# adb kent geen aanmelding. Via een socket in onze eigen map kan alleen de service erbij, en niet
# elk account op de server, zoals bij poort 5037.
ADB_SOCKET=$DATA/adb.sock
HIER=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)

TD_LANG=${TD_LANG:-${LC_ALL:-${LANG:-}}}
case $TD_LANG in no* | nn*) TD_LANG=nb ;; *) TD_LANG=${TD_LANG:0:2} ;; esac
declare -A V=()
# Nederlands en Engels staan hieronder in de tekst, de andere talen in talen/.
if [[ $TD_LANG =~ ^(de|fr|es|it|nb|sv)$ && -f $HIER/talen/$TD_LANG.sh ]]; then
    # shellcheck source=/dev/null
    source "$HIER/talen/$TD_LANG.sh"
elif [[ $TD_LANG != nl ]]; then TD_LANG=en
fi
export TD_LANG
t() { if [[ $TD_LANG == nl ]]; then printf '%s' "$1"; else printf '%s' "${V[$2]-$2}"; fi; }
stap() { printf '\n\033[1m== %s\033[0m\n' "$*"; }
fout() { printf '\n%s: %s\n' "$(t Fout Error)" "$*" >&2; exit 1; }
ja() { # ja "vraag" -> Enter is ja
    local a; read -r -p "$1 $(t "[J/n]" "[Y/n]") " a || fout "$(t "geen invoer meer" "no more input")"
    [[ -z $a || $a == [JjYyOoSs]* ]]
}
als() { runuser -u "$GEBRUIKER" -- env HOME="$DATA" PATH="$PATH" TD_LANG="$TD_LANG" ${ADB_SOCKET:+"ADB_SERVER_SOCKET=localfilesystem:$ADB_SOCKET"} "$@"; }

# Haalt een installatie met de oude naam weg, behalve de instellingen.
oude_naam_weg() {
    systemctl disable --now "$OUD" 2>/dev/null || true
    rm -f "/etc/systemd/system/$OUD.service" "/etc/udev/rules.d/70-$OUD.rules" "/usr/local/bin/$OUD"
    if id "$OUD" &>/dev/null; then userdel "$OUD" || true; fi
}

[[ $EUID -eq 0 ]] || fout "$(t "start dit script met sudo:" "run this script with sudo:") sudo bash $0"
command -v systemctl >/dev/null || fout "$(t "dit script heeft systemd nodig" "this script needs systemd")"

if [[ ${1:-} == --verwijder || ${1:-} == --remove ]]; then
    ja "$(t "Programma, service en instellingen van $NAAM verwijderen?" "Remove the program, service and settings of $NAAM?")" || exit 0
    systemctl disable --now "$NAAM" 2>/dev/null || true
    rm -f "$UNIT" "$UDEV" "$BIN"
    oude_naam_weg
    systemctl daemon-reload
    if id "$GEBRUIKER" &>/dev/null; then userdel "$GEBRUIKER" || true; fi
    rm -rf "${DATA:?}" "/var/lib/$OUD"
    echo "$(t "Verwijderd. adb is blijven staan." "Removed. adb was left in place.")"
    echo "$(t "Klaar met de telefoon? Zet USB-foutopsporing uit en trek de autorisaties in. Heb je Auto Blocker uitgezet, zet die dan weer aan." "Done with the phone? Turn off USB debugging and revoke its authorisations. If you turned off Auto Blocker, turn it back on.")"
    exit 0
fi

if [[ ${1:-} == --instellingen || ${1:-} == --settings ]]; then
    [[ -x $BIN && -f $UNIT ]] || fout "$(t "nog niet geïnstalleerd; start dit script eerst zonder opties" "not installed yet; run this script without options first")"
    grep -q ADB_SERVER_SOCKET "$UNIT" || ADB_SOCKET=''
    trap 'als adb kill-server &>/dev/null || true; systemctl start "$NAAM"' EXIT
    systemctl stop "$NAAM"
    echo "$(t "Het instellingenscherm staat open tot je op Ctrl+C drukt. Daarna start de service weer." "The settings window is available until you press Ctrl+C. The service then starts again.")"
    echo "$(t "Zolang het open staat, kunnen andere accounts op deze server er ook bij." "While it is available, other accounts on this server can use it too.")"
    printf '\n%s\n  ssh -L 8790:localhost:8790 -L 8765:localhost:8765 user@server\n  http://localhost:8790\n\n' \
        "$(t "Op je eigen computer (stop daar eerst de app, die gebruikt dezelfde poorten):" "On your own computer (stop the app there first, it uses the same ports):")"
    als "$BIN" -no-window -config "$CONFIG" || true
    exit 0
fi

stap "$(t "1. Programma klaarzetten" "1. Install the program")"
case $(uname -m) in
    x86_64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *) fout "$(t "processortype wordt niet ondersteund:" "unsupported processor type:") $(uname -m)" ;;
esac
bron=$HIER/$NAAM-$arch
[[ -f $bron ]] || fout "$(t "ontbreekt; pak het hele archief uit:" "missing; extract the whole archive:") $bron"
systemctl stop "$NAAM" 2>/dev/null || true
oude_naam_weg
install -m 755 "$bron" "$BIN"
if ! id "$GEBRUIKER" &>/dev/null; then
    useradd --system --user-group --home-dir "$DATA" --shell /usr/sbin/nologin "$GEBRUIKER"
fi
# De instellingen en de sleutel waarmee de telefoon deze server kent, verhuizen mee.
if [[ -d /var/lib/$OUD && ! -e $DATA ]]; then
    mv "/var/lib/$OUD" "$DATA"
    chown -R "$GEBRUIKER:$GEBRUIKER" "$DATA"
fi
install -d -o "$GEBRUIKER" -g "$GEBRUIKER" -m 750 "$DATA"
echo "$(t Klaar Done): $BIN"

stap "$(t "2. adb controleren" "2. Check adb")"
if ! command -v adb >/dev/null; then
    ja "$(t "adb is nodig om met de telefoon te praten. Nu installeren?" "adb is needed to talk to the phone. Install it now?")" || fout "$(t "zonder adb werkt het niet" "it does not work without adb")"
    if command -v apt-get >/dev/null; then apt-get update && apt-get install -y adb
    elif command -v dnf >/dev/null; then dnf install -y android-tools
    elif command -v pacman >/dev/null; then pacman -S --needed --noconfirm android-tools
    elif command -v zypper >/dev/null; then zypper install -y android-tools
    else fout "$(t "onbekende pakketbeheerder; installeer adb zelf en start dit script opnieuw" "unknown package manager; install adb yourself and run this script again")"; fi
    command -v adb >/dev/null || fout "$(t "adb is na installatie niet gevonden" "adb was not found after installation")"
fi
echo "$(t Gevonden Found): $(command -v adb)"

# Geeft de service toegang tot elk USB-apparaat met een adb-interface (klasse ff, 42, 01).
mkdir -p "$(dirname "$UDEV")"
printf 'SUBSYSTEM=="usb", ENV{DEVTYPE}=="usb_device", ENV{ID_USB_INTERFACES}=="*:ff4201:*", MODE="0660", GROUP="%s"\n' "$GEBRUIKER" >"$UDEV"
if command -v udevadm >/dev/null; then
    udevadm control --reload || true
    udevadm trigger --subsystem-match=usb --action=add || true
    udevadm settle --timeout=5 || true
fi
# Een adb-server van een andere gebruiker houdt de telefoon bezet.
adb kill-server &>/dev/null || true
als adb kill-server &>/dev/null || true
rm -f "$ADB_SOCKET"
# Versies vóór 29 (Debian 11, Ubuntu 22.04) kennen alleen een TCP-poort.
if ! als adb start-server &>/dev/null || [[ ! -S $ADB_SOCKET ]]; then
    ADB_SOCKET=''
    echo "$(t "Let op: deze adb kan geen eigen socket gebruiken. Andere accounts op deze server kunnen via poort 5037 bij de telefoon." "Note: this adb cannot use its own socket. Other accounts on this server can reach the phone through port 5037.")"
fi

stap "$(t "3. Telefoon aansluiten" "3. Connect the phone")"
if [[ $TD_LANG == nl ]]; then cat <<'T'
Op de telefoon (Android 5 of nieuwer):
  a. Instellingen > Info telefoon > Software-info: tik 7 keer op Buildnummer.
     (Pixel, OnePlus: Over de telefoon > Buildnummer. Xiaomi: tik op MIUI-/OS-versie.)
  b. Zet in Ontwikkelaarsopties "USB-foutopsporing" aan.
     Grijs op een Samsung? Zet Auto Blocker uit bij Beveiliging en privacy.
  c. Sluit de telefoon met een datakabel aan op deze server en ontgrendel hem.
  d. Vink "Altijd toestaan" aan en tik op Toestaan.
T
elif declare -F uitleg_telefoon >/dev/null; then uitleg_telefoon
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
lijst=''
while :; do
    lijst=$(als "$BIN" phones) || lijst=
    if awk -F'\t' '$2=="device"{f=1} END{exit !f}' <<<"$lijst"; then
        if ! grep -q $'\tunauthorized\t' <<<"$lijst"; then break; fi
        ja "$(t "Een andere telefoon wacht nog op toestemming. Toch doorgaan?" "Another phone is still waiting for permission. Continue anyway?")" && break
        continue
    fi
    if grep -q $'\tunauthorized\t' <<<"$lijst"; then echo "$(t "Telefoon gevonden: tik op het scherm op Toestaan." "Phone found: tap Allow on its screen.")"
    elif grep -q $'\toffline\t' <<<"$lijst"; then echo "$(t "De telefoon reageert niet: maak de kabel los en weer vast." "The phone is not responding: unplug the cable and connect it again.")"
    else echo "$(t "Nog geen telefoon gevonden." "No phone found yet.")"; fi
    read -r -p "$(t "Druk op Enter om opnieuw te zoeken (Ctrl+C stopt)" "Press Enter to search again (Ctrl+C stops)") " _ || fout "$(t "geen invoer meer" "no more input")"
done

stap "$(t "4. Metrics kiezen" "4. Choose metrics")"
echo "$(t "Sensoren uitlezen..." "Reading sensors...")"
mapfile -t regels < <(als "$BIN" metrics)
((${#regels[@]})) || fout "$(t "geen metrics gevonden" "no metrics found")"
ids=() namen=()
standaard='' standaard_groot='' vorige=''
for i in "${!regels[@]}"; do
    IFS=$'\t' read -r id merk groep naam waarde <<<"${regels[i]}"
    ids+=("$id") namen+=("$naam")
    [[ $groep == "$vorige" ]] || { printf '\n%s\n' "$groep"; vorige=$groep; }
    printf '  %3d  %-32s %s\n' $((i + 1)) "$naam" "$waarde"
    [[ $merk == - ]] || standaard+=" $((i + 1))"
    [[ $merk != G ]] || standaard_groot=$((i + 1))
done

# Vraagt nummers en zet de gekozen id's, met komma's, in KEUZE.
KEUZE=''
kies() { # kies "vraag" "standaard" "toegestane id's (leeg = alles)"
    local invoer n ok
    while :; do
        read -r -p "$1 [${2:-$(t geen none)}] " invoer || fout "$(t "geen invoer meer" "no more input")"
        invoer=${invoer:-$2}
        KEUZE='' ok=1
        for n in ${invoer//,/ }; do
            if ! [[ $n =~ ^[0-9]{1,4}$ ]] || ((10#$n < 1 || 10#$n > ${#ids[@]})); then
                echo "'$n' $(t "staat niet in de lijst." "is not in the list.")"; ok=; break
            fi
            local id=${ids[10#$n - 1]}
            if [[ -n $3 && ",$3," != *",$id,"* ]]; then
                echo "$n (${namen[10#$n - 1]}) $(t "heb je niet gekozen." "is not one you chose.")"; ok=; break
            fi
            [[ ",$KEUZE," == *",$id,"* ]] || KEUZE+=${KEUZE:+,}$id
        done
        [[ -z $ok ]] || return 0
    done
}

aantal=0
while IFS=$'\t' read -r -u 3 _ status serie model; do
    [[ $status == device ]] || continue
    printf '\n%s: %s (%s)\n' "$(t Telefoon Phone)" "${model:-?}" "$serie"
    ja "$(t "Deze telefoon als scherm gebruiken?" "Use this phone as a screen?")" || continue
    read -r -p "$(t Naam Name) [${model:-$(t Telefoon Phone)}] " naam || fout "$(t "geen invoer meer" "no more input")"
    echo "$(t "Typ de nummers in de volgorde waarin je ze wilt zien, met spaties ertussen." "Type the numbers in the order you want to see them, separated by spaces.")"
    while :; do
        kies "Metrics" "${standaard# }" ""
        [[ -n $KEUZE ]] && break
    done
    gekozen=$KEUZE
    groot=
    [[ -n $standaard_groot && ",$gekozen," == *",${ids[standaard_groot - 1]},"* ]] && groot=$standaard_groot
    kies "$(t "Welke daarvan groot" "Which of those large")" "$groot" "$gekozen"
    als "$BIN" set -config "$CONFIG" -serial "$serie" -name "${naam:-${model:-$(t Telefoon Phone)}}" -items "$gekozen" -big "$KEUZE"
    aantal=$((aantal + 1))
done 3<<<"$lijst"
if ((aantal == 0)) && [[ ! -f $CONFIG ]]; then fout "$(t "geen telefoon ingesteld" "no phone set up")"; fi

stap "$(t "5. Service starten" "5. Start the service")"
cat >"$UNIT" <<U
[Unit]
Description=Phone Dashboard

[Service]
User=$GEBRUIKER
Environment=HOME=$DATA
Environment=PATH=$(dirname "$(command -v adb)"):/usr/local/bin:/usr/bin:/bin
${ADB_SOCKET:+Environment=ADB_SERVER_SOCKET=localfilesystem:$ADB_SOCKET}
ExecStart=$BIN -no-settings -no-window -config $CONFIG
Restart=on-failure
RestartSec=5
# Alleen het programma zelf krijgt het stopsignaal, zodat het de telefoon netjes kan loslaten.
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
als adb kill-server &>/dev/null || true
systemctl daemon-reload
systemctl enable "$NAAM"
systemctl restart "$NAAM"
sleep 3
systemctl is-active --quiet "$NAAM" || fout "$(t "de service start niet; bekijk:" "the service does not start; see:") journalctl -u $NAAM -n 30"

if [[ $TD_LANG == nl ]]; then cat <<T

Klaar. Het dashboard opent op de telefoon en start voortaan mee met de server.
Tik op het scherm voor volledig scherm.

Later aanpassen:
  - dit script opnieuw draaien, of
  - het instellingenscherm tijdelijk openzetten, bijvoorbeeld voor de kleuren:
      sudo bash $0 --instellingen

Status:      systemctl status $NAAM
Meldingen:   journalctl -u $NAAM
Verwijderen: sudo bash $0 --verwijder
T
elif declare -F uitleg_klaar >/dev/null; then uitleg_klaar
else cat <<T

Done. The dashboard opens on the phone and from now on starts with the server.
Tap the screen for full screen.

To change it later:
  - run this script again, or
  - open the settings window for a while, for example to change the colours:
      sudo bash $0 --settings

Status:   systemctl status $NAAM
Messages: journalctl -u $NAAM
Remove:   sudo bash $0 --remove
T
fi
