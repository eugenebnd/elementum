#!/usr/bin/env bash
set -euo pipefail
cd scripts/android-probe
sdk=$ANDROID_HOME
export PATH="$sdk/platform-tools:$sdk/emulator:$sdk/cmdline-tools/latest/bin:$sdk/build-tools/35.0.0:$PATH"
jar=$sdk/platforms/android-35/android.jar
mkdir -p classes dex
test -f lib/x86_64/libcandidate.so
test -f lib/x86_64/libstock.so
javac -source 8 -target 8 -classpath "$jar" -d classes Probe.java
d8 --min-api 24 --lib "$jar" --output dex classes/org/elementum/probe/*.class
aapt package -f -M AndroidManifest.xml -I "$jar" -F stub.apk
(cd dex && zip -q ../stub.apk classes.dex)
zip -q -r stub.apk lib
zipalign -f 4 stub.apk aligned.apk
keytool -genkeypair -keystore test.jks -alias test -storepass android -keypass android -keyalg RSA -validity 1 -dname CN=Test
apksigner sign --ks test.jks --ks-pass pass:android --out test.apk aligned.apk
image="system-images;android-${API};default;x86_64"
sdkmanager "$image" 'emulator' >/dev/null
printf 'no\n' | avdmanager create avd -f -n session -k "$image"
# Limit the device group change to the disposable hosted VM's emulator process.
sudo chown "$USER" /dev/kvm
emulator -avd session -no-window -no-audio -no-snapshot -no-boot-anim -gpu swiftshader_indirect -cores 2 -memory 2048 > emulator.log 2>&1 &
trap 'adb emu kill || true; tail -15 emulator.log' EXIT
timeout 200 bash -c 'until adb shell getprop sys.boot_completed 2>/dev/null | grep -q 1; do sleep 3; done'
adb install -r test.apk
adb shell am start -W -n org.elementum.probe/.Probe
for i in {1..40}; do
  adb logcat -d -s ElementumTest:I AndroidRuntime:E > result.log
  if grep -q 'RESULT ' result.log; then break; fi
  sleep 2
done
cat result.log
grep -q 'candidate: .*LISTENER_OK pass=2' result.log
grep -q 'RESULT stock=[0-9]* candidate=0' result.log
if [[ $API == 30 ]]; then grep -Eq 'stock: .*(SESSION_PAUSED|NO_LISTENER)' result.log; fi
