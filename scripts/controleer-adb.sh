#!/usr/bin/env bash
# Controleert of de vastgezette adb voor Windows nog de nieuwste stabiele versie is, en of het
# bestand bij Google nog bij de controlesom hoort. Dependabot ziet deze verwijzing niet.
set -euo pipefail
bestand=${1:-$(dirname "$0")/../platform_windows.go}
index=https://dl.google.com/android/repository/repository2-3.xml

url=$(sed -n 's/^[[:space:]]*adbURL = "\(.*\)"$/\1/p' "$bestand")
som=$(sed -n 's/^[[:space:]]*adbSum = "\(.*\)"$/\1/p' "$bestand")
hier=$(sed -n 's/.*_r\([0-9.]*\)-win\.zip$/\1/p' <<<"$url")
[[ -n $hier && -n $som ]] || { echo "adbURL of adbSum niet gevonden in $bestand" >&2; exit 2; }

# channel-0 is het stabiele kanaal.
nieuwste=$(curl -fsSL --retry 3 "$index" | tr -d '\n' | sed 's/<remotePackage /\n&/g' |
    grep '^<remotePackage path="platform-tools"' | grep 'channelRef ref="channel-0"' |
    sed -n 's/.*platform-tools_r\([0-9.]*\)-win\.zip.*/\1/p' | sort -V | tail -1)
[[ -n $nieuwste ]] || { echo "geen stabiele versie gevonden in $index" >&2; exit 2; }

echo "vastgezet: $hier, nieuwste stabiele versie: $nieuwste"
if [[ $(printf '%s\n' "$hier" "$nieuwste" | sort -V | tail -1) != "$hier" ]]; then
    echo "Werk adbURL en adbSum samen bij in platform_windows.go." >&2
    exit 1
fi
kreeg=$(curl -fsSL --retry 3 "$url" | sha256sum | cut -d' ' -f1)
if [[ $kreeg != "$som" ]]; then
    echo "De controlesom van $url klopt niet: $kreeg" >&2
    exit 1
fi
echo "controlesom klopt"
