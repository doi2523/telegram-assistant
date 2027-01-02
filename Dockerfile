FROM golang:1.26-alpine AS builder

WORKDIR /app

ENV GOTOOLCHAIN=auto

RUN apk add --no-cache ca-certificates git

COPY go.mod go.sum* ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/

RUN CGO_ENABLED=0 GOMAXPROCS=2 GOOS=linux go build -p 2 -trimpath -ldflags="-w -s" -o telegram-assistant ./cmd/bot

FROM alpine:latest

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

COPY --from=builder /app/telegram-assistant /app/telegram-assistant

CMD ["/app/telegram-assistant"]
