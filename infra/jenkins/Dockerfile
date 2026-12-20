ARG MIRROR=docker.io
FROM ${MIRROR}/library/docker:28-cli AS docker-cli

FROM ${MIRROR}/jenkins/jenkins:2.580.3-lts-alpine
USER root
# Клиент Docker с compose и buildx: сам Docker остаётся на компьютере, Jenkins только отдаёт команды
COPY --from=docker-cli /usr/local/bin/docker /usr/local/bin/docker
COPY --from=docker-cli /usr/local/libexec/docker/cli-plugins /usr/local/libexec/docker/cli-plugins
# Плагины ставятся в образ заранее, чтобы на зачёте ничего не скачивать
COPY plugins.txt /usr/share/jenkins/ref/plugins.txt
RUN jenkins-plugin-cli --plugin-file /usr/share/jenkins/ref/plugins.txt
COPY init.groovy /usr/share/jenkins/ref/init.groovy.d/arena.groovy.override
ENV JAVA_OPTS="-Xmx512m -XX:+UseSerialGC -Djenkins.install.runSetupWizard=false -Dhudson.model.UpdateCenter.never=true -Dfile.encoding=UTF-8 -Duser.timezone=Europe/Moscow"
