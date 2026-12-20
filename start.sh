#!/bin/sh
# Запуск на Linux: Docker должен быть установлен
cd "$(dirname "$0")" || exit 1
set -e
[ -n "$IMAGES_DIR" ] || IMAGES_DIR=../images

if ! docker image inspect localhost/arena-java-build:1 localhost/arena-java-run:1 arena-jenkins localhost/arena-alpine:1 localhost/arena-grafana:1 localhost/arena-tempo:1 localhost/arena-prometheus:1 rabbitmq:4.3.6-management-alpine > /dev/null 2>&1; then
    if [ -f "$IMAGES_DIR/arena-java.tar" ]; then
        echo "Загружаю образы из $IMAGES_DIR/arena-java.tar"
        docker load -i "$IMAGES_DIR/arena-java.tar"
    else
        echo "Архива с образами нет, собираю через интернет (10-30 минут)"
        docker compose -f compose.base.yml build
        docker compose build jenkins
        docker compose pull rabbitmq
    fi
fi

docker compose up -d --no-build jenkins
echo "Жду Jenkins и первую сборку"
until docker compose exec -T jenkins curl -fs -o /dev/null http://matchmaking:8080/info 2> /dev/null; do
    printf .
    sleep 5
done
. ./.env
echo
echo "Проект:  http://localhost:$APP_PORT"
echo "Jenkins: http://localhost:$JENKINS_PORT  (admin / admin)"
echo "Grafana: http://localhost:$GRAFANA_PORT"
