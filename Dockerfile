# Stage 1: Build
FROM golang:1.26-alpine AS builder

WORKDIR /src

# Copy go module files first for layer caching
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

# Copy source and build
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build \
      -ldflags="-s -w -X main.Version=docker" \
      -o /tarot-quest \
      ./cmd/tarot-quest

# Stage 2: Minimal runtime
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /tarot-quest /tarot-quest
COPY configs/config.docker.yaml /etc/tarot-quest/config.yaml

EXPOSE 8080

ENTRYPOINT ["/tarot-quest", "-config", "/etc/tarot-quest/config.yaml"]
