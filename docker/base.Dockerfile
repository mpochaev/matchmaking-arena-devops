# Базовые образы. Собираются ОДИН раз (или загружаются с флешки), дальше интернет не нужен.
# Префикс localhost/ в их именах означает, что Docker не ищет эти образы в интернете.

# Откуда скачивать. Если Docker Hub недоступен, сюда подставляется зеркало (переменная MIRROR)
ARG MIRROR=docker.io

# Maven + JDK + все библиотеки проекта, уже скачанные в /root/.m2
FROM ${MIRROR}/library/maven:3.9-eclipse-temurin-21 AS java-build
WORKDIR /warmup
COPY . .
RUN mvn -B -q package && cd / && rm -rf /warmup /root/.m2/repository/edu/rutmiit

# Только Java для запуска, без компилятора и исходников
FROM ${MIRROR}/library/eclipse-temurin:21-jre-alpine AS java-run
RUN adduser -D app

FROM ${MIRROR}/library/alpine:3.22 AS alpine
FROM ${MIRROR}/grafana/grafana:12.1.0 AS grafana
FROM ${MIRROR}/grafana/tempo:2.8.2 AS tempo
FROM ${MIRROR}/prom/prometheus:v3.5.0 AS prometheus
FROM ${MIRROR}/library/rabbitmq:4.3.6-management-alpine AS rabbitmq
