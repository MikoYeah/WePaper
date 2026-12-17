.PHONY: run build build-linux clean

run:
	go run ./cmd/wepaper

build:
	go build -trimpath -ldflags="-s -w" -o bin/wepaper ./cmd/wepaper

build-linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o bin/wepaper-linux-amd64 ./cmd/wepaper

clean:
	rm -rf bin/ data/
