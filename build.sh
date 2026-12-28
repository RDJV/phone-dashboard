#!/usr/bin/env bash
# Test en bouwt de app voor Windows (x64), Mac (Apple Silicon) en Linux (x64 en arm64). Nodig: Go.
# Het versienummer staat in VERSION. Pas als alles gelukt is, vervangt de nieuwe build de map dist.
set -euo pipefail
cd "$(dirname "$0")"
V=$(tr -d '[:space:]' <VERSION)
export CGO_ENABLED=0
go run ./tools/winres rsrc_windows_amd64.syso # naam, versie en logo van de exe
go vet ./...
go test -count=1 ./...

# Een vaste tijd in de archieven, zodat dezelfde commit hetzelfde archief geeft.
SOURCE_DATE_EPOCH=${SOURCE_DATE_EPOCH:-$(git log -1 --format=%ct 2>/dev/null || date +%s)}
export SOURCE_DATE_EPOCH
D=dist.new
rm -rf "$D"
mkdir -p "$D/windows" "$D/mac" "$D/linux"
bouw() { # bouw <os> <processor> <uitvoer> [extra ldflags]
    GOOS=$1 GOARCH=$2 go build -trimpath -buildvcs=false -ldflags "-s -w ${4:-}" -o "$3" .
}

bouw windows amd64 "$D/windows/telefoon-dashboard.exe" "-H windowsgui"

APP=$D/mac/Telefoon-dashboard.app
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
cp logo/telefoon-dashboard.icns LICENSE THIRD-PARTY-LICENSES.txt "$APP/Contents/Resources/"
bouw darwin arm64 "$APP/Contents/MacOS/telefoon-dashboard"
# De starter stopt meteen, zodat nog eens dubbelklikken het venster weer opent.
cat >"$APP/Contents/MacOS/start" <<'S'
#!/bin/sh
nohup "$(dirname "$0")/telefoon-dashboard" >/dev/null 2>&1 &
S
cat >"$APP/Contents/Info.plist" <<P
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleName</key><string>Telefoon-dashboard</string>
<key>CFBundleIdentifier</key><string>local.telefoon-dashboard</string>
<key>CFBundleIconFile</key><string>telefoon-dashboard</string>
<key>CFBundleExecutable</key><string>start</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>$V</string>
<key>LSUIElement</key><true/>
</dict></plist>
P

L=$D/linux/telefoon-dashboard
mkdir -p "$L"
for a in amd64 arm64; do bouw linux "$a" "$L/telefoon-dashboard-$a"; done
cp -R linux/installeer.sh linux/talen LICENSE THIRD-PARTY-LICENSES.txt "$L/"

# Start de build voor deze computer en controleer dat hij de bedoelde versie heeft.
case $(uname -s)-$(uname -m) in
    MINGW*-x86_64 | MSYS*-x86_64) zelf=$D/windows/telefoon-dashboard.exe ;;
    Linux-x86_64) zelf=$L/telefoon-dashboard-amd64 ;;
    Linux-aarch64) zelf=$L/telefoon-dashboard-arm64 ;;
    Darwin-arm64) zelf=$APP/Contents/MacOS/telefoon-dashboard ;;
    *) zelf='' ;;
esac
if [[ -n $zelf ]]; then
    kreeg=$("$zelf" -version | tr -d '[:space:]')
    [[ $kreeg == "$V" ]] || { echo "De build meldt versie '$kreeg', verwacht '$V'." >&2; exit 1; }
fi

go run ./tools/pack "$D/mac/Telefoon-dashboard-mac.zip" "$APP"
go run ./tools/pack "$D/linux/telefoon-dashboard-linux.tar.gz" "$L"
rm -rf "$APP" "$L"
(cd "$D" && sha256sum -- */* >SHA256SUMS)

# Windows houdt een nieuwe exe soms even vast, bijvoorbeeld voor een virusscan.
verplaats() {
    for _ in {1..20}; do mv "$1" "$2" 2>/dev/null && return; sleep 0.5; done
    return 1
}
rm -rf dist.old
if [[ -e dist ]]; then verplaats dist dist.old || { echo "dist is in gebruik; stop de app en probeer het opnieuw." >&2; exit 1; }; fi
if ! verplaats "$D" dist; then
    if [[ -e dist.old ]]; then verplaats dist.old dist || true; fi
    echo "De nieuwe build staat in $D, maar kon dist niet vervangen." >&2
    exit 1
fi
rm -rf dist.old
echo "Versie $V staat in dist:"
cat dist/SHA256SUMS
