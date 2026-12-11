#!/bin/bash

set -eu

# apple lipo checks
#   - the size of each thin file fits in 32 bits unless -fat64 is specified
#   - the start offset of each slice fits in 32 bits for fat32

ARM64_FILE="./bin/arm64"
AMD64_FILE="./bin/amd64"
ARM64_LARGE_FILE=$ARM64_FILE.large

if [ ! -f $ARM64_FILE ]; then
    echo creating ARM64_FILE
    CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -o $ARM64_FILE example/main.go
fi

if [ ! -f $AMD64_FILE ]; then
    echo creating AMD64_FILE
    CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -o $AMD64_FILE example/main.go
fi

if [ ! -f large-data ]; then
    echo creating large data
    mkfile 4G large-data
fi

if [ ! -f $ARM64_LARGE_FILE ]; then
    echo creating large file
    cp $ARM64_FILE $ARM64_LARGE_FILE
    cat large-data >> $ARM64_LARGE_FILE
fi

echo compiling my lipo
make

want="file too large to be in a fat file because the size field in struct fat_arch is only 32-bits"

echo test: creating fat file with a file larger than 4GB without fat64 will fail
./bin/lipo -create -output large-fat $AMD64_FILE $ARM64_LARGE_FILE 2>&1 | grep -q "$want"
if command -v lipo >/dev/null && [ "$(uname)" = "Darwin" ]; then
    lipo -create -output large-fat-apple $AMD64_FILE $ARM64_LARGE_FILE 2>&1 | grep -q "$want"
fi
echo pass!

echo test: creating fat file with fat64 will success
./bin/lipo -create -output large-fat $AMD64_FILE $ARM64_LARGE_FILE -fat64
./bin/lipo -detailed_info large-fat | grep -q "0xcafebabf"
echo pass!

echo all test pass!
