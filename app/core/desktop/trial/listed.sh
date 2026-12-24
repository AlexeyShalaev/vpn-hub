#!/bin/sh
# Makes an empty app with the name $1 and the right to use the internet: listed.sh ru.example out.apk
set -eu
work=$(mktemp -d)
tools=$(ls -d "$ANDROID_HOME"/build-tools/* | sort -V | tail -1)
platform=$(ls -d "$ANDROID_HOME"/platforms/android-3? | sort -V | tail -1)
cat > "$work/AndroidManifest.xml" <<XML
<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="$1">
  <uses-sdk android:minSdkVersion="26" android:targetSdkVersion="34" />
  <uses-permission android:name="android.permission.INTERNET" />
  <application android:hasCode="false" android:label="Listed app" />
</manifest>
XML
"$tools/aapt2" link --manifest "$work/AndroidManifest.xml" -I "$platform/android.jar" -o "$work/app.apk"
"$JAVA_HOME/bin/keytool" -genkeypair -keystore "$work/key" -storepass trialtrial -alias trial -keyalg RSA -dname CN=trial 2> /dev/null
"$tools/apksigner" sign --ks "$work/key" --ks-pass pass:trialtrial --out "$2" "$work/app.apk"
