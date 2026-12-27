#!/usr/bin/env bash
set -euo pipefail
tag=${1:?expected a version tag}
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+([-+][a-zA-Z0-9.-]+)?$ ]] || exit 2
mkdir dist
for os in linux darwin windows; do
  for arch in amd64 arm64; do
    binary=mcp-hetzner
    if [[ $os == windows ]]; then binary+=.exe; fi
    archive=mcp-hetzner-${tag}-${os}-${arch}
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -buildvcs=false -trimpath \
      -ldflags "-s -w -X github.com/kivox/hetzner-mcp/internal/server.Version=${tag#v}" \
      -o "dist/$binary" ./cmd/mcp-hetzner
    if [[ $os == windows ]]; then
      zip -jq "dist/$archive.zip" "dist/$binary" LICENSE README.md
    else
      tar -czf "dist/$archive.tar.gz" LICENSE README.md -C dist "$binary"
    fi
  done
done
(cd dist && sha256sum -- *.tar.gz *.zip > SHA256SUMS && sha256sum -c SHA256SUMS)
