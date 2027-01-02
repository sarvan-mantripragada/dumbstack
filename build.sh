#!/usr/bin/env bash
# Run as a regular user on Linux (Linux development machine).
set -euo pipefail
cd "$(dirname "$0")"
if [[ $(go env GOOS) != linux || $(go env GOARCH) != amd64 ]]; then
  echo "Use a Linux amd64 build host" >&2
  exit 1
fi
bash check-branding.sh
(cd web && npm run build)
go mod verify
go test -trimpath -tags netgo,osusergo,sqlite_omit_load_extension -timeout 90s ./...
version=$(node -p 'require("./install/release.json").version')
if [[ ${1:-} == --preview ]]; then
  version=$(node -p 'require("./install/preview.json").version')
  [[ $version =~ ^[0-9]+[.][0-9]+[.][0-9]+-rc[.][1-9][0-9]*$ ]] || exit 1
fi
mkdir -p dist
for edition in local lan tailscale; do
  CGO_ENABLED=1 go build -buildvcs=false -trimpath -tags netgo,osusergo,sqlite_omit_load_extension \
    -ldflags "-s -w -linkmode external -extldflags=-static -X main.buildVersion=$version -X main.edition=$edition" \
    -o "dist/dumbstack-$edition" ./app
done
bash check-branding.sh dist/dumbstack-{local,lan,tailscale}
(cd dist && sha256sum dumbstack-{local,lan,tailscale} > SHA256SUMS)
