#!/bin/sh
# Fabrique web/softdeck.apk avec les outils Android d'Ubuntu/Debian :
# apt install aapt apksigner zipalign dalvik-exchange libandroid-23-java openjdk-8-jdk-headless
set -e
cd "$(dirname "$0")/../android"
J=/usr/lib/android-sdk/platforms/android-23/android.jar
O=$(mktemp -d); trap 'rm -rf "$O"' EXIT
mkdir "$O/c" "$O/stub"
JH=/usr/lib/jvm/java-8-openjdk-amd64/bin
$JH/javac -nowarn -encoding UTF-8 -source 7 -target 7 -bootclasspath $J -d "$O/stub" stub/android/webkit/*.java
$JH/javac -nowarn -encoding UTF-8 -source 7 -target 7 -bootclasspath $J -cp "$O/stub" -d "$O/c" src/fr/softdeck/*.java
dalvik-exchange --dex --output="$O/classes.dex" "$O/c"
aapt package -f -M AndroidManifest.xml -S res -I $J -F "$O/u.apk"
(cd "$O" && aapt add u.apk classes.dex >/dev/null)
zipalign -f 4 "$O/u.apk" "$O/a.apk"
[ -f softdeck.jks ] || keytool -genkeypair -keystore softdeck.jks -storepass softdeck -keypass softdeck -alias sd -keyalg RSA -keysize 2048 -validity 12000 -dname CN=SoftDeck 2>/dev/null
apksigner sign --ks softdeck.jks --ks-pass pass:softdeck --min-sdk-version 21 --out ../web/softdeck.apk "$O/a.apk"
rm -f ../web/softdeck.apk.idsig
apksigner verify --verbose --min-sdk-version 21 ../web/softdeck.apk | head -4
