#!/bin/sh
# Builds SyncPods into dist/.
#
#   ./build.sh                  Windows and Linux (amd64 and arm64)
#   ./build.sh linux            Linux only
#   ./build.sh windows          Windows only
#   ./build.sh android          the Go core for Android (android/app/libs/syncpods.aar);
#                               needs a JDK, the Android SDK and NDK, see docs/BUILD.md
#   VERSION=1.2.3 ./build.sh    set the version shown in the app
set -eu
cd "$(dirname "$0")"

version=${VERSION:-}
if [ -z "$version" ]; then
    version=$(git describe --tags --abbrev=0 2>/dev/null || true)
    version=${version#v}
    [ -n "$version" ] || version=1.0.0
fi

mkdir -p dist

linux() {
    for arch in amd64 arm64; do
        out=dist/syncpods-linux-$arch
        CGO_ENABLED=0 GOOS=linux GOARCH=$arch \
            go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$out" ./cmd/syncpods
        echo "$out"
    done
}

windows() {
    for arch in amd64 arm64; do
        out=dist/SyncPods-windows-$arch.exe
        CGO_ENABLED=0 GOOS=windows GOARCH=$arch \
            go build -trimpath -ldflags "-s -w -H windowsgui -X main.version=$version" -o "$out" ./cmd/syncpods
        echo "$out"
    done
}

android() {
    # gomobile and gobind in the versions pinned by go.mod (tool directives).
    go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
    gopath_bin=$(go env GOBIN)
    [ -n "$gopath_bin" ] || gopath_bin=$(go env GOPATH)/bin
    PATH=$gopath_bin:$PATH gomobile bind -target=android/arm64,android/amd64 -androidapi 26 \
        -javapkg=app.syncpods.core \
        -ldflags "-s -w -X github.com/AristarhUcolov/SyncPods/mobile.version=$version" \
        -o android/app/libs/syncpods.aar ./mobile
    echo "android/app/libs/syncpods.aar"
    echo "Next: build the APK in Android Studio, or: VERSION=$version gradle -p android assembleDebug"
}

case ${1:-all} in
    all) windows; linux ;;
    linux) linux ;;
    windows) windows ;;
    android) android ;;
    *) echo "usage: $0 [all|linux|windows|android]" >&2; exit 2 ;;
esac
