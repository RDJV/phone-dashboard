#!/usr/bin/env bash
# Checks whether the pinned adb for Windows is still the latest stable version, and whether the file at
# Google still matches the checksum. Dependabot does not see this reference.
set -euo pipefail
file=${1:-$(dirname "$0")/../platform_windows.go}
index=https://dl.google.com/android/repository/repository2-3.xml

url=$(sed -n 's/^[[:space:]]*adbURL = "\(.*\)"$/\1/p' "$file")
sum=$(sed -n 's/^[[:space:]]*adbSum = "\(.*\)"$/\1/p' "$file")
pinned=$(sed -n 's/.*_r\([0-9.]*\)-win\.zip$/\1/p' <<<"$url")
[[ -n $pinned && -n $sum ]] || { echo "adbURL or adbSum not found in $file" >&2; exit 2; }

# channel-0 is the stable channel.
latest=$(curl -fsSL --retry 3 "$index" | tr -d '\n' | sed 's/<remotePackage /\n&/g' |
    grep '^<remotePackage path="platform-tools"' | grep 'channelRef ref="channel-0"' |
    sed -n 's/.*platform-tools_r\([0-9.]*\)-win\.zip.*/\1/p' | sort -V | tail -1)
[[ -n $latest ]] || { echo "no stable version found in $index" >&2; exit 2; }

echo "pinned: $pinned, latest stable version: $latest"
if [[ $(printf '%s\n' "$pinned" "$latest" | sort -V | tail -1) != "$pinned" ]]; then
    echo "Update adbURL and adbSum together in platform_windows.go." >&2
    exit 1
fi
got=$(curl -fsSL --retry 3 "$url" | sha256sum | cut -d' ' -f1)
if [[ $got != "$sum" ]]; then
    echo "The checksum of $url is wrong: $got" >&2
    exit 1
fi
echo "checksum is right"
