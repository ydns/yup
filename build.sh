#!/bin/sh
set -eu
version=${1:?missing version}
mkdir -p dist
export CGO_ENABLED=0
for target in linux/amd64 linux/arm64 linux/arm windows/amd64 windows/arm64 darwin/amd64 darwin/arm64 freebsd/amd64; do
    export GOOS=${target%/*} GOARCH=${target#*/}
    arch=$GOARCH
    if [ "$arch" = arm ]; then
        export GOARM=7
        arch=armv7
    fi
    name="yup-${version}-${GOOS}-${arch}"
    if [ "$GOOS" = windows ]; then name="$name.exe"; fi
    echo "Building $name"
    go build -trimpath -ldflags="-s -w -X main.version=$version" -o "dist/$name" ./cmd/yup
done
cp LICENSE dist/
cp README.md yup.conf.example dist/
cp -R examples/. dist/examples/
