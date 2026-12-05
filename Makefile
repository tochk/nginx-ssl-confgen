VERSION=1.2.0
AMD_DEB_DIR=/tmp/nginx-ssl-confgen_${VERSION}_amd64
ARM_DEB_DIR=/tmp/nginx-ssl-confgen_${VERSION}_arm64

GO_BUILD=CGO_ENABLED=0 GOOS=linux go build -trimpath

.PHONY: test lint fmt build-amd64 build-arm64 build-deb-amd64 build-deb-arm64 all-amd all-arm all

test:
	go test -race ./...

lint:
	golangci-lint run

fmt:
	golangci-lint fmt

build-amd64:
	GOARCH=amd64 ${GO_BUILD} -o bin/nginx-ssl-confgen-amd64 ./cmd/nginx-ssl-confgen

build-arm64:
	GOARCH=arm64 ${GO_BUILD} -o bin/nginx-ssl-confgen-arm64 ./cmd/nginx-ssl-confgen

build-deb-arm64: build-arm64
	rm -rf ${ARM_DEB_DIR}
	mkdir -p ${ARM_DEB_DIR}/usr/local/bin/
	cp bin/nginx-ssl-confgen-arm64 ${ARM_DEB_DIR}/usr/local/bin/nginx-ssl-confgen
	cp -r deb/DEBIAN-arm64 ${ARM_DEB_DIR}/DEBIAN
	dpkg-deb --build --root-owner-group ${ARM_DEB_DIR} bin/

build-deb-amd64: build-amd64
	rm -rf ${AMD_DEB_DIR}
	mkdir -p ${AMD_DEB_DIR}/usr/local/bin/
	cp bin/nginx-ssl-confgen-amd64 ${AMD_DEB_DIR}/usr/local/bin/nginx-ssl-confgen
	cp -r deb/DEBIAN-amd64 ${AMD_DEB_DIR}/DEBIAN
	dpkg-deb --build --root-owner-group ${AMD_DEB_DIR} bin/

all-amd: build-deb-amd64

all-arm: build-deb-arm64

all: all-amd all-arm
