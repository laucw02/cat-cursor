#!/bin/sh
# Build "out/Cat Cursor.app" for this Mac. Happy cat pictures in local/360/poses
# frames in local/happy-cat and music in local/music, if any, go inside it; they
# are not part of the project and must not be shared.
set -eu
cd "$(dirname "$0")/.."
app="out/Cat Cursor.app/Contents"
go run ./cmd/assets
rm -rf "out/Cat Cursor.app"
mkdir -p "$app/MacOS" "$app/Resources"
cp packaging/Info.plist "$app/"
cp out/CatCursor.icns "$app/Resources/"
go build -buildvcs=false -o "$app/MacOS/CatCursor" ./cmd/catcursor
if [ -d local/360/poses ]; then
	cp -R local/360/poses "$app/Resources/happy-cat-poses"
fi
if [ -d local/happy-cat ]; then
	cp -R local/happy-cat "$app/Resources/"
fi
if [ -d local/music ]; then
	cp -R local/music "$app/Resources/"
fi
codesign --force --sign - "out/Cat Cursor.app"
