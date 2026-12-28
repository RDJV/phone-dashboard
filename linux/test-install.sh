#!/usr/bin/env bash
# Installs the service for real, checks that other accounts cannot reach anything, and removes it again.
# A fake phone takes the place of the device; the adb server is real.
# This changes the system and is therefore for CI only.
set -euo pipefail
[[ ${CI:-} == true ]] || { echo "for CI only; this script installs a service" >&2; exit 1; }
cd "$(dirname "$0")/.."
# No grep -q after a pipe: that stops early, and with pipefail a leak can then look fine.
NAME=phone-dashboard
DATA=/var/lib/$NAME
work=$(mktemp -d)
fail() { echo "FAILED: $*" >&2; sudo journalctl -u "$NAME" -n 30 --no-pager >&2 || true; exit 1; }
pass() { echo "ok: $*"; }
wait_for() { # waits until a command succeeds, 15 seconds at most
    for _ in {1..30}; do "$@" &>/dev/null && return; sleep 0.5; done
    return 1
}

CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$work/$NAME-amd64" .
cp -R linux/install.sh linux/lang "$work/"
sudo apt-get update -qq
sudo apt-get install -y -qq adb >/dev/null
real=$(command -v adb)
# All commands go to the real adb; only the list gets an extra phone.
sudo tee /usr/local/bin/adb >/dev/null <<S
#!/bin/sh
case "\$*" in
    "devices -l") $real devices -l; printf 'NEP123  device usb:1-1 model:Testphone\n' ;;
    "-s NEP123 "*) exit 0 ;;
    *) exec $real "\$@" ;;
esac
S
sudo chmod 755 /usr/local/bin/adb
hash -r

# Enter on every question chooses the default.
(yes '' || true) | sudo TD_LANG=en CI=true timeout 120 bash "$work/install.sh" || fail "installing"
systemctl is-active --quiet "$NAME" || fail "the service does not run"
pass "installed and started"

wait_for curl -fsS http://localhost:8765/stats/x || fail "the phone screen does not answer"
pass "phone screen reachable"
if curl -s -m 3 http://localhost:8790/api/ping; then fail "port 8790 is open"; fi
pass "settings window closed"

wait_for sudo test -S "$DATA/adb.sock" || fail "adb does not use its own socket"
if ss -Hltn 'sport = :5037' | grep . >/dev/null; then fail "adb listens on port 5037"; fi
pass "adb listens on its own socket only"
# First prove that the socket works for the service itself, otherwise the refusal below means nothing.
sudo -u "$NAME" env HOME="$DATA" ADB_SERVER_SOCKET="localfilesystem:$DATA/adb.sock" "$real" devices | grep 'List of devices' >/dev/null ||
    fail "the service itself cannot reach adb"
if sudo -u nobody env HOME="$work" ADB_SERVER_SOCKET="localfilesystem:$DATA/adb.sock" timeout 20 "$real" devices 2>&1 | grep 'List of devices' >/dev/null; then
    fail "another account can reach adb"
fi
pass "another account cannot reach adb"
if sudo -u nobody cat "$DATA/config.json" &>/dev/null; then fail "another account reads the settings"; fi
pass "another account cannot read the settings"

# Open the settings window for a while and close it again.
sudo TD_LANG=en bash "$work/install.sh" --settings &
wait_for curl -fsS http://localhost:8790/api/ping || fail "--settings does not open the settings window"
curl -fsS -X POST -H 'X-Dashboard: 1' http://localhost:8790/api/quit || fail "stopping fails"
wait $! || fail "--settings ends with an error"
wait_for systemctl is-active --quiet "$NAME" || fail "the service does not start again after --settings"
if curl -s -m 3 http://localhost:8790/api/ping; then fail "port 8790 stays open after --settings"; fi
pass "--settings opens and closes the settings window"

echo y | sudo TD_LANG=en bash "$work/install.sh" --remove
if [[ -e /usr/local/bin/$NAME || -e /etc/systemd/system/$NAME.service ]] || sudo test -e "$DATA" || id "$NAME" &>/dev/null; then
    fail "something was left behind"
fi
pass "everything removed"

# An installation from before 0.14.0 had another name. The settings and the adb key must move along.
OLD=telefoon-dashboard
sudo useradd --system --user-group --home-dir "/var/lib/$OLD" --shell /usr/sbin/nologin "$OLD"
sudo install -d -o "$OLD" -g "$OLD" -m 750 "/var/lib/$OLD" "/var/lib/$OLD/.android"
echo '{"lang":"en","devices":{"old":{"serial":"OLD1","name":"Old device","items":[]}}}' | sudo -u "$OLD" tee "/var/lib/$OLD/config.json" >/dev/null
echo key | sudo -u "$OLD" tee "/var/lib/$OLD/.android/mark" >/dev/null
printf '[Service]\nUser=%s\nExecStart=/bin/sleep 1000\n[Install]\nWantedBy=multi-user.target\n' "$OLD" | sudo tee "/etc/systemd/system/$OLD.service" >/dev/null
sudo systemctl daemon-reload
sudo systemctl enable --now "$OLD"
(yes '' || true) | sudo TD_LANG=en CI=true timeout 120 bash "$work/install.sh" >/dev/null || fail "installing over the old name"
systemctl is-active --quiet "$NAME" || fail "the service does not run after the new name"
if [[ -e /etc/systemd/system/$OLD.service ]] || sudo test -e "/var/lib/$OLD" || id "$OLD" &>/dev/null; then fail "the old name was not cleaned up"; fi
sudo grep 'Old device' "$DATA/config.json" >/dev/null || fail "the settings did not move along"
[[ $(sudo stat -c %U "$DATA/.android/mark") == "$NAME" ]] || fail "the adb key did not move along"
echo y | sudo TD_LANG=en bash "$work/install.sh" --remove >/dev/null
pass "installation with the old name moved along"

# An adb that cannot use its own socket, such as version 28: then port 5037, with a warning.
sudo sed -i '2i [ -z "$ADB_SERVER_SOCKET" ] || exit 255' /usr/local/bin/adb
(yes '' || true) | sudo TD_LANG=en CI=true timeout 120 bash "$work/install.sh" | tee "$work/old.log" >/dev/null || fail "installing with an old adb"
grep -q 'cannot use its own socket' "$work/old.log" || fail "no warning with an old adb"
if grep -q ADB_SERVER_SOCKET "/etc/systemd/system/$NAME.service"; then fail "the service uses a socket that does not work"; fi
wait_for curl -fsS http://localhost:8765/stats/x || fail "the service does not work with an old adb"
pass "old adb: back to port 5037, with a warning"
echo y | sudo TD_LANG=en bash "$work/install.sh" --remove >/dev/null
