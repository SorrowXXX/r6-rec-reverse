#!/bin/sh
# Builds the recexport binaries exactly as the release workflow does. Anyone can
# run it with the same Go version and compare the SHA-256 with SHA256SUMS.txt of
# a release: the same source gives the same bytes.
set -eu
out=${1:-dist}
rm -rf "$out"
mkdir -p "$out"
export CGO_ENABLED=0
for target in windows/amd64 darwin/arm64 darwin/amd64 linux/amd64; do
	os=${target%/*}
	arch=${target#*/}
	dir="$out/recexport-$os-$arch"
	mkdir -p "$dir"
	exe=recexport
	[ "$os" = windows ] && exe=recexport.exe
	GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false -ldflags=-buildid= -o "$dir/$exe" ./cmd/recexport
done
(cd "$out" && find . -type f -name 'recexport*' | sort | xargs shasum -a 256 | sed 's| \./| |') > "$out/SHA256SUMS.txt"
go version
cat "$out/SHA256SUMS.txt"
