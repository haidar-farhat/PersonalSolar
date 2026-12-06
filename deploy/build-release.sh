#!/bin/sh
set -eu

out=${1:-bin/release}
mkdir -p "$out"
export CGO_ENABLED=0 GOOS=linux GOARM=7 GOMIPS=softfloat

build() {
    GOARCH=$1 go build -trimpath -ldflags '-s -w' -o "$out/personalsolar-$2" .
    if [ "$3" = whatsapp ]; then
        GOARCH=$1 go build -trimpath -ldflags '-s -w' -tags whatsapp -o "$out/personalsolar-$2-whatsapp" .
    fi
}

build arm64 arm64 whatsapp
build amd64 amd64 whatsapp
build arm armv7 whatsapp
GOARM=5,softfloat build arm armv5 whatsapp
build mips mips core
build mipsle mipsle core
cp deploy/personalsolar "$out/personalsolar.init"
cp mock.json "$out/mock.json"
if [ -n "${RELEASE_TAG:-}" ]; then
    sed "s|releases/latest/download|releases/download/$RELEASE_TAG|" deploy/install.sh > "$out/install.sh"
else
    cp deploy/install.sh "$out/install.sh"
fi
(cd "$out" && sha256sum personalsolar-* personalsolar.init mock.json install.sh > SHA256SUMS)
