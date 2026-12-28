#!/usr/bin/env bash
# Opent de gebouwde Mac-app en controleert de vensters, het heropenen en het stoppen. Voor GitHub Actions:
# het gebruikt de instellingenmap van de gebruiker. Bluetooth zelf is daar niet te testen.
set -euo pipefail
cd "$(dirname "$0")/.."
[[ ${CI:-} == true ]] || { echo "Alleen voor GitHub Actions: dit overschrijft je instellingen." >&2; exit 1; }

T=$(mktemp -d)
MAP="$HOME/Library/Application Support/phone-dashboard"
U=http://localhost:8790
fout() {
    echo "FOUT: $1" >&2
    cat "$MAP/log.txt" >&2 || true
    pgrep -fl phone-dashboard >&2 || true
    find "$HOME/Library/Logs/DiagnosticReports" -name 'phone-dashboard*' -exec head -c 6000 {} \; >&2 2>/dev/null || true
    exit 1
}
wacht() { # wacht <wat> <opdracht...>
    local wat=$1
    shift
    for _ in {1..60}; do "$@" >/dev/null 2>&1 && return; sleep 0.5; done
    fout "$wat"
}
vensters() { pgrep -f 'phone-dashboard venster' | wc -l | tr -d ' '; }
aantal() { [[ $(vensters) == "$1" ]]; }
gestopt() { ! pgrep -f 'Phone Dashboard.app'; }
vraag() { curl -fsS -X POST -H 'X-Dashboard: 1' "$U/api/$1"; }

ditto -x -k dist/mac/phone-dashboard-mac.zip "$T"
APP="$T/Phone Dashboard.app"
plutil -lint "$APP/Contents/Info.plist"
mkdir -p "$MAP"
echo '{"devices":{"proef":{"serial":"proef","name":"Proef","enabled":true,"items":null}}}' >"$MAP/config.json"

open "$APP"
wacht "de app start niet" curl -fsS "$U/api/ping"
wacht "het instellingenscherm opent niet" aantal 1
[[ $(curl -fsS "$U/api/state") == *'"bluetooth":true'* ]] || fout "Bluetooth is niet beschikbaar"

vraag "device/proef/pane?vorm=tablet" || fout "het paneel opent niet"
sleep 8 # een fout in de weergave blijkt pas als de pagina geladen is
aantal 2 || fout "een venster is gestopt: $(vensters) over"

pkill -f 'phone-dashboard venster'
wacht "de vensters sluiten niet" aantal 0
open "$APP" # nog eens dubbelklikken
wacht "heropenen toont het instellingenscherm niet" aantal 1

vraag quit || fout "stoppen geeft geen antwoord"
wacht "de app stopt niet" gestopt
if grep -n 'venster:' "$MAP/log.txt"; then fout "meldingen van een venster"; fi
echo "De Mac-app werkt."
