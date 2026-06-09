# ── Stage 1: build ────────────────────────────────────────────────────────────
FROM golang:1.22-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o devvault .

# ── Stage 2: minimal runtime ───────────────────────────────────────────────────
FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

# Copy the binary
COPY --from=builder /app/devvault .
# Copy default config (can be overridden via bind mount)
COPY config.json .

# The directory to watch is mounted at runtime
VOLUME ["/watch", "/app/logs", "/app/snapshots"]

ENTRYPOINT ["./devvault", "-config", "config.json"]
