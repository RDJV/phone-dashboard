#!/usr/bin/env bash
# Werkt een echt programma bij, op Windows (Git Bash) of een Mac: eerst naar een versie die niet start,
# dan moet de oude terugkomen, en daarna naar een goede. Het gebruikt een kopie van de code met een
# eigen sleutel, een eigen webserver en andere poorten, dus een lopend programma merkt er niets van.
# Op een Mac moet ./build.sh al gedraaid hebben.
set -euo pipefail
cd "$(dirname "$0")/.."
HIER=$PWD
export CGO_ENABLED=0
T=$(mktemp -d)
export CLAUDE_CONFIG_DIR=$T/claude # blijf van de echte instellingen van Claude Code af
U=http://localhost:8890
WEB=
case $(uname -s) in
    MINGW* | MSYS*) mac= ;;
    Darwin) mac=1 ;;
    *) echo "Alleen voor Windows en Mac; op Linux werkt het programma zichzelf niet bij." >&2; exit 1 ;;
esac
opruimen() {
    curl -s -o /dev/null -X POST -H 'X-Dashboard: 1' "$U/api/quit" || true
    if [[ -n $WEB ]]; then kill "$WEB" 2>/dev/null || true; fi
    for _ in {1..20}; do rm -rf "$T" 2>/dev/null && return; sleep 0.5; done
}
trap opruimen EXIT
fout() {
    echo "FOUT: $1" >&2
    cat "$T/instellingen/log.txt" >&2 || true
    exit 1
}
staat() { # staat <versie> <tekst in de toestand>: wacht tot het programma dit meldt
    for _ in {1..150}; do
        antwoord=$(curl -s --max-time 2 "$U/api/state" || true)
        [[ $antwoord == *"\"version\":\"$1\""* && $antwoord == *"$2"* ]] && return
        sleep 0.4
    done
    fout "versie $1 met $2 komt niet; laatste: $(grep -o '"update":{[^}]*}' <<<"$antwoord" || true)"
}
vraag() { curl -fsS -X POST -H 'X-Dashboard: 1' "$U/api/$1"; }

mkdir -p "$T/code" "$T/releases" "$T/instellingen" "$T/plek" "$T/web"
tar cf - --exclude=./dist --exclude=./dist.new --exclude=./.git --exclude=./android/uit . | tar xf - -C "$T/code"
cat >"$T/web/main.go" <<'G'
package main

import (
	"net/http"
	"os"
	"strings"
)

func main() {
	http.HandleFunc("/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		v, _ := os.ReadFile(os.Args[1] + "/latest")
		http.Redirect(w, r, "/releases/tag/v"+strings.TrimSpace(string(v)), http.StatusFound)
	})
	http.Handle("/releases/download/", http.StripPrefix("/releases/download/", http.FileServer(http.Dir(os.Args[1]))))
	panic(http.ListenAndServe("127.0.0.1:8898", nil))
}
G
go build -o "$T/web/web.exe" "$T/web/main.go"
cd "$T/code"
go run ./tools/sign -new ../sleutel
vervang() { # vervang <bestand> <wat> <waardoor>
    grep -qF "$2" "$1" || fout "$2 staat niet meer in $1"
    sed -i.bak "s|${2//\*/\\*}|$3|" "$1"
}
vervang update.go "https://github.com/RDJV/phone-dashboard/releases" "http://localhost:8898/releases"
vervang update.go "45*time.Second" "10*time.Second"
vervang main.go "firstSettingsPort = 8790" "firstSettingsPort = 8890"
vervang main.go "firstDisplayPort  = 8765" "firstDisplayPort  = 8865"

bouw() { # bouw <versie>: zet het programma in $T/<versie>
    echo "$1" >VERSION
    mkdir -p "$T/$1"
    if [[ -n $mac ]]; then
        ditto -x -k "$HIER/dist/mac/phone-dashboard-mac.zip" "$T/$1"
        go build -o "$T/$1/Phone Dashboard.app/Contents/MacOS/phone-dashboard" .
    else
        go build -ldflags "-H windowsgui" -o "$T/$1/phone-dashboard.exe" .
    fi
}
geefuit() { # geefuit <versie>: maakt er een ondertekende release van
    local d=$T/releases/v$1 bestand=phone-dashboard.exe
    mkdir -p "$d"
    if [[ -n $mac ]]; then
        bestand=phone-dashboard-mac.zip
        go run ./tools/pack "$d/$bestand" "$T/$1/Phone Dashboard.app"
    else
        cp "$T/$1/$bestand" "$d/"
    fi
    (cd "$d" && if command -v sha256sum >/dev/null; then sha256sum "$bestand"; else shasum -a 256 "$bestand"; fi >SHA256SUMS)
    go run ./tools/sign ../sleutel "$1" "../releases/v$1"
    echo "$1" >"$T/releases/latest"
}
bouw 1.0.0
bouw 99.0.0
# Deze komt door de proefstart, maar stopt daarna meteen.
vervang main.go "if *showLicenses {" "if os.Exit(3); *showLicenses {"
bouw 98.0.0
geefuit 98.0.0

"$T/web/web.exe" "$T/releases" &
WEB=$!
for _ in {1..60}; do curl -s -o /dev/null http://localhost:8898/releases/latest && break; sleep 0.5; done
if [[ -n $mac ]]; then
    mv "$T/1.0.0/Phone Dashboard.app" "$T/plek/"
    open -n "$T/plek/Phone Dashboard.app" --args -no-window -config "$T/instellingen/config.json"
else
    cp "$T/1.0.0/phone-dashboard.exe" "$T/plek/mijn dashboard.exe" # een eigen naam moet blijven
    "$T/plek/mijn dashboard.exe" -no-window -config "$(cygpath -m "$T/instellingen/config.json")" &
fi

staat 1.0.0 '"latest":"98.0.0"'
vraag update
staat 1.0.0 'did not start, so the previous one is back'
echo "Een versie die niet start: de oude is terug."

geefuit 99.0.0
vraag update/check
staat 1.0.0 '"latest":"99.0.0"'
vraag update
staat 99.0.0 '"busy":false'
grep -q 'phone-dashboard 99.0.0; ' "$T/instellingen/log.txt" || fout "de nieuwe versie gebruikt andere instellingen"
if [[ -z $mac && ! -e "$T/plek/mijn dashboard.exe" ]]; then fout "de naam is veranderd"; fi
echo "Bijwerken werkt."
