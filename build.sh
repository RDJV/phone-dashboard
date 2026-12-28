#!/usr/bin/env bash
# Tests and builds the app for Windows (x64), Mac (Apple Silicon) and Linux (x64 and arm64). Needs Go.
# The version number is in VERSION. The new build only replaces the dist folder once everything worked.
set -euo pipefail
cd "$(dirname "$0")"
V=$(tr -d '[:space:]' <VERSION)
export CGO_ENABLED=0

# The Android app is inside the program. android/build.sh makes it beforehand, because that needs other tools.
APK=android/apk/phone-dashboard.apk
if [[ ! -e $APK ]]; then
    echo "Note: without android/build.sh the Android app is not included." >&2
elif [[ -n $(find VERSION android/src android/res android/AndroidManifest.xml web/display.html web/lang -newer "$APK") ]]; then
    echo "The Android app is older than the code; run android/build.sh first." >&2
    exit 1
fi

go run ./tools/winres rsrc_windows_amd64.syso # name, version and logo of the exe
go vet ./...
go test -count=1 ./...

# A fixed time in the archives, so that the same commit gives the same archive.
SOURCE_DATE_EPOCH=${SOURCE_DATE_EPOCH:-$(git log -1 --format=%ct 2>/dev/null || date +%s)}
export SOURCE_DATE_EPOCH
D=dist.new
rm -rf "$D"
mkdir -p "$D/windows" "$D/mac" "$D/linux"
build() { # build <os> <processor> <output> [extra ldflags]
    GOOS=$1 GOARCH=$2 go build -trimpath -buildvcs=false -ldflags "-s -w ${4:-}" -o "$3" .
}

build windows amd64 "$D/windows/phone-dashboard.exe" "-H windowsgui"

APP="$D/mac/Phone Dashboard.app"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
cp logo/phone-dashboard.icns LICENSE THIRD-PARTY-LICENSES.txt "$APP/Contents/Resources/"
build darwin arm64 "$APP/Contents/MacOS/phone-dashboard"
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
for a in amd64 arm64; do build linux "$a" "$L/phone-dashboard-$a"; done
cp -R linux/install.sh linux/lang LICENSE THIRD-PARTY-LICENSES.txt "$L/"

# Start the build for this computer and check that it has the intended version.
case $(uname -s)-$(uname -m) in
    MINGW*-x86_64 | MSYS*-x86_64) self=$D/windows/phone-dashboard.exe ;;
    Linux-x86_64) self=$L/phone-dashboard-amd64 ;;
    Linux-aarch64) self=$L/phone-dashboard-arm64 ;;
    Darwin-arm64) self="$APP/Contents/MacOS/phone-dashboard" ;;
    *) self='' ;;
esac
if [[ -n $self ]]; then
    got=$("$self" -version | tr -d '[:space:]')
    [[ $got == "$V" ]] || { echo "The build reports version '$got', expected '$V'." >&2; exit 1; }
fi

go run ./tools/pack "$D/mac/phone-dashboard-mac.zip" "$APP"
go run ./tools/pack "$D/linux/phone-dashboard-linux.tar.gz" "$L"
rm -rf "$APP" "$L"
if [[ -e $APK ]]; then mkdir "$D/android" && cp "$APK" "$D/android/"; fi
(cd "$D" && sha256sum -- */* >SHA256SUMS)

# Windows sometimes holds on to a new exe, for example for a virus scan.
move() {
    for _ in {1..20}; do mv "$1" "$2" 2>/dev/null && return; sleep 0.5; done
    return 1
}
rm -rf dist.old
if [[ -e dist ]]; then move dist dist.old || { echo "dist is in use; stop the app and try again." >&2; exit 1; }; fi
if ! move "$D" dist; then
    if [[ -e dist.old ]]; then move dist.old dist || true; fi
    echo "The new build is in $D, but could not replace dist." >&2
    exit 1
fi
rm -rf dist.old
echo "Version $V is in dist:"
cat dist/SHA256SUMS
