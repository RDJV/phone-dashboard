#!/usr/bin/env bash
# Opens the built Mac app and checks the windows, opening it again and stopping. For GitHub Actions: it uses
# the settings folder of the user. Bluetooth itself cannot be tested there.
set -euo pipefail
cd "$(dirname "$0")/.."
[[ ${CI:-} == true ]] || { echo "For GitHub Actions only: this overwrites your settings." >&2; exit 1; }

T=$(mktemp -d)
DIR="$HOME/Library/Application Support/phone-dashboard"
U=http://localhost:8790
fail() {
    echo "FAILED: $1" >&2
    cat "$DIR/log.txt" >&2 || true
    # What is left, with parent and age, and what it is waiting for.
    ps -o pid,ppid,etime,stat,command -p "$(pgrep -d , -f 'MacOS/phone-dashboard|(^|/)open -')" >&2 || true
    for p in $(pgrep -f 'MacOS/phone-dashboard'); do
        sample "$p" 1 2>/dev/null | head -n 120 >&2 || true
        kill -QUIT "$p" || true
    done
    sleep 1
    head -c 20000 "$T/stderr.txt" >&2 || true
    find "$HOME/Library/Logs/DiagnosticReports" -name 'phone-dashboard*' -exec head -c 6000 {} \; >&2 2>/dev/null || true
    exit 1
}
wait_for() { # wait_for <what> <command...>
    local what=$1
    shift
    for _ in {1..60}; do "$@" >/dev/null 2>&1 && return; sleep 0.5; done
    fail "$what"
}
windows() { pgrep -f 'phone-dashboard window' | wc -l | tr -d ' '; }
count_is() { [[ $(windows) == "$1" ]]; }
stopped() { ! pgrep -f 'Phone Dashboard.app'; }
post() { curl -fsS -X POST -H 'X-Dashboard: 1' "$U/api/$1"; }

ditto -x -k dist/mac/phone-dashboard-mac.zip "$T"
APP="$T/Phone Dashboard.app"
plutil -lint "$APP/Contents/Info.plist"
mkdir -p "$DIR"
echo '{"devices":{"trial":{"serial":"trial","name":"Trial","enabled":true,"items":null}}}' >"$DIR/config.json"

open --stderr "$T/stderr.txt" "$APP"
wait_for "the app does not start" curl -fsS "$U/api/ping"
wait_for "the settings window does not open" count_is 1
[[ $(curl -fsS "$U/api/state") == *'"bluetooth":true'* ]] || fail "Bluetooth is not available"

post "device/trial/pane?shape=tablet" || fail "the panel does not open"
sleep 8 # an error in the web view only shows once the page has loaded
count_is 2 || fail "a window has stopped: $(windows) left"

pkill -f 'phone-dashboard window'
wait_for "the windows do not close" count_is 0
open "$APP" # another double-click
wait_for "opening it again does not show the settings window" count_is 1

post quit || fail "stopping gives no answer"
wait_for "the app does not stop" stopped
if grep -n 'window:' "$DIR/log.txt"; then fail "messages from a window"; fi
echo "The Mac app works."
