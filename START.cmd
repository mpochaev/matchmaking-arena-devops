@echo off
chcp 866 >nul
setlocal EnableExtensions EnableDelayedExpansion
title Matchmaking Arena
cd /d "%~dp0"
set "PATH=%PATH%;%ProgramFiles%\Docker\Docker\resources\bin"
set "DD=%ProgramFiles%\Docker\Docker\Docker Desktop.exe"

echo.
echo [1 из 5] Проверяю Docker
docker ps >nul 2>nul
if not errorlevel 1 goto docker_ok
if not exist "%DD%" goto no_docker
echo     Docker не запущен, запускаю Docker Desktop. Если откроется окно с соглашением, нажать Accept
start "" "%DD%"
set /a N=0
:wait_docker
timeout /t 5 /nobreak >nul
docker ps >nul 2>nul
if not errorlevel 1 goto docker_ok
set /a N+=1
if !N! geq 60 goto docker_fail
<nul set /p "=."
goto wait_docker

:docker_ok
set "OSTYPE="
for /f %%i in ('docker version --format "{{.Server.Os}}" 2^>nul') do set "OSTYPE=%%i"
if /i "!OSTYPE!"=="windows" (
    echo     Docker в режиме Windows-контейнеров, переключаю на Linux
    "%ProgramFiles%\Docker\Docker\DockerCli.exe" -SwitchLinuxEngine
    timeout /t 20 /nobreak >nul
)
docker compose version >nul 2>nul
if errorlevel 1 goto no_compose
echo     Docker работает

echo [2 из 5] Проверяю образы
set "MISSING="
for %%i in (localhost/arena-java-build:1 localhost/arena-java-run:1 arena-jenkins localhost/arena-alpine:1 localhost/arena-grafana:1 localhost/arena-tempo:1 localhost/arena-prometheus:1 rabbitmq:4.3.6-management-alpine) do (
    docker image inspect %%i >nul 2>nul
    if errorlevel 1 set "MISSING=1"
)
if not defined MISSING goto images_ok
set "TAR="
for %%d in ("%IMAGES_DIR%" "%~dp0images" "%~dp0..\images") do if exist "%%~d\arena-java.tar" set "TAR=%%~d\arena-java.tar"
if not defined TAR goto from_internet
echo     Загружаю образы из файла !TAR!
echo     Это займет от 2 до 10 минут, окно не закрывать
docker load -i "!TAR!"
if errorlevel 1 goto load_fail
goto images_ok

:from_internet
echo     Файла arena-java.tar рядом нет, собираю образы через интернет: 10-30 минут
docker compose -f compose.base.yml build
if errorlevel 1 goto net_fail
docker compose build jenkins
if errorlevel 1 goto net_fail
docker compose pull rabbitmq
if errorlevel 1 goto net_fail

:images_ok
echo     Образы на месте

echo [3 из 5] Проверяю порты
rem если запущен другой вариант проекта (Java вместо Go или наоборот), убрать его: имена и порты у них общие
set "ANY="
set "MINE="
for /f %%i in ('docker ps -aq --filter "label=com.docker.compose.project=arena"') do set "ANY=1"
for /f %%i in ('docker ps -aq --filter "label=com.docker.compose.project.working_dir=%cd%"') do set "MINE=1"
if defined ANY if not defined MINE (
    echo     Останавливаю другой вариант проекта
    docker compose --profile ci down -v --remove-orphans >nul 2>nul
)
set "RUNNING="
for /f %%i in ('docker compose ps -q 2^>nul') do set "RUNNING=1"
if defined RUNNING goto ports_ok
for %%v in (APP_PORT NOTIFY_PORT JENKINS_PORT GRAFANA_PORT PROMETHEUS_PORT RABBIT_UI_PORT) do call :check_port %%v
:ports_ok
for /f "usebackq tokens=1,2 delims==" %%a in (".env") do set "%%a=%%b"

