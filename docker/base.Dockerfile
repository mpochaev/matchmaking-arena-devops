# Базовые образы. Собираются ОДИН раз (или загружаются с флешки), дальше интернет не нужен.
# Префикс localhost/ в их именах означает, что Docker не ищет эти образы в интернете.

# Откуда скачивать. Если Docker Hub недоступен, сюда подставляется зеркало (переменная MIRROR)
ARG MIRROR=docker.io

# Компилятор Go + все библиотеки проекта + прогретый кеш компиляции
FROM ${MIRROR}/library/golang:1.26-alpine AS go-build
ENV CGO_ENABLED=0 GOTOOLCHAIN=local
WORKDIR /warmup
COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /tmp/bin/ ./cmd/... && go vet ./... && go test ./... \
    && rm -rf /warmup /tmp/bin && find /go/pkg/mod/cache -name '*.zip' -delete
# Дальше всё берём только из кеша, в интернет не ходим
ENV GOPROXY=off GOFLAGS=-mod=readonly

FROM ${MIRROR}/library/alpine:3.22 AS alpine
FROM ${MIRROR}/grafana/grafana:12.1.0 AS grafana
FROM ${MIRROR}/grafana/tempo:2.8.2 AS tempo
FROM ${MIRROR}/prom/prometheus:v3.5.0 AS prometheus
FROM ${MIRROR}/library/rabbitmq:4.3.6-management-alpine AS rabbitmq
