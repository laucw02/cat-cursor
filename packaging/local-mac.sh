#!/bin/sh
# Build "out/Cat Cursor.app" for this Mac, with the happy cat frames in
# local/happy-cat and the music in local/music inside it. Those belong to their
# owners and are not covered by the project's licence: see README.md.
set -eu
cd "$(dirname "$0")/.."
app="out/Cat Cursor.app/Contents"
go run ./cmd/assets
rm -rf "out/Cat Cursor.app"
mkdir -p "$app/MacOS" "$app/Resources"
cp packaging/Info.plist "$app/"
cp out/CatCursor.icns "$app/Resources/"
go build -buildvcs=false -o "$app/MacOS/CatCursor" ./cmd/catcursor
if [ -d local/happy-cat ]; then
	cp -R local/happy-cat "$app/Resources/"
fi
if [ -d local/music ]; then
	cp -R local/music "$app/Resources/"
fi
codesign --force --sign - "out/Cat Cursor.app"
