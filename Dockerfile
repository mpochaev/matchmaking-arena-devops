# Один multi-stage Dockerfile на все 5 сервисов. Какой сервис собрать, говорит аргумент SERVICE.

# ---------- Стадия 1: компиляция и тесты ----------
FROM localhost/arena-java-build:1 AS build
WORKDIR /src
COPY . .
# -o = offline: библиотеки уже лежат в базовом образе, интернет не нужен.
# outputTimestamp = одинаковый код даёт одинаковый jar, поэтому неизменённые сервисы не пересоздаются.
RUN mvn -o -B -ntp package -Dproject.build.outputTimestamp=2026-01-01T00:00:00Z

# ---------- Стадия 2: то, что реально запускается ----------
FROM localhost/arena-java-run:1
LABEL project=arena
ARG SERVICE
WORKDIR /app
COPY --from=build /src/${SERVICE}/target/*.jar app.jar
USER app
# Ограничиваем память и упрощаем JIT: 5 сервисов должны поместиться на слабом компьютере
ENV JAVA_TOOL_OPTIONS="-Xmx160m -Xss512k -XX:+UseSerialGC -XX:TieredStopAtLevel=1 -XX:MaxMetaspaceSize=160m"
ENTRYPOINT ["java", "-jar", "app.jar"]