echo [4 из 5] Запускаю Jenkins
set "FILES=-f docker-compose.yml"
if exist copy-mode.txt set "FILES=-f docker-compose.yml -f compose.copy.yml"
docker compose %FILES% up -d --no-build jenkins
if errorlevel 1 (
    if exist copy-mode.txt goto up_fail
    goto copy_on
)
if exist copy-mode.txt goto copy_sources
docker compose exec -T jenkins test -f /project/Jenkinsfile
if not errorlevel 1 goto sources_ok
:copy_on
echo     Docker не видит папку проекта, включаю запасной способ: копирую код внутрь Jenkins
echo copy> copy-mode.txt
set "FILES=-f docker-compose.yml -f compose.copy.yml"
docker compose %FILES% up -d --no-build jenkins
if errorlevel 1 goto up_fail
:copy_sources
for /f %%i in ('docker compose ps -q jenkins') do docker cp . %%i:/project
echo     ВАЖНО: после каждой правки кода запускать START.cmd еще раз, потом жать "Собрать сейчас"
:sources_ok
set /a N=0
:wait_jenkins
docker compose exec -T jenkins curl -fs -o /dev/null http://127.0.0.1:8080/login >nul 2>nul
if not errorlevel 1 goto jenkins_ok
set /a N+=1
if !N! geq 100 goto jenkins_fail
timeout /t 3 /nobreak >nul
<nul set /p "=."
goto wait_jenkins
:jenkins_ok
echo.
echo     Jenkins:  http://localhost:%JENKINS_PORT%   логин admin   пароль admin
start "" "http://localhost:%JENKINS_PORT%/job/matchmaking-arena/"

echo [5 из 5] Jenkins сам начал первую сборку. Жду, пока проект запустится: 2-10 минут
set /a N=0
:wait_app
docker compose exec -T jenkins curl -fs -o /dev/null http://matchmaking:8080/info >nul 2>nul
if not errorlevel 1 goto app_ok
set /a N+=1
if !N! geq 240 goto app_fail
timeout /t 5 /nobreak >nul
<nul set /p "=."
goto wait_app
:app_ok
start "" "http://localhost:%APP_PORT%/"
start "" "http://localhost:%GRAFANA_PORT%/"
echo.
echo ================================================================
echo   ВСЕ РАБОТАЕТ
echo   Проект:   http://localhost:%APP_PORT%
echo   Jenkins:  http://localhost:%JENKINS_PORT%      admin / admin
echo   Grafana:  http://localhost:%GRAFANA_PORT%      вход не нужен
echo   RabbitMQ: http://localhost:%RABBIT_UI_PORT%     arena / arena
echo   Папка с кодом: %cd%
echo   Графики наполняются 1-2 минуты. Остановить все: STOP.cmd
echo ================================================================
goto end

:check_port
set "P="
for /f "usebackq tokens=2 delims==" %%p in (`findstr /b "%1=" .env`) do set "P=%%p"
set "OLD=!P!"
:next_port
set "BUSY="
netstat -ano | findstr "LISTENING" | findstr /c:":!P! " >nul && set "BUSY=1"
if not defined BUSY (
    rem порт может быть свободен, но зарезервирован самой Windows: пробуем его занять на мгновение
    powershell -NoProfile -Command "try{$l=New-Object Net.Sockets.TcpListener([Net.IPAddress]::Loopback,!P!);$l.Start();$l.Stop();exit 0}catch{exit 5}" >nul 2>nul
    if !errorlevel! equ 5 set "BUSY=1"
)
if not defined BUSY goto port_free
set /a P+=1
goto next_port
:port_free
if "!P!"=="!OLD!" exit /b 0
echo     Порт !OLD! занят, беру !P!
type nul > .env.new
for /f "usebackq delims=" %%l in (".env") do (
    set "LINE=%%l"
    if "!LINE!"=="%1=!OLD!" (>>.env.new echo %1=!P!) else (>>.env.new echo !LINE!)
)
move /y .env.new .env >nul
exit /b 0

:no_docker
echo.
echo ОШИБКА: Docker Desktop на этом компьютере не найден.
echo Что делать: сесть за другой компьютер или перейти к варианту VirtualBox, папка 3-virtualbox
goto end
:docker_fail
echo.
echo ОШИБКА: Docker Desktop не запустился за 5 минут.
echo Что делать: посмотреть, что пишет окно Docker Desktop, и открыть раздел ПРОБЛЕМЫ в инструкции
goto end
:no_compose
echo ОШИБКА: в этом Docker нет команды docker compose. Нужен другой компьютер
goto end
:load_fail
echo ОШИБКА: образы не загрузились. Проверить, что на диске C есть 10 ГБ свободного места
goto end
:net_fail
echo ОШИБКА: образы не скачались. Нужна флешка с папкой images
goto end
:up_fail
echo ОШИБКА: Jenkins не запустился. Текст ошибки выше, раздел ПРОБЛЕМЫ в инструкции
goto end
:jenkins_fail
echo ОШИБКА: Jenkins не ответил за 5 минут. Посмотреть журнал: docker compose logs jenkins
goto end
:app_fail
echo Проект не ответил за 20 минут. Открыть Jenkins и посмотреть, на каком этапе красный цвет
goto end
:end
echo.
pause
