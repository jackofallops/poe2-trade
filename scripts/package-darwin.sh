#!/usr/bin/env bash
set -euo pipefail

VERSION="${VERSION:-0.3.0}"
APP_NAME="poe2-trade"
APP_DIR="dist/${APP_NAME}.app"
BIN_SRC="${BIN_SRC:-bin/poe2-trade-overlay}"

if [[ ! -f "${BIN_SRC}" ]]; then
  echo "Binary ${BIN_SRC} not found; run 'make build-overlay' first." >&2
  exit 1
fi

rm -rf "${APP_DIR}"
mkdir -p "${APP_DIR}/Contents/MacOS" "${APP_DIR}/Contents/Resources"

cp "${BIN_SRC}" "${APP_DIR}/Contents/MacOS/${APP_NAME}"
chmod +x "${APP_DIR}/Contents/MacOS/${APP_NAME}"

cat > "${APP_DIR}/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key>
  <string>${APP_NAME}</string>
  <key>CFBundleDisplayName</key>
  <string>PoE2 Trade Overlay</string>
  <key>CFBundleIdentifier</key>
  <string>com.jackofallops.poe2-trade</string>
  <key>CFBundleVersion</key>
  <string>${VERSION}</string>
  <key>CFBundleShortVersionString</key>
  <string>${VERSION}</string>
  <key>CFBundleExecutable</key>
  <string>${APP_NAME}</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>LSUIElement</key>
  <true/>
  <key>NSHighResolutionCapable</key>
  <true/>
</dict>
</plist>
EOF

if command -v codesign >/dev/null 2>&1; then
  codesign --force --deep -s - "${APP_DIR}"
fi

echo "Packaged ${APP_DIR}"
