#!/usr/bin/env bash
# Run as a regular user on Linux (Linux development machine).
set -euo pipefail
cd "$(dirname "$0")"
if [[ $(go env GOOS) != linux || $(go env GOARCH) != amd64 ]]; then
  echo "Use a Linux amd64 build host" >&2
  exit 1
fi
(cd web && npm run build)
go mod verify
go test -trimpath -tags netgo,osusergo,sqlite_omit_load_extension -timeout 90s ./...
mkdir -p dist
CGO_ENABLED=1 go build -buildvcs=false -trimpath -tags netgo,osusergo,sqlite_omit_load_extension -ldflags '-s -w -linkmode external -extldflags=-static' -o dist/dumbstack ./app
(cd dist && sha256sum dumbstack > dumbstack.sha256)
