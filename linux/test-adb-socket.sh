#!/usr/bin/env bash
# Controleert op oudere en nieuwere distributies of adb met een eigen socket werkt. Nodig: docker.
# adb 28 kan dat niet; dan moet start-server mislukken, want daaraan herkent installeer.sh het.
set -euo pipefail
beelden=(debian:11 debian:12 debian:13 ubuntu:22.04 ubuntu:24.04 fedora:latest archlinux:latest)
werk=$(mktemp -d)
trap 'rm -rf "$werk"' EXIT
cat >"$werk/proef.sh" <<'P'
set -eu
if command -v apt-get >/dev/null; then apt-get update -qq && apt-get install -y -qq adb
elif command -v dnf >/dev/null; then dnf install -y -q android-tools
else pacman -Sy --noconfirm --needed android-tools; fi >/dev/null 2>&1
mkdir -m 700 /eigen
export ADB_SERVER_SOCKET=localfilesystem:/eigen/adb.sock
versie=$(adb version | sed -n 's/^Version \([0-9]*\).*/\1/p')
if [ "$versie" -lt 29 ]; then
    if adb start-server 2>/dev/null; then echo "adb $versie: start-server hoort te mislukken"; exit 1; fi
    echo "adb $versie: geen eigen socket, wordt herkend"
    exit 0
fi
echo "adb $versie: eigen socket"
adb start-server
test -S /eigen/adb.sock
adb devices | grep 'List of devices'
# 13AD is 5037; de server mag daar niet ook nog luisteren.
! grep -qi ':13AD ' /proc/net/tcp /proc/net/tcp6
P
declare -A taak=()
for b in "${beelden[@]}"; do
    docker run --rm -v "$werk/proef.sh:/proef.sh:ro" "$b" bash /proef.sh >"$werk/${b//[:\/]/_}.log" 2>&1 &
    taak[$b]=$!
done
mis=0
for b in "${beelden[@]}"; do
    if wait "${taak[$b]}"; then echo "ok   $b"; else echo "FOUT $b"; mis=1; fi
    sed 's/^/       /' "$werk/${b//[:\/]/_}.log"
done
exit $mis
