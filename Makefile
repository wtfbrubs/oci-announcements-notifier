BIN := bin/notifier
PKG := ./cmd/notifier

.PHONY: build run test fmt vet tidy clean docker

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o $(BIN) $(PKG)

run:
	go run $(PKG) -config config.yaml

test:
	go test ./...

fmt:
	go fmt ./...

vet:
	go vet ./...

tidy:
	go mod tidy

clean:
	rm -rf bin/ dist/

docker:
	docker build -t oci-announcements-notifier:local .
