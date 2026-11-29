.PHONY: test build-engine lint

test:
	cd engine && go test -race ./... ./testdata/mockserver/...

build-engine:
	cd engine && go build ./... ./testdata/mockserver/...

lint:
	cd engine && go vet ./... ./testdata/mockserver/... && golangci-lint run ./...

