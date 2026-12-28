#!/usr/bin/env bash
# Bouwt de Android-app zonder Gradle: de app heeft geen afhankelijkheden.
# Nodig: JAVA_HOME (17 of nieuwer) en ANDROID_HOME met platform 36 en build-tools 36.1.0.
# Zonder KEYSTORE wordt de app met een testsleutel ondertekend.
set -euo pipefail
cd "$(dirname "$0")"
V=$(tr -d '[:space:]' <../VERSION)
IFS=. read -r a b c <<<"$V"
BT=$ANDROID_HOME/build-tools/36.1.0
JAR=$ANDROID_HOME/platforms/android-36/android.jar
java=$JAVA_HOME/bin/java
rm -rf uit
mkdir -p uit/klassen uit/dex

"$BT/aapt2" link -o uit/basis.apk -I "$JAR" --manifest AndroidManifest.xml \
    --min-sdk-version 21 --target-sdk-version 36 \
    --version-code $((a * 1000000 + b * 1000 + c)) --version-name "$V"
"$JAVA_HOME/bin/javac" -nowarn -Xlint:-options -source 8 -target 8 -bootclasspath "$JAR" -classpath "$BT/core-lambda-stubs.jar" -encoding UTF-8 \
    -d uit/klassen src/io/github/rdjv/phonedashboard/*.java
"$java" -cp "$BT/lib/d8.jar" com.android.tools.r8.D8 --release --min-api 21 --lib "$JAR" \
    --output uit/dex uit/klassen/io/github/rdjv/phonedashboard/*.class
"$JAVA_HOME/bin/jar" uf uit/basis.apk -C uit/dex classes.dex
"$BT/zipalign" -f 4 uit/basis.apk uit/klaar.apk

if [[ -z ${KEYSTORE:-} ]]; then
    KEYSTORE=$HOME/.android/phone-dashboard-test.keystore
    export KEYSTORE_PASS=android
    [[ -e $KEYSTORE ]] || "$JAVA_HOME/bin/keytool" -genkeypair -keystore "$KEYSTORE" -storepass android \
        -alias app -keyalg RSA -keysize 2048 -validity 10000 -dname "CN=Test" 2>/dev/null
fi
"$java" -jar "$BT/lib/apksigner.jar" sign --ks "$KEYSTORE" --ks-pass env:KEYSTORE_PASS \
    --min-sdk-version 21 --out uit/phone-dashboard.apk uit/klaar.apk
"$java" -jar "$BT/lib/apksigner.jar" verify --min-sdk-version 21 uit/phone-dashboard.apk
cp uit/phone-dashboard.apk apk/ # het pc-programma neemt hem mee
ls -l uit/phone-dashboard.apk
