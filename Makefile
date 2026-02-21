.PHONY: all build test clean install

all: build

build:
	go build -o trees-tdd ./cmd/trees_tdd

test:
	go test -v ./...

clean:
	rm -f trees-tdd

install: build
	mkdir -p ~/.local/bin
	cp trees-tdd ~/.local/bin/trees-tdd
