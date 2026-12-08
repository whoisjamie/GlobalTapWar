FROM golang:1.23-alpine AS builder

WORKDIR /app
COPY go.mod ./
COPY go.sum ./
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o bot main.go

FROM alpine:3.20
RUN apk --no-cache add ca-certificates wget
COPY --from=builder /app/bot /bot
EXPOSE 8081
ENTRYPOINT ["/bot"]
