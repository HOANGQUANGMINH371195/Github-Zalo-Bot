.PHONY: build test check run bridge docker

build:
	go build -o app ./cmd/server

test:
	go test ./...

check:
	go test -race ./...
	go vet ./...
	cd bridge && npm run check

run:
	go run ./cmd/server

bridge:
	cd bridge && npm start

docker:
	docker build -t github-zalo-bot .
