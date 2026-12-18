# Shortcuts for build.sh. See docs/BUILD.md.
.PHONY: all linux windows android test demo install clean

all: ; sh build.sh all
linux: ; sh build.sh linux
windows: ; sh build.sh windows
android: ; sh build.sh android
test: ; go vet ./... && go test ./...
demo: ; go run ./cmd/syncpods --demo
install: linux ; sh packaging/linux/install.sh
clean: ; rm -rf dist
