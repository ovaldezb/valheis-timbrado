# Compila cada Lambda de Go a bin/<función>.zip (un binario `bootstrap` para provided.al2023/arm64).
# Serverless las toma con `package.artifact` (docs/decisiones.md, D-007).

GO_FUNCTIONS := $(notdir $(wildcard cmd/*))
ZIPS := $(addprefix bin/,$(addsuffix .zip,$(GO_FUNCTIONS)))
GOFLAGS_BUILD := -trimpath -tags lambda.norpc -ldflags="-s -w"

.PHONY: build test test-integration lint fmt clean

build: $(ZIPS)

bin/%.zip: $(shell find cmd internal -name '*.go' -not -name '*_test.go') go.mod go.sum
	@mkdir -p bin/$*
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build $(GOFLAGS_BUILD) -o bin/$*/bootstrap ./cmd/$*
	@cd bin/$* && rm -f ../$*.zip && zip -q -X ../$*.zip bootstrap

test:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

# Requiere un mongo local, p. ej.: docker run -d --rm --ulimit nofile=64000:64000 -p 27018:27017 mongo:8
# (sin --ulimit, Mongo puede cerrarse a media suite con "Too many open files")
test-integration:
	MONGODB_TEST_URI=$${MONGODB_TEST_URI:-mongodb://localhost:27018} go test -race ./...

lint:
	@test -z "$$(gofmt -l cmd internal)" || (gofmt -l cmd internal; exit 1)
	go vet ./...
	staticcheck ./...

fmt:
	gofmt -w cmd internal

clean:
	rm -rf bin coverage.out
