# Use the official Golang image to build the binary
FROM golang:1.21-alpine AS builder

WORKDIR /app

# Copy go.mod and go.sum first to leverage Docker cache
COPY go.mod go.sum ./
RUN go mod download

# Copy the rest of the source code
COPY . .

# Build the device-service binary
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o device-service ./cmd/device-service

# Use a minimal alpine image for the final stage
FROM alpine:latest

WORKDIR /app

# Install ca-certificates needed for HTTPS requests
RUN apk --no-cache add ca-certificates

# Copy the binary from the builder stage
COPY --from=builder /app/device-service .

# Create the output directory for downloaded content
RUN mkdir -p /tmp/winnow && chmod 777 /tmp/winnow

# Run the device service
ENTRYPOINT ["./device-service"]
