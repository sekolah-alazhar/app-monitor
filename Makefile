BINARY  := app-monitor
VERSION ?= v2.0.2
DIST    := dist
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: all build release test vet fmt run install clean

all: build

## build : binary untuk mesin ini
build:
	CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BINARY) ./cmd/app-monitor
	@ls -lh $(BINARY)

## release : linux amd64/arm64 + windows amd64 + SHA256SUMS
release: test vet
	@mkdir -p $(DIST)
	CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o $(DIST)/app-monitor-linux-amd64          ./cmd/app-monitor
	CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -trimpath -ldflags="$(LDFLAGS)" -o $(DIST)/app-monitor-linux-arm64          ./cmd/app-monitor
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o $(DIST)/app-monitor-windows-amd64.exe    ./cmd/app-monitor
	@cd $(DIST) && sha256sum app-monitor-linux-* app-monitor-windows-* > SHA256SUMS
	@ls -lh $(DIST)/

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -l -w .

## run : jalankan lokal (DB di ./data)
run:
	go run ./cmd/app-monitor

## install : pasang ke /usr/local/bin (root)
install: release
	install -o root -g root -m 0755 $(DIST)/app-monitor-linux-amd64 /usr/local/bin/app-monitor

clean:
	rm -rf $(BINARY) $(DIST)
