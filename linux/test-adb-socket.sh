#!/usr/bin/env bash
# Checks on older and newer distributions whether adb works with a socket of our own. Needs docker.
# adb 28 cannot do that; start-server must then fail, because install.sh recognises it by that.
set -euo pipefail
images=(debian:11 debian:12 debian:13 ubuntu:22.04 ubuntu:24.04 fedora:latest archlinux:latest)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cat >"$work/trial.sh" <<'P'
set -eu
if command -v apt-get >/dev/null; then apt-get update -qq && apt-get install -y -qq adb
elif command -v dnf >/dev/null; then dnf install -y -q android-tools
else pacman -Sy --noconfirm --needed android-tools; fi >/dev/null 2>&1
mkdir -m 700 /own
export ADB_SERVER_SOCKET=localfilesystem:/own/adb.sock
version=$(adb version | sed -n 's/^Version \([0-9]*\).*/\1/p')
if [ "$version" -lt 29 ]; then
    if adb start-server 2>/dev/null; then echo "adb $version: start-server should fail"; exit 1; fi
    echo "adb $version: no socket of our own, is recognised"
    exit 0
fi
echo "adb $version: socket of our own"
adb start-server
test -S /own/adb.sock
adb devices | grep 'List of devices'
# 13AD is 5037; the server must not listen there as well.
! grep -qi ':13AD ' /proc/net/tcp /proc/net/tcp6
P
declare -A job=()
for b in "${images[@]}"; do
    docker run --rm -v "$work/trial.sh:/trial.sh:ro" "$b" bash /trial.sh >"$work/${b//[:\/]/_}.log" 2>&1 &
    job[$b]=$!
done
failed=0
for b in "${images[@]}"; do
    if wait "${job[$b]}"; then echo "ok   $b"; else echo "FAIL $b"; failed=1; fi
    sed 's/^/       /' "$work/${b//[:\/]/_}.log"
done
exit $failed
