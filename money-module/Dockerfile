# syntax=docker/dockerfile:1
# Build from the repo root: docker build -f money-module/Dockerfile .
FROM golang:1.26-bookworm

WORKDIR /app

# Copy local protos module first (required by `replace ../protos` in go.mod)
COPY protos/ ./protos/
COPY money-module/go.mod money-module/go.sum ./money-module/

WORKDIR /app/money-module
RUN go mod download

COPY money-module/ .
RUN CGO_ENABLED=1 go build -o /app/bin/money-module .

EXPOSE 6767

CMD ["/app/bin/money-module"]
