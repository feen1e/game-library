# Images of the API (target "api") and of the database migrations (target "migrate").

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# one-off container applying the migrations with tern before the API starts
FROM golang:1.26-alpine AS migrate
RUN go install github.com/jackc/tern/v2@latest
WORKDIR /app
COPY tern.conf ./
COPY migrations ./migrations
ENTRYPOINT ["tern", "migrate", "--config", "tern.conf", "--migrations", "migrations"]

FROM alpine:3 AS api
# CA certificates are needed for HTTPS requests to Steam, IGDB and Google; wget (busybox) is used by the health check in compose.prod.yml
RUN apk add --no-cache ca-certificates && adduser -D -H -u 10001 app
COPY --from=build /out/api /usr/local/bin/api
USER app
EXPOSE 1323
ENTRYPOINT ["api"]
