#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
app=../../.build/ChiselMenuMyGo.app
identifier=net.myones.chisel-menu.mygo
tags=mygo_noinspector
if [[ "${1:-}" == smoke ]]; then
    app=../../.build/ChiselMenuMyGoSmoke.app
    identifier+=.smoke
    tags=smoke
fi
bundle="$app/Contents"
mkdir -p "$bundle/MacOS" "$bundle/Resources"
go build -trimpath -tags "$tags" -ldflags "-X main.label=$identifier.demo" -o "$bundle/MacOS/ChiselMenuMyGo" .
cp ../../docs/app-icon.png "$bundle/Resources/"
sips -s format icns ../../docs/app-icon.png --out "$bundle/Resources/AppIcon.icns" >/dev/null
cp ../../LICENSE "$bundle/Resources/"
for mod in github.com/egoist/mygo github.com/jpillora/chisel; do
    install -m 644 "$(go list -m -f '{{.Dir}}' "$mod")/LICENSE" "$bundle/Resources/LICENSE-${mod##*/}"
done
cat > "$bundle/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>$identifier</string>
<key>CFBundleName</key><string>Chisel Menu MyGo</string>
<key>CFBundleIconFile</key><string>AppIcon</string>
<key>CFBundleExecutable</key><string>ChiselMenuMyGo</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>LSMinimumSystemVersion</key><string>14.0</string>
<key>LSUIElement</key><true/>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
plutil -lint "$bundle/Info.plist"
codesign --force --sign - "$app"
codesign --verify --strict "$app"
echo "$app"
