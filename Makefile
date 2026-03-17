.PHONY: build test run-stub run-device clean

# Build all binaries
build:
	go build -o bin/device-service ./cmd/device-service
	go build -o bin/stub-server ./cmd/stub-server

# Run unit tests
test:
	go test -v ./...

# Run the stub server locally
run-stub:
	go run cmd/stub-server/main.go

# Run the device service locally
run-device:
	go run cmd/device-service/main.go

# Build the Docker image for the device service
docker-build:
	docker build -t winnow-device-agent .

# Run the device service via Docker
docker-run:
	docker run --rm \
		--name winnow-device-agent \
		-e WINNOW_ENDPOINT_URL=http://host.docker.internal:8080/v2/manifest \
		winnow-device-agent

# Clean built binaries
clean:
	rm -rf bin/
