#!/usr/bin/env bash
# Builds the Android app without Gradle. The only dependency is ZXing, which reads the QR code.
# Needs JAVA_HOME (17 or newer) and ANDROID_HOME with platform 36 and build-tools 36.1.0.
# With KEYSTORE and KEYSTORE_PASS the app is signed with the permanent key, otherwise with a test key.
# Android only updates an app if the key stays the same; key.sha256 is its fingerprint.
set -euo pipefail
cd "$(dirname "$0")"
V=$(tr -d '[:space:]' <../VERSION)
IFS=. read -r a b c <<<"$V"
BT=$ANDROID_HOME/build-tools/36.1.0
JAR=$ANDROID_HOME/platforms/android-36/android.jar
java=$JAVA_HOME/bin/java
ZXING=lib/zxing-core-3.6.0.jar
if [[ ! -e $ZXING ]]; then
    mkdir -p lib
    curl -fsSL --retry 3 -o "$ZXING.new" https://repo1.maven.org/maven2/com/google/zxing/core/3.6.0/core-3.6.0.jar
    mv "$ZXING.new" "$ZXING"
fi
echo "79f35eddfe9d72b3a0c84324a712d6fd4c14263e34cff15cb2ab1f3fad6e5392 *$ZXING" | sha256sum -c --quiet
case $(uname -s) in MINGW* | MSYS*) SEP=';' ;; *) SEP=: ;; esac # between two jars
rm -rf out
mkdir -p out/classes out/dex out/gen out/test out/content/assets
cp -R ../web/display.html ../web/lang out/content/assets/ # for the example in the app

"$BT/aapt2" compile --dir res -o out/res.zip
link() { # link <output> [extra options]
    "$BT/aapt2" link -o "$1" "${@:2}" -I "$JAR" --manifest AndroidManifest.xml \
        --min-sdk-version 21 --target-sdk-version 36 \
        --version-code $((a * 1000000 + b * 1000 + c)) --version-name "$V" out/res.zip
}
link out/base.apk --java out/gen
"$JAVA_HOME/bin/javac" -nowarn -Xlint:-options -source 8 -target 8 -bootclasspath "$JAR" -classpath "$BT/core-lambda-stubs.jar$SEP$ZXING" -encoding UTF-8 \
    -d out/classes src/io/github/rdjv/phonedashboard/*.java out/gen/io/github/rdjv/phonedashboard/R.java

# These classes need nothing from Android, so they can be tested here.
"$JAVA_HOME/bin/javac" -encoding UTF-8 -classpath "$ZXING" -d out/test src/io/github/rdjv/phonedashboard/{Http,PairCode,QrReader}.java test/*.java
"$java" -cp out/test io.github.rdjv.phonedashboard.HttpTest
"$java" -cp "out/test$SEP$ZXING" io.github.rdjv.phonedashboard.QrTest

"$java" -cp "$BT/lib/d8.jar" com.android.tools.r8.R8 --release --min-api 21 --lib "$JAR" \
    --pg-conf rules.pro --output out/dex "$ZXING" out/classes/io/github/rdjv/phonedashboard/*.class
# On Windows aapt2 puts \ in the names of these files, so jar adds them. That makes the result the same everywhere.
files=()
while read -r f; do files+=(-C out/content "$f"); done < <(cd out/content && find assets -type f | LC_ALL=C sort)
"$JAVA_HOME/bin/jar" --update --file=out/base.apk --date=1980-01-01T00:00:02Z "${files[@]}" -C out/dex classes.dex
"$BT/zipalign" -f 4 out/base.apk out/aligned.apk

# The app only talks over Bluetooth; see SECURITY.md.
permissions=$("$BT/aapt2" dump permissions out/aligned.apk)
if [[ $permissions != *BLUETOOTH_CONNECT* || $permissions == *INTERNET* ]]; then
    echo "Unexpected permissions: $permissions" >&2
    exit 1
fi

permanent=${KEYSTORE:-}
if [[ -z $permanent ]]; then
    KEYSTORE=$HOME/.android/phone-dashboard-test.keystore
    export KEYSTORE_PASS=android
    mkdir -p "$HOME/.android"
    [[ -e $KEYSTORE ]] || "$JAVA_HOME/bin/keytool" -genkeypair -keystore "$KEYSTORE" -storepass android \
        -alias app -keyalg RSA -keysize 2048 -validity 10000 -dname "CN=Test" 2>/dev/null
fi
"$java" -jar "$BT/lib/apksigner.jar" sign --ks "$KEYSTORE" --ks-pass env:KEYSTORE_PASS \
    --min-sdk-version 21 --out out/phone-dashboard.apk out/aligned.apk
"$java" -jar "$BT/lib/apksigner.jar" verify --min-sdk-version 21 --print-certs out/phone-dashboard.apk >out/key.txt
if [[ -n $permanent ]] && ! grep -qiF "$(tr -d '[:space:]' <key.sha256)" out/key.txt; then
    echo "This is not the permanent key; existing installations could no longer be updated." >&2
    exit 1
fi
cp out/phone-dashboard.apk apk/ # the program for the computer includes it
ls -l out/phone-dashboard.apk

# The Play Store wants another file (.aab). BUNDLETOOL is the path of Google's bundletool-all-1.18.3.jar.
# UPLOAD_KEYSTORE is the keystore with the upload key, under the name upload and with the same password. Google
# checks the file with that key and signs the app itself with the permanent key.
if [[ -n ${BUNDLETOOL:-} ]]; then
    echo "a099cfa1543f55593bc2ed16a70a7c67fe54b1747bb7301f37fdfd6d91028e29 *$BUNDLETOOL" | sha256sum -c --quiet
    link out/proto.apk --proto-format
    mkdir -p out/store/manifest out/store/dex
    (cd out/store && "$JAVA_HOME/bin/jar" --extract --file=../proto.apk)
    cp -R out/content/assets out/store/
    mv out/store/AndroidManifest.xml out/store/manifest/
    cp out/dex/classes.dex out/store/dex/
    "$JAVA_HOME/bin/jar" --create --no-manifest --file=out/base.zip -C out/store .
    "$java" -jar "$BUNDLETOOL" build-bundle --modules=out/base.zip --output=out/phone-dashboard.aab
    if [[ -n $permanent && -z ${UPLOAD_KEYSTORE:-} ]]; then
        echo "UPLOAD_KEYSTORE is missing; the Play Store only accepts a file signed with the upload key." >&2
        exit 1
    fi
    alias=app
    [[ -z ${UPLOAD_KEYSTORE:-} ]] || alias=upload
    "$JAVA_HOME/bin/jarsigner" -keystore "${UPLOAD_KEYSTORE:-$KEYSTORE}" -storepass:env KEYSTORE_PASS \
        -sigalg SHA256withRSA -digestalg SHA-256 out/phone-dashboard.aab "$alias" >/dev/null
    "$java" -jar "$BUNDLETOOL" validate --bundle=out/phone-dashboard.aab >/dev/null
    ls -l out/phone-dashboard.aab
fi
