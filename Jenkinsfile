// Пайплайн: взять код -> проверить и скомпилировать -> собрать образы -> запустить -> проверить
pipeline {
    agent any                                  // выполнять на самом Jenkins

    options {
        skipDefaultCheckout()                  // код берём явно, в первом этапе
        disableConcurrentBuilds()              // две сборки одновременно не запускать
        timeout(time: 30, unit: 'MINUTES')     // зависшую сборку остановить
        buildDiscarder(logRotator(numToKeepStr: '20'))
    }

    environment {
        APP_VERSION = "${BUILD_NUMBER}"        // номер сборки попадёт в compose и на страницу
        BUILDX_NO_DEFAULT_ATTESTATIONS = '1'   // не добавлять в образ время сборки: неизменённые сервисы не пересоздаются
    }

    stages {
        stage('Исходники') {
            steps {
                checkout scm                   // копия папки проекта в рабочую папку Jenkins
                // Блокнот Windows может добавить в начало файла метку BOM, javac её не понимает
                sh '''BOM=$(printf '\\357\\273\\277'); find . -name '*.java' -exec sed -i "1s/^$BOM//" {} +'''
                sh 'docker version --format "Docker {{.Server.Version}}" && docker compose version'
            }
        }

        stage('Компиляция и тесты') {
            steps {
                // стадия build из Dockerfile: если код не компилируется или тест упал, дальше не идём
                sh 'docker build --progress=plain --target build -t arena-build --label project=arena .'
            }
        }

        stage('Сборка образов') {
            steps {
                sh 'docker compose build'
            }
        }

        stage('Запуск') {
            steps {
                // пересоздаются только изменившиеся контейнеры; --wait ждёт статуса healthy
                sh 'docker compose up -d --wait --wait-timeout 600'
            }
        }

        stage('Проверка') {
            steps {
                // Jenkins в одной сети с сервисами, поэтому обращается к ним по имени
                sh 'curl -fsS --retry 10 --retry-delay 3 --retry-connrefused http://matchmaking:8080/info'
                sh 'curl -fsS --retry 10 --retry-delay 3 --retry-connrefused http://grafana:3000/api/health'
                sh 'docker compose ps'
            }
        }
    }

    post {
        success { echo "ГОТОВО: сборка ${BUILD_NUMBER} запущена" }
        failure {
            echo 'ОШИБКА. Если упала компиляция или тест, прежняя версия продолжает работать'
            sh 'docker compose ps -a && docker compose logs --tail 30 || true'
        }
        always {
            sh 'docker image prune -f --filter label=project=arena || true'   // убрать старые образы проекта
        }
    }
}
