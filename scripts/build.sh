#!/bin/sh
# Compile codable pour tous les systèmes dans dist/, avec checksums.txt et les scripts
# d'installation. Usage : scripts/build.sh <version> [<compte GitHub>/<dépôt>]
set -eu
cd "$(dirname "$0")/.."
VERSION="${1:?version attendue, ex. 1.0.0}"
REPO="${2:-}"
rm -rf dist && mkdir dist
for target in darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64; do
  os="${target%/*}"; arch="${target#*/}"; ext=""
  [ "$os" = windows ] && ext=".exe"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -buildvcs=false \
    -ldflags "-s -w -X codable-cli/internal/cmd.Version=$VERSION" -o "dist/codable_${os}_${arch}${ext}" .
done
for f in install.sh install.ps1; do sed "s#__REPO__#$REPO#" "$f" > "dist/$f"; done
(cd dist && sha256sum codable_* > checksums.txt)
ls -l dist
