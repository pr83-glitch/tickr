VERSION := 0.4.1
RELEASE_DIR ?= $(CURDIR)/Release
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.releaseDir=$(RELEASE_DIR)

.PHONY: build run test vet release install uninstall clean

# Build the tickr executable into bin/
build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/tickr ./cmd/tickr

run: build
	./bin/tickr

test:
	go test ./... -race

vet:
	go vet ./...

# Build Release/tickr-<version>-linux-<arch>/ and .tar.gz (+ .sha256)
release:
	VERSION=$(VERSION) RELEASE_DIR=$(RELEASE_DIR) ./scripts/release.sh

# Build, then run the interactive installer (asks before changing anything)
install: build
	./bin/tickr --install

uninstall: build
	./bin/tickr --uninstall

clean:
	rm -rf bin
