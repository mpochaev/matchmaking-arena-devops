# Базовые образы. Собираются ОДИН раз (или загружаются с флешки), дальше интернет не нужен.
# Префикс localhost/ в их именах означает, что Docker не ищет эти образы в интернете.

# Maven + JDK + все библиотеки проекта, уже скачанные в /root/.m2
FROM maven:3.9-eclipse-temurin-21 AS java-build
WORKDIR /warmup
COPY . .
RUN mvn -B -q package && cd / && rm -rf /warmup /root/.m2/repository/edu/rutmiit

# Только Java для запуска, без компилятора и исходников
FROM eclipse-temurin:21-jre-alpine AS java-run
RUN adduser -D app

FROM alpine:3.22 AS alpine
FROM grafana/grafana:12.1.0 AS grafana
FROM grafana/tempo:2.8.2 AS tempo
FROM prom/prometheus:v3.5.0 AS prometheus
