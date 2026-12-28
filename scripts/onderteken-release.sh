#!/usr/bin/env bash
# Ondertekent een release, zodat programma's zichzelf ernaar bijwerken:
#
#   scripts/onderteken-release.sh v0.17.0 [--proef]
#
# Draai dit op de eigen computer als GitHub de release heeft gebouwd. Het bouwt de release eerst na uit de
# code hier en ondertekent alleen als alle bestanden gelijk zijn. Zo kan iemand die in het GitHub-account
# komt, nog steeds geen valse versie verspreiden. Met --proef stopt het voor het uploaden.
#
# Nodig: Go, gh, een JDK en de Android SDK (zie android/bouw.sh), en de map met de sleutels in SLEUTELS.
set -euo pipefail
cd "$(dirname "$0")/.."
TAG=${1:?gebruik: scripts/onderteken-release.sh v0.17.0 [--proef]}
V=${TAG#v}
SLEUTELS=${SLEUTELS:-$HOME/phone-dashboard-sleutel}
export JAVA_HOME=${JAVA_HOME:-${LOCALAPPDATA:-}/Android/jdk-21}
export ANDROID_HOME=${ANDROID_HOME:-${LOCALAPPDATA:-}/Android/Sdk}
stop() { echo "$1" >&2; exit 1; }
eigen() { if command -v cygpath >/dev/null; then cygpath -m "$1"; else echo "$1"; fi; } # pad voor Java en Go

commit=$(git rev-parse "$TAG^{commit}")
[[ $(git ls-remote origin "refs/tags/$TAG" | cut -f1) == $(git rev-parse "$TAG") ]] || stop "$TAG is hier anders dan op GitHub."
git merge-base --is-ancestor "$commit" main || stop "$TAG zit niet in de lokale main."

T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
mkdir "$T/code" "$T/release"
gh release download "$TAG" -D "$T/release"
git -c core.autocrlf=false archive "$TAG" | tar xf - -C "$T/code"
[[ $(tr -d '[:space:]' <"$T/code/VERSION") == "$V" ]] || stop "VERSION hoort niet bij $TAG."

echo "Nabouwen van $TAG ($commit)…"
SOURCE_DATE_EPOCH=$(git log -1 --format=%ct "$commit")
export SOURCE_DATE_EPOCH
KEYSTORE=$(eigen "$SLEUTELS/phone-dashboard.keystore")
export KEYSTORE
(
    cd "$T/code"
    KEYSTORE_PASS=$(tr -d '\r\n' <"$SLEUTELS/wachtwoord.txt") bash android/bouw.sh
    bash build.sh
) >"$T/bouw.log" 2>&1 || { tail -30 "$T/bouw.log" >&2; stop "Het nabouwen is mislukt."; }

som() { sha256sum <"$1" | cut -d' ' -f1; }
aantal=0
while read -r hash naam; do
    naam=${naam#\*}
    mijn=$(echo "$T"/code/dist/*/"$naam")
    [[ -f $mijn && -f $T/release/$naam ]] || stop "$naam ontbreekt."
    [[ $(som "$mijn") == "$hash" ]] || stop "$naam op GitHub is niet gebouwd uit deze code. Niet ondertekend."
    [[ $(som "$T/release/$naam") == "$hash" ]] || stop "$naam past niet bij SHA256SUMS. Niet ondertekend."
    echo "gelijk: $naam"
    aantal=$((aantal + 1))
done <"$T/release/SHA256SUMS"
[[ $aantal == 4 ]] || stop "Er horen vier bestanden in SHA256SUMS te staan, niet $aantal."

go run ./tools/sign "$(eigen "$SLEUTELS/update.key")" "$V" "$(eigen "$T/release")"
if [[ ${2:-} == --proef ]]; then echo "Proef geslaagd; niets geüpload."; exit; fi
gh release upload "$TAG" "$T/release/SHA256SUMS.sig"
echo "$TAG is ondertekend. Programma's bieden hem nu aan."
