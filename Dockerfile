# Один multi-stage Dockerfile на все 5 сервисов. Какой сервис собрать, говорит аргумент SERVICE.

# ---------- Стадия 1: тесты и компиляция ----------
FROM localhost/arena-go-build:1 AS build
WORKDIR /src
COPY . .
RUN go vet ./... && go test ./...
# CGO_ENABLED=0 (задан в базовом образе) = один файл без внешних библиотек
RUN go build -trimpath -ldflags="-s -w" -o /bin/ ./cmd/...

# ---------- Стадия 2: то, что реально запускается ----------
FROM localhost/arena-alpine:1
LABEL project=arena
ARG SERVICE
COPY --from=build /bin/${SERVICE} /app
USER nobody
ENTRYPOINT ["/app"]
