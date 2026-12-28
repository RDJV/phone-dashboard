#!/usr/bin/env bash
# Updates a real program, on Windows (Git Bash) or a Mac: first to a version that does not start, after which
# the old one must come back, and then to a good one. It uses a copy of the code with a key, a web server and
# ports of its own, so a program that is running does not notice. On a Mac, run ./build.sh first.
set -euo pipefail
cd "$(dirname "$0")/.."
HERE=$PWD
export CGO_ENABLED=0
T=$(mktemp -d)
export CLAUDE_CONFIG_DIR=$T/claude # leave the real settings of Claude Code alone
U=http://localhost:8890
WEB=
case $(uname -s) in
    MINGW* | MSYS*) mac= ;;
    Darwin) mac=1 ;;
    *) echo "For Windows and Mac only; on Linux the program does not update itself." >&2; exit 1 ;;
esac
cleanup() {
    curl -s -o /dev/null -X POST -H 'X-Dashboard: 1' "$U/api/quit" || true
    if [[ -n $WEB ]]; then kill "$WEB" 2>/dev/null || true; fi
    for _ in {1..20}; do rm -rf "$T" 2>/dev/null && return; sleep 0.5; done
}
trap cleanup EXIT
fail() {
    echo "FAILED: $1" >&2
    cat "$T/settings/log.txt" >&2 || true
    exit 1
}
state() { # state <version> <text in the state>: waits until the program reports this
    for _ in {1..150}; do
        answer=$(curl -s --max-time 2 "$U/api/state" || true)
        [[ $answer == *"\"version\":\"$1\""* && $answer == *"$2"* ]] && return
        sleep 0.4
    done
    fail "version $1 with $2 does not come; last: $(grep -o '"update":{[^}]*}' <<<"$answer" || true)"
}
post() { curl -fsS -X POST -H 'X-Dashboard: 1' "$U/api/$1"; }

mkdir -p "$T/code" "$T/releases" "$T/settings" "$T/place" "$T/web"
tar cf - --exclude=./dist --exclude=./dist.new --exclude=./.git --exclude=./android/out . | tar xf - -C "$T/code"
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
go run ./tools/sign -new ../key
replace() { # replace <file> <what> <by what>
    grep -qF "$2" "$1" || fail "$2 is no longer in $1"
    sed -i.bak "s|${2//\*/\\*}|$3|" "$1"
}
replace update.go "https://github.com/RDJV/phone-dashboard/releases" "http://localhost:8898/releases"
replace update.go "45*time.Second" "10*time.Second"
replace main.go "firstSettingsPort = 8790" "firstSettingsPort = 8890"
replace main.go "firstDisplayPort  = 8765" "firstDisplayPort  = 8865"

build() { # build <version>: puts the program in $T/<version>
    echo "$1" >VERSION
    mkdir -p "$T/$1"
    if [[ -n $mac ]]; then
        ditto -x -k "$HERE/dist/mac/phone-dashboard-mac.zip" "$T/$1"
        go build -o "$T/$1/Phone Dashboard.app/Contents/MacOS/phone-dashboard" .
    else
        go build -ldflags "-H windowsgui" -o "$T/$1/phone-dashboard.exe" .
    fi
}
publish() { # publish <version>: makes it a signed release
    local d=$T/releases/v$1 file=phone-dashboard.exe
    mkdir -p "$d"
    if [[ -n $mac ]]; then
        file=phone-dashboard-mac.zip
        go run ./tools/pack "$d/$file" "$T/$1/Phone Dashboard.app"
    else
        cp "$T/$1/$file" "$d/"
    fi
    (cd "$d" && if command -v sha256sum >/dev/null; then sha256sum "$file"; else shasum -a 256 "$file"; fi >SHA256SUMS)
    go run ./tools/sign ../key "$1" "../releases/v$1"
    echo "$1" >"$T/releases/latest"
}
build 1.0.0
build 99.0.0
# This one passes the trial start, but stops right after it.
replace main.go "if *showLicenses {" "if os.Exit(3); *showLicenses {"
build 98.0.0
publish 98.0.0

"$T/web/web.exe" "$T/releases" &
WEB=$!
for _ in {1..60}; do curl -s -o /dev/null http://localhost:8898/releases/latest && break; sleep 0.5; done
if [[ -n $mac ]]; then
    mv "$T/1.0.0/Phone Dashboard.app" "$T/place/"
    open -n "$T/place/Phone Dashboard.app" --args -no-window -config "$T/settings/config.json"
else
    cp "$T/1.0.0/phone-dashboard.exe" "$T/place/my dashboard.exe" # a name of the user's own must stay
    "$T/place/my dashboard.exe" -no-window -config "$(cygpath -m "$T/settings/config.json")" &
fi

state 1.0.0 '"latest":"98.0.0"'
post update
state 1.0.0 'did not start, so the previous one is back'
echo "A version that does not start: the old one is back."

publish 99.0.0
post update/check
state 1.0.0 '"latest":"99.0.0"'
post update
state 99.0.0 '"busy":false'
grep -q 'phone-dashboard 99.0.0; ' "$T/settings/log.txt" || fail "the new version uses other settings"
if [[ -z $mac && ! -e "$T/place/my dashboard.exe" ]]; then fail "the name has changed"; fi
echo "Updating works."
