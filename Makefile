.PHONY: build check fmt test vet

build:
	go build -mod=vendor -trimpath ./cmd/stepan

fmt:
	gofmt -w cmd internal

test:
	go test -mod=vendor -race ./...

vet:
	go vet -mod=vendor ./...

check: test vet build
