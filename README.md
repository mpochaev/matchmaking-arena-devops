# Matchmaking Arena

Подбор игроков в матчи: 5 микросервисов на Java (Spring Boot), которые общаются через RabbitMQ и gRPC.
Система поднимается через Docker Compose, собирается пайплайном Jenkins, метрики и трассировки видны в Grafana.

## Как устроено

```
браузер, simulator
      |  REST
 matchmaking ---- события ----> RabbitMQ ----> match-log-service      (журнал событий)
      ^                            |  '------> notification-service   (события в браузере)
      |                            v
      |                grpc-match-enrichment-client
      |                            |  gRPC
      |                            v
      '--- match.enriched --- grpc-match-analytics-server             (новый рейтинг)
```

Метрики: сервисы -> Prometheus -> Grafana. Трассировки: сервисы -> Tempo -> Grafana.

## Запуск

Нужен Docker Desktop (Windows) или Docker Engine с Compose v2 (Linux). Команды выполняются в папке проекта.

```
# 1. Базовые образы с зависимостями: один раз, нужен интернет
docker compose -f compose.base.yml build
docker compose build jenkins

# 2. Jenkins. Он сам соберёт и запустит остальную систему
docker compose up -d jenkins
```

Если Docker Hub недоступен, перед шагом 1: `$env:MIRROR="mirror.gcr.io"` (PowerShell) или `export MIRROR=mirror.gcr.io` (Linux).
Если есть архив с образами, вместо шага 1: `docker load -i arena-java.tar`. Интернет тогда не нужен.
Без Jenkins: `docker compose up -d --build`. Остановить всё: `docker compose --profile ci down -v`.

Всё это делает один скрипт: `START.cmd` в Windows, `sh start.sh` в Linux.

| Страница | Адрес | Вход |
|---|---|---|
| Проект | http://localhost:8080 | |
| Grafana | http://localhost:3000 | без входа |
| Jenkins | http://localhost:8090 | admin / admin |
| RabbitMQ | http://localhost:15672 | arena / arena |
| Prometheus | http://localhost:9090 | |

Порты задаются в файле `.env`.

## Пересборка после изменения кода

1. Изменить код и сохранить файл.
2. В Jenkins открыть `matchmaking-arena` и нажать «Собрать сейчас».
3. Обновить страницу проекта: номер сборки увеличится.

Если код не компилируется или тест не прошёл, пайплайн останавливается до запуска, и прежняя версия продолжает работать.

## Файлы

| Файл | Назначение |
|---|---|
| `docker-compose.yml` | вся система |
| `Jenkinsfile` | этапы пайплайна |
| `Dockerfile` | multi-stage сборка сервисов |
| `docker/base.Dockerfile`, `compose.base.yml` | базовые образы с зависимостями |
| `infra/` | Jenkins, Prometheus, Tempo, Grafana, генератор нагрузки |
