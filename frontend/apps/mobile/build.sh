#!/usr/bin/env bash
# Builds a signed Android app: build.sh resident|guard. The settings are in docs/operations/apps.md.
set -euo pipefail
case "${1:-}" in resident | guard) ;; *) echo "Say which app: resident or guard" >&2 && exit 2 ;; esac
for name in ANDROID_HOME WEB_ADDRESS BUILD_NUMBER SIGNING_STORE SIGNING_ALIAS SIGNING_PASSWORD; do
  [[ -n "${!name:-}" ]] || { echo "$name is missing" >&2 && exit 2; }
done
export APP=$1 RELEASE=1 NODE_ENV=production
store=$(realpath "$SIGNING_STORE")
cd "$(dirname "$0")"
[[ -z "${GOOGLE_SERVICES_FILE:-}" ]] && echo "Without GOOGLE_SERVICES_FILE this app brings no messages."

pnpm exec expo prebuild --platform android --no-install --clean
sign=ORG_GRADLE_PROJECT_android.injected.signing
(
  cd android
  # With bash: the smaller shell of some systems drops settings that have dots in their names.
  env "$sign.store.file=$store" "$sign.store.password=$SIGNING_PASSWORD" \
    "$sign.key.alias=$SIGNING_ALIAS" "$sign.key.password=$SIGNING_PASSWORD" \
    bash ./gradlew bundleRelease assembleRelease
)

mkdir -p dist
name=dist/$APP-$BUILD_NUMBER
cp android/app/build/outputs/bundle/release/app-release.aab "$name.aab"
cp android/app/build/outputs/apk/release/app-release.apk "$name.apk"
signer=$(find "$ANDROID_HOME/build-tools" -name apksigner | sort -V | tail -1)
signed=$("$signer" verify --print-certs "$name.apk")
# The project that Expo makes signs with a key that everybody has. The stores and phones must never see it.
grep -q "CN=Android Debug" <<<"$signed" && { echo "Signed with the public test key" >&2 && exit 1; }
echo "$signed" | grep SHA-256
echo "For the store: $name.aab. For a phone: $name.apk"
