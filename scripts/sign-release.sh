#!/usr/bin/env bash
# Signs a release, so that programs update themselves to it:
#
#   scripts/sign-release.sh v0.17.0 [--dry-run]
#
# Run this on your own computer once GitHub has built the release. It first builds the release again from the
# code here and only signs if all files are identical. That way someone who gets into the GitHub account still
# cannot spread a false version. With --dry-run it stops before uploading.
#
# Needs Go, gh, a JDK and the Android SDK (see android/build.sh). KEYS is the folder with
# phone-dashboard.keystore and update.key; KEYSTORE_PASS is the password of the keystore.
set -euo pipefail
cd "$(dirname "$0")/.."
TAG=${1:?usage: scripts/sign-release.sh v0.17.0 [--dry-run]}
V=${TAG#v}
KEYS=${KEYS:-$HOME/phone-dashboard-keys}
: "${KEYSTORE_PASS:?the password of the keystore is missing}"
export JAVA_HOME=${JAVA_HOME:-${LOCALAPPDATA:-}/Android/jdk-21}
export ANDROID_HOME=${ANDROID_HOME:-${LOCALAPPDATA:-}/Android/Sdk}
fail() { echo "$1" >&2; exit 1; }
native() { if command -v cygpath >/dev/null; then cygpath -m "$1"; else echo "$1"; fi; } # path for Java and Go

commit=$(git rev-parse "$TAG^{commit}")
[[ $(git ls-remote origin "refs/tags/$TAG" | cut -f1) == $(git rev-parse "$TAG") ]] || fail "$TAG is different here than on GitHub."
git merge-base --is-ancestor "$commit" main || fail "$TAG is not in the local main."

T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
mkdir "$T/code" "$T/release"
gh release download "$TAG" -D "$T/release"
git -c core.autocrlf=false archive "$TAG" | tar xf - -C "$T/code"
[[ $(tr -d '[:space:]' <"$T/code/VERSION") == "$V" ]] || fail "VERSION does not match $TAG."

echo "Rebuilding $TAG ($commit)…"
SOURCE_DATE_EPOCH=$(git log -1 --format=%ct "$commit")
export SOURCE_DATE_EPOCH
KEYSTORE=$(native "$KEYS/phone-dashboard.keystore")
export KEYSTORE
(
    cd "$T/code"
    bash android/build.sh
    bash build.sh
) >"$T/build.log" 2>&1 || { tail -30 "$T/build.log" >&2; fail "The rebuild failed."; }

sum() { sha256sum <"$1" | cut -d' ' -f1; }
count=0
while read -r hash name; do
    name=${name#\*}
    mine=$(echo "$T"/code/dist/*/"$name")
    [[ -f $mine && -f $T/release/$name ]] || fail "$name is missing."
    [[ $(sum "$mine") == "$hash" ]] || fail "$name on GitHub was not built from this code. Not signed."
    [[ $(sum "$T/release/$name") == "$hash" ]] || fail "$name does not match SHA256SUMS. Not signed."
    echo "identical: $name"
    count=$((count + 1))
done <"$T/release/SHA256SUMS"
[[ $count == 4 ]] || fail "SHA256SUMS should list four files, not $count."

go run ./tools/sign "$(native "$KEYS/update.key")" "$V" "$(native "$T/release")"
if [[ ${2:-} == --dry-run ]]; then echo "Dry run passed; nothing was uploaded."; exit; fi
gh release upload "$TAG" "$T/release/SHA256SUMS.sig"
echo "$TAG is signed. Programs offer it now."
