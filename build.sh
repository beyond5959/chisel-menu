#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
app=.build/ChiselMenu.app
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" .build/Modules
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
  swiftc "${flags[@]}" "${core[@]}" Sources/Appearance.swift Sources/ServerSetup.swift Sources/Updates.swift Sources/UpdateInstaller.swift \
    Tests/UpdateTests.swift Tests/LocalizationTests.swift Tests/ServerSetupTests.swift Tests/CoreTests.swift Tests/ProfileTests.swift Tests/ClientTests.swift -o .build/test
  .build/test
  /usr/bin/python3 -B Tests/server_setup.py
  exit
fi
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
echo "Built $app"
