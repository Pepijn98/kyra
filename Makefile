.PHONY: default build_server build_client test

default: build_server

build_server:
	go build -mod=readonly -o bin/kyra$(shell go env GOEXE) .

test:
	go test -mod=readonly -count=1 ./...

# Optional legacy dashboard, independent of the v2 backend.
build_client:
	cd template && pnpm run build
