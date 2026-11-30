# Multi-stage Dockerfile for StreamView backend & worker
FROM golang:alpine AS builder

WORKDIR /src

# Install build dependencies
RUN apk add --no-cache git

# Copy dependency specifications
COPY go.mod go.sum ./
RUN go mod download

# Copy source tree
COPY . .

# Build statically linked binary
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-w -s" -o /bin/streamview ./cmd/server

# Minimal production runtime image
FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app
COPY --from=builder /bin/streamview /app/streamview

EXPOSE 8080 50051 8081 8082

ENTRYPOINT ["/app/streamview"]
