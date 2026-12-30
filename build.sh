#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
export CGO_ENABLED=0
mode=${1:-app}
entry=./cmd/chisel-menu
fixture=./cmd/loopback
binary=ChiselMenu
app=.build/ChiselMenu.app
identifier=net.myones.chisel-menu
tags=mygo_nowebview,mygo_noinspector
mkdir -p .build
copy_localizations() {
  for name in en zh-Hans; do
    file="$name.lproj/Localizable.strings"
    plutil -lint "internal/locale/$file"
    mkdir -p "$1/$name.lproj"
    cp "internal/locale/$file" "$1/$file"
  done
}
case "$mode" in
  app|test) ;;
  dmg)
    # Stage a clean bundle so older builds cannot leave resources in the image.
    stage=$(mktemp -d .build/dmg.XXXXXX)
    trap 'rm -rf "$stage"' EXIT
    app="$stage/ChiselMenu.app"
    ;;
  preview) app=.build/ChiselMenuMyGo.app; identifier+=.mygo; binary=ChiselMenuMyGo ;;
  job-test) app=.build/ChiselMenuMyGoJobs.app; identifier+=.mygo.jobs ;;
  smoke) app=.build/ChiselMenuMyGoSmoke.app; identifier+=.mygo.smoke; tags=smoke,mygo_nowebview ;;
  client-test) tags+=,fixture ;;
  *) echo "Usage: $0 [dmg|preview|smoke|test|job-test|client-test [server-binary]]" >&2; exit 2 ;;
esac
version=$(go list -m -f '{{.Version}}' github.com/jpillora/chisel)
ldflags="-X github.com/jpillora/chisel/share.BuildVersion=${version#v}"
# Keep symbols for debugging previews and tests.
if [[ $mode == app || $mode == dmg ]]; then
  ldflags+=" -s -w"
fi
if [[ $mode == test ]]; then
  CHISEL_FIXTURE_DIR="$PWD/.build" go test -tags mygo_nowebview -count=1 -ldflags "$ldflags" ./...
  /usr/bin/python3 -B test/integration/server_setup.py
  exit
fi
if [[ $mode == client-test ]]; then
  go build -tags "$tags" -ldflags "$ldflags" -o .build/client-loopback "$fixture"
  if [[ -z ${2:-} ]]; then
    go build -trimpath -o .build/chisel-tool github.com/jpillora/chisel
  fi
  /usr/bin/python3 -B test/integration/client_loopback.py "${2:-.build/chisel-tool}"
  exit
fi
bundle="$app/Contents"
mkdir -p "$bundle/MacOS" "$bundle/Resources"
cp packaging/macos/Info.plist "$bundle/"
plutil -replace CFBundleIdentifier -string "$identifier" "$bundle/Info.plist"
plutil -replace CFBundleExecutable -string "$binary" "$bundle/Info.plist"
plutil -lint "$bundle/Info.plist"
copy_localizations "$bundle/Resources"
cp packaging/macos/AppIcon.icns docs/app-icon.png LICENSE "$bundle/Resources/"
for mod in github.com/ebitengine/purego github.com/egoist/mygo github.com/jpillora/chisel; do
  install -m 644 "$(go list -m -f '{{.Dir}}' "$mod")/LICENSE" "$bundle/Resources/LICENSE-${mod##*/}"
done
# Generate the reference from the pinned module. Only the text ships in the app.
go build -trimpath -o ".build/chisel-tool" github.com/jpillora/chisel
.build/chisel-tool client --help > "$bundle/Resources/client-help.txt"
go build -trimpath -tags "$tags" -ldflags "$ldflags" -o "$bundle/MacOS/$binary" "$entry"
codesign --force --sign - "$app"
codesign --verify --strict "$app"
if [[ $mode == dmg ]]; then
  app_version=$(plutil -extract CFBundleShortVersionString raw "$bundle/Info.plist")
  image="ChiselMenu-$app_version-macOS-$(go env GOARCH).dmg"
  ln -s /Applications "$stage/Applications"
  cp LICENSE "$stage/LICENSE.txt"
  mkdir -p dist
  hdiutil create -quiet -ov -volname "Chisel Menu $app_version" -fs HFS+ -format ULMO -srcfolder "$stage" "dist/$image"
  hdiutil verify -quiet "dist/$image"
  (cd dist && shasum -a 256 "$image" > "$image.sha256")
  echo "Built dist/$image and dist/$image.sha256"
  exit
fi
echo "Built $app"
if [[ $mode == job-test ]]; then
  go build -tags "$tags,fixture" -ldflags "$ldflags" -o .build/job-fixture "$fixture"
  /usr/bin/python3 -B test/integration/loopback.py .build/job-fixture "$bundle/MacOS/$binary"
fi
