#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p .build/Modules
flags=(-swift-version 5 -target "$(uname -m)-apple-macosx14.0" -module-cache-path .build/Modules)
copy_localizations() {
  for name in en zh-Hans; do
    file="$name.lproj/Localizable.strings"
    plutil -lint "Resources/$file"
    mkdir -p "$1/$name.lproj"
    cp "Resources/$file" "$1/$file"
  done
}
core=(Sources/Localization.swift Sources/Client.swift Sources/ConnectionStatus.swift Sources/Core.swift)
if [[ "${1-}" == "client-test" ]]; then
  copy_localizations .build
  cp Resources/setup-*.py .build/
  swiftc "${flags[@]}" "${core[@]}" Sources/ServerSetup.swift Tests/ClientLoopback.swift -o .build/client-loopback
  /usr/bin/python3 -B Tests/client_loopback.py "${2:-$HOME/.local/bin/chisel}"
  exit
fi
if [[ "${1-}" == "test" ]]; then
  copy_localizations .build
  cp Resources/setup-*.py .build/
  swiftc "${flags[@]}" "${core[@]}" Sources/ClientCommand.swift Sources/CommandClipboard.swift Sources/Appearance.swift Sources/ServerSetup.swift Sources/Updates.swift Sources/UpdateInstaller.swift \
    Tests/CommandTests.swift Tests/UpdateTests.swift Tests/LocalizationTests.swift Tests/ServerSetupTests.swift Tests/CoreTests.swift Tests/ProfileTests.swift Tests/ClientTests.swift -o .build/test
  .build/test
  /usr/bin/python3 -B Tests/server_setup.py
  exit
fi
app=.build/ChiselMenu.app
if [[ "${1-}" == dmg ]]; then
  # Stage a fresh bundle so stale resources cannot leak into a release.
  work=$(mktemp -d "$PWD/.build/dmg.XXXXXXXX")
  trap 'rm -rf "$work"' EXIT
  app="$work/volume/ChiselMenu.app"
fi
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
plutil -lint Info.plist
cp Info.plist "$app/Contents/Info.plist"
if [[ ! -f .build/AppIcon.icns || Tools/Icon.swift -nt .build/AppIcon.icns ]]; then
  swiftc "${flags[@]}" Tools/Icon.swift -o .build/icon
  .build/icon .build/AppIcon.iconset
  iconutil -c icns .build/AppIcon.iconset -o .build/AppIcon.icns
fi
copy_localizations "$app/Contents/Resources"
cp Resources/setup-*.py .build/AppIcon.icns "$app/Contents/Resources/"
swiftc "${flags[@]}" Sources/*.swift -o "$app/Contents/MacOS/ChiselMenu"
codesign --force --sign - "$app"
codesign --verify --strict "$app"
if [[ "${1-}" != dmg ]]; then
  echo "Built $app"
  exit 0
fi

if [[ "$(lipo -archs "$app/Contents/MacOS/ChiselMenu")" != arm64 ]]; then
  echo "Build the release DMG on Apple Silicon (arm64)." >&2
  exit 1
fi
version=$(plutil -extract CFBundleShortVersionString raw "$app/Contents/Info.plist")
file="ChiselMenu-$version-macOS-arm64.dmg"
out=".build/releases/v$version"
ln -s /Applications "$work/volume/Applications"
cp LICENSE "$work/volume/LICENSE.txt"
sed "s/@VERSION@/$version/g" Tools/StartHere.html > "$work/volume/Start Here.html"

hdiutil create -quiet -format ULMO -fs HFS+ -volname "Chisel Menu $version" \
  -srcfolder "$work/volume" "$work/$file"
hdiutil verify -quiet "$work/$file"
(cd "$work" && shasum -a 256 "$file" > "$file.sha256")
mkdir -p "$out"
mv "$work/$file" "$work/$file.sha256" "$out/"
echo "Built $out/$file (LZMA) and $file.sha256"
