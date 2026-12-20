# Базовые образы. Собираются ОДИН раз (или загружаются с флешки), дальше интернет не нужен.
# Префикс localhost/ в их именах означает, что Docker не ищет эти образы в интернете.

# Компилятор Go + все библиотеки проекта + прогретый кеш компиляции
FROM golang:1.26-alpine AS go-build
ENV CGO_ENABLED=0 GOTOOLCHAIN=local
WORKDIR /warmup
COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /tmp/bin/ ./cmd/... && go vet ./... && go test ./... \
    && rm -rf /warmup /tmp/bin && find /go/pkg/mod/cache -name '*.zip' -delete
# Дальше всё берём только из кеша, в интернет не ходим
ENV GOPROXY=off GOFLAGS=-mod=readonly

FROM alpine:3.22 AS alpine
FROM grafana/grafana:12.1.0 AS grafana
FROM grafana/tempo:2.8.2 AS tempo
FROM prom/prometheus:v3.5.0 AS prometheus
