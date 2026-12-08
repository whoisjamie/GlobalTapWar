FROM golang:1.23-alpine AS builder

RUN go install github.com/jackc/tern/v2@latest

FROM alpine:latest
RUN apk add --no-cache bash

COPY --from=builder /go/bin/tern /usr/local/bin/tern
WORKDIR /app
COPY migrations/ ./migrations/
COPY tern.conf .
COPY tern-wrapper.sh .

ENTRYPOINT ["sh", "/app/tern-wrapper.sh"]
CMD ["status"]
