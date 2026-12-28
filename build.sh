#!/usr/bin/env bash
# Test en bouwt de app voor Windows (x64), Mac (Apple Silicon) en Linux (x64 en arm64). Nodig: Go.
# Het versienummer staat in VERSION. Pas als alles gelukt is, vervangt de nieuwe build de map dist.
set -euo pipefail
cd "$(dirname "$0")"
V=$(tr -d '[:space:]' <VERSION)
export CGO_ENABLED=0

# De Android-app zit in het programma. android/bouw.sh maakt hem vooraf, want dat vraagt andere hulpmiddelen.
APK=android/apk/phone-dashboard.apk
if [[ ! -e $APK ]]; then
    echo "Let op: zonder android/bouw.sh komt de Android-app er niet in." >&2
elif [[ -n $(find VERSION android/src android/res android/AndroidManifest.xml web/display.html web/lang -newer "$APK") ]]; then
    echo "De Android-app is ouder dan de code; draai eerst android/bouw.sh." >&2
    exit 1
fi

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

bouw windows amd64 "$D/windows/phone-dashboard.exe" "-H windowsgui"

APP="$D/mac/Phone Dashboard.app"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
cp logo/phone-dashboard.icns LICENSE THIRD-PARTY-LICENSES.txt "$APP/Contents/Resources/"
bouw darwin arm64 "$APP/Contents/MacOS/phone-dashboard"
cat >"$APP/Contents/Info.plist" <<P
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleName</key><string>Phone Dashboard</string>
<key>CFBundleIdentifier</key><string>io.github.rdjv.phonedashboard</string>
<key>CFBundleIconFile</key><string>phone-dashboard</string>
<key>CFBundleExecutable</key><string>phone-dashboard</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>$V</string>
<key>LSUIElement</key><true/>
<key>NSHighResolutionCapable</key><true/>
<key>NSAppTransportSecurity</key><dict><key>NSAllowsLocalNetworking</key><true/></dict>
<key>NSBluetoothAlwaysUsageDescription</key><string>To send the dashboard to the phone or tablet that you choose.</string>
</dict></plist>
P

L=$D/linux/phone-dashboard
mkdir -p "$L"
for a in amd64 arm64; do bouw linux "$a" "$L/phone-dashboard-$a"; done
cp -R linux/installeer.sh linux/talen LICENSE THIRD-PARTY-LICENSES.txt "$L/"

# Start de build voor deze computer en controleer dat hij de bedoelde versie heeft.
case $(uname -s)-$(uname -m) in
    MINGW*-x86_64 | MSYS*-x86_64) zelf=$D/windows/phone-dashboard.exe ;;
    Linux-x86_64) zelf=$L/phone-dashboard-amd64 ;;
    Linux-aarch64) zelf=$L/phone-dashboard-arm64 ;;
    Darwin-arm64) zelf="$APP/Contents/MacOS/phone-dashboard" ;;
    *) zelf='' ;;
esac
if [[ -n $zelf ]]; then
    kreeg=$("$zelf" -version | tr -d '[:space:]')
    [[ $kreeg == "$V" ]] || { echo "De build meldt versie '$kreeg', verwacht '$V'." >&2; exit 1; }
fi

go run ./tools/pack "$D/mac/phone-dashboard-mac.zip" "$APP"
go run ./tools/pack "$D/linux/phone-dashboard-linux.tar.gz" "$L"
rm -rf "$APP" "$L"
if [[ -e $APK ]]; then mkdir "$D/android" && cp "$APK" "$D/android/"; fi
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
