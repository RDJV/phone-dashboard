#!/usr/bin/env bash
# Bouwt de Android-app zonder Gradle: de app heeft geen afhankelijkheden.
# Nodig: JAVA_HOME (17 of nieuwer) en ANDROID_HOME met platform 36 en build-tools 36.1.0.
# Met KEYSTORE en KEYSTORE_PASS wordt de app met de vaste sleutel ondertekend, anders met een testsleutel.
# Android werkt een app alleen bij als de sleutel gelijk blijft; sleutel.sha256 is de vingerafdruk ervan.
set -euo pipefail
cd "$(dirname "$0")"
V=$(tr -d '[:space:]' <../VERSION)
IFS=. read -r a b c <<<"$V"
BT=$ANDROID_HOME/build-tools/36.1.0
JAR=$ANDROID_HOME/platforms/android-36/android.jar
java=$JAVA_HOME/bin/java
rm -rf uit
mkdir -p uit/klassen uit/dex uit/gen uit/test uit/inhoud/assets
cp -R ../web/display.html ../web/lang uit/inhoud/assets/ # voor het voorbeeld in de app

"$BT/aapt2" compile --dir res -o uit/res.zip
koppel() { # koppel <uitvoer> [extra opties]
    "$BT/aapt2" link -o "$1" "${@:2}" -I "$JAR" --manifest AndroidManifest.xml \
        --min-sdk-version 21 --target-sdk-version 36 \
        --version-code $((a * 1000000 + b * 1000 + c)) --version-name "$V" uit/res.zip
}
koppel uit/basis.apk --java uit/gen
"$JAVA_HOME/bin/javac" -nowarn -Xlint:-options -source 8 -target 8 -bootclasspath "$JAR" -classpath "$BT/core-lambda-stubs.jar" -encoding UTF-8 \
    -d uit/klassen src/io/github/rdjv/phonedashboard/*.java uit/gen/io/github/rdjv/phonedashboard/R.java

# Http.java heeft niets van Android nodig en is dus hier te testen.
"$JAVA_HOME/bin/javac" -encoding UTF-8 -d uit/test src/io/github/rdjv/phonedashboard/Http.java test/HttpTest.java
"$java" -cp uit/test io.github.rdjv.phonedashboard.HttpTest

"$java" -cp "$BT/lib/d8.jar" com.android.tools.r8.D8 --release --min-api 21 --lib "$JAR" \
    --output uit/dex uit/klassen/io/github/rdjv/phonedashboard/*.class
# aapt2 zet op Windows \ in de namen van deze bestanden, dus voegt jar ze toe. Zo is het resultaat overal gelijk.
bestanden=()
while read -r f; do bestanden+=(-C uit/inhoud "$f"); done < <(cd uit/inhoud && find assets -type f | LC_ALL=C sort)
"$JAVA_HOME/bin/jar" --update --file=uit/basis.apk --date=1980-01-01T00:00:02Z "${bestanden[@]}" -C uit/dex classes.dex
"$BT/zipalign" -f 4 uit/basis.apk uit/klaar.apk

# De app praat alleen via Bluetooth; zie SECURITY.md.
rechten=$("$BT/aapt2" dump permissions uit/klaar.apk)
if [[ $rechten != *BLUETOOTH_CONNECT* || $rechten == *INTERNET* ]]; then
    echo "Onverwachte rechten: $rechten" >&2
    exit 1
fi

vast=${KEYSTORE:-}
if [[ -z $vast ]]; then
    KEYSTORE=$HOME/.android/phone-dashboard-test.keystore
    export KEYSTORE_PASS=android
    mkdir -p "$HOME/.android"
    [[ -e $KEYSTORE ]] || "$JAVA_HOME/bin/keytool" -genkeypair -keystore "$KEYSTORE" -storepass android \
        -alias app -keyalg RSA -keysize 2048 -validity 10000 -dname "CN=Test" 2>/dev/null
fi
"$java" -jar "$BT/lib/apksigner.jar" sign --ks "$KEYSTORE" --ks-pass env:KEYSTORE_PASS \
    --min-sdk-version 21 --out uit/phone-dashboard.apk uit/klaar.apk
"$java" -jar "$BT/lib/apksigner.jar" verify --min-sdk-version 21 --print-certs uit/phone-dashboard.apk >uit/sleutel.txt
if [[ -n $vast ]] && ! grep -qiF "$(tr -d '[:space:]' <sleutel.sha256)" uit/sleutel.txt; then
    echo "Dit is niet de vaste sleutel; bestaande installaties zouden niet meer bij te werken zijn." >&2
    exit 1
fi
cp uit/phone-dashboard.apk apk/ # het pc-programma neemt hem mee
ls -l uit/phone-dashboard.apk

# De Play Store vraagt een ander bestand (.aab). BUNDLETOOL is het pad van bundletool-all-1.18.3.jar van Google.
if [[ -n ${BUNDLETOOL:-} ]]; then
    echo "a099cfa1543f55593bc2ed16a70a7c67fe54b1747bb7301f37fdfd6d91028e29 *$BUNDLETOOL" | sha256sum -c --quiet
    koppel uit/proto.apk --proto-format
    mkdir -p uit/winkel/manifest uit/winkel/dex
    (cd uit/winkel && "$JAVA_HOME/bin/jar" --extract --file=../proto.apk)
    cp -R uit/inhoud/assets uit/winkel/
    mv uit/winkel/AndroidManifest.xml uit/winkel/manifest/
    cp uit/dex/classes.dex uit/winkel/dex/
    "$JAVA_HOME/bin/jar" --create --no-manifest --file=uit/base.zip -C uit/winkel .
    "$java" -jar "$BUNDLETOOL" build-bundle --modules=uit/base.zip --output=uit/phone-dashboard.aab
    "$JAVA_HOME/bin/jarsigner" -keystore "$KEYSTORE" -storepass:env KEYSTORE_PASS \
        -sigalg SHA256withRSA -digestalg SHA-256 uit/phone-dashboard.aab app >/dev/null
    "$java" -jar "$BUNDLETOOL" validate --bundle=uit/phone-dashboard.aab >/dev/null
    ls -l uit/phone-dashboard.aab
fi
