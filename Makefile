# Go finds its own files. A wrong GOROOT in the shell, which some version managers set, breaks go vet.
unexport GOROOT

.PHONY: check build

check:
	@files="$$(gofmt -l .)"; if [ -n "$$files" ]; then echo "gofmt needed:"; echo "$$files"; exit 1; fi
	go vet ./...
	go test -race ./...
	go run ./tools/catalog check

build:
	go build -o dist/hexrex ./cmd/hexrex
