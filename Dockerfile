FROM golang:1.27.5-alpine3.25 AS builder

RUN apk add --no-cache \
    build-base \
    libwebp-dev

WORKDIR /app

COPY ./api/go.mod .
COPY ./api/go.sum .
RUN go mod download

RUN go install github.com/swaggo/swag/cmd/swag@v1.16.6

COPY ./api .

RUN swag init -g main.go -o ./docs

RUN go build -o main main.go

FROM alpine:3.25.1

RUN apk upgrade --no-cache && addgroup -S -g 102 app && adduser -S -u 101 -G app app \
    && apk add --no-cache \
    libwebp \
    varnish \
    tzdata

WORKDIR /app

COPY --from=builder /app/main .
COPY --from=builder /app/docs ./docs

COPY default.vcl /etc/varnish/default.vcl
COPY entrypoint.sh ./entrypoint.sh
COPY --from=builder /app/db ./db

RUN chmod +x ./entrypoint.sh \
    && chown app:app /etc/varnish \
    && chown app:app /var/lib/varnish \
    && chown -R app:app /app

USER app

EXPOSE 8080

CMD ["/bin/sh", "/app/entrypoint.sh"]
