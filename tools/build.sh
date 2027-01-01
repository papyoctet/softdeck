#!/bin/sh
# Tout reconstruire : l'appli Android puis les programmes Windows et Linux.
set -e
cd "$(dirname "$0")/.."
[ "$1" = noapk ] || sh tools/apk.sh
mkdir -p dist
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/SoftDeck.exe .
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/softdeck-linux .
ls -la dist
