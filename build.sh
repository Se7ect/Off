#!/bin/sh
set -e
cd "$(dirname "$0")"
go run github.com/akavel/rsrc@latest -manifest app.manifest -ico app.ico -arch amd64 -o rsrc_windows_amd64.syso
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-H windowsgui -s -w" -o off.exe .
echo "OK: off.exe"
