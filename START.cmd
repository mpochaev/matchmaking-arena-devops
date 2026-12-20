@echo off
chcp 866 >nul
setlocal EnableExtensions DisableDelayedExpansion
title Matchmaking Arena
set "CODE=1"
cd /d "%~dp0"
rem сначала программы Windows: у Git и MSYS2 есть свои find и timeout, они работают иначе
set "PATH=%SystemRoot%\System32;%SystemRoot%;%SystemRoot%\System32\WindowsPowerShell\v1.0;%PATH%"
if not exist docker-compose.yml goto not_unpacked
if not exist infra\jenkins\init.groovy goto not_unpacked
setlocal EnableDelayedExpansion
set "LOG=%TEMP%\arena_start.txt"
rem если в Windows уже есть переменные с такими именами, они важнее файла .env и всё испортят
for %%v in (COMPOSE_FILE COMPOSE_PROFILES COMPOSE_PROJECT_NAME APP_PORT NOTIFY_PORT JENKINS_PORT GRAFANA_PORT PROMETHEUS_PORT RABBIT_UI_PORT BIND_IP) do set "%%v="

rem где установлен Docker Desktop: для всех, только для текущего пользователя или в своей папке
set "DDIR="
for %%d in ("%ProgramFiles%\Docker\Docker" "%LOCALAPPDATA%\Programs\DockerDesktop") do if not defined DDIR if exist "%%~d\Docker Desktop.exe" set "DDIR=%%~d"
for /f "delims=" %%i in ('where docker 2^>nul') do if not defined DDIR for %%j in ("%%~dpi..\..") do if exist "%%~fj\Docker Desktop.exe" set "DDIR=%%~fj"
if defined DDIR set "PATH=%PATH%;!DDIR!\resources\bin"

echo.
echo Мышью внутри этого окна не щёлкать: от щелчка скрипт замирает. Если замер, нажать Enter
echo.
echo [1 из 5] Проверяю Docker
call :docker_alive && goto docker_ok
if not defined DDIR goto no_docker
echo     Docker не запущен, запускаю Docker Desktop. Если откроется окно с соглашением, нажать Accept
start "" "!DDIR!\Docker Desktop.exe"
set /a N=0
:wait_docker
timeout /t 5 /nobreak >nul
call :docker_alive && goto docker_ok
set /a N+=1
if !N! equ 48 (
    echo.
    echo     Docker долго не отвечает, перезапускаю его один раз
    taskkill /f /im "Docker Desktop.exe" >nul 2>nul
    taskkill /f /im com.docker.backend.exe >nul 2>nul
    wsl -t docker-desktop >nul 2>nul
    timeout /t 5 /nobreak >nul
    start "" "!DDIR!\Docker Desktop.exe"
)
if !N! geq 120 goto docker_fail
<nul set /p "=."
goto wait_docker

:docker_ok
if defined N echo.
set /a N=0
:check_os
set "OSTYPE="
for /f %%i in ('docker version --format "{{.Server.Os}}" 2^>nul') do set "OSTYPE=%%i"
if /i "!OSTYPE!"=="linux" goto os_ok
if !N! equ 0 if /i "!OSTYPE!"=="windows" if defined DDIR (
    echo     Docker в режиме Windows-контейнеров, переключаю на Linux
    "!DDIR!\DockerCli.exe" -SwitchLinuxEngine
)
set /a N+=1
if !N! geq 36 goto os_fail
timeout /t 5 /nobreak >nul
goto check_os
:os_ok
docker compose version >nul 2>nul
if errorlevel 1 goto no_compose
for /f "tokens=1,2" %%a in ('docker version --format "{{.Server.Version}} {{.Server.Arch}}" 2^>nul') do echo     Docker %%a работает
set "MEM="
for /f %%i in ('docker info --format "{{.MemTotal}}" 2^>nul') do set "MEM=%%i"
if defined MEM set "MEM=!MEM:~0,-6!"
if defined MEM if !MEM! lss 3500 (
    echo     ВНИМАНИЕ: памяти для Docker мало, !MEM! МБ. Закрыть лишние программы
    echo     Если будет тормозить: STOP.cmd и запустить вариант на Go, START_GO.cmd
)

echo [2 из 5] Проверяю образы
call :check_images
if not defined MISSING goto images_ok
set "GB="
for /f %%g in ('powershell -NoProfile -Command "[math]::Floor((Get-PSDrive C).Free/1GB)" 2^>nul') do set "GB=%%g"
if defined GB if !GB! lss 10 (
    echo     ВНИМАНИЕ: на диске C свободно !GB! ГБ, нужно 10. Если диск заполнится, Docker сломается
    echo     Освободить место, например очистить Корзину, и нажать любую клавишу
    pause >nul
)
set "TAR="
if defined IMAGES_DIR if exist "!IMAGES_DIR!\arena-java.tar" set "TAR=!IMAGES_DIR!\arena-java.tar"
for %%d in (images ..\images) do if not defined TAR if exist "%%d\arena-java.tar" set "TAR=%%d\arena-java.tar"
if not defined TAR (
    echo     Файла arena-java.tar рядом нет
    goto from_internet
)
echo     Загружаю образы из файла !TAR!
echo     Это займёт от 2 до 10 минут, окно не закрывать, флешку не вынимать
docker load -i "!TAR!"
call :check_images
if not defined MISSING goto images_ok
echo     Файл с образами не загрузился: он скопирован не полностью или на диске нет места

:from_internet
echo     Скачиваю образы из интернета: 5-30 минут
rem сначала Docker Hub, потом два его зеркала
if not defined MIRRORS set "MIRRORS=docker.io mirror.gcr.io dockerhub.timeweb.cloud"
for %%m in (%MIRRORS%) do (
    call :check_images
    if defined MISSING (
        echo     Беру образы с %%m
        set "MIRROR=%%m"
        docker compose -f compose.base.yml build && docker compose build jenkins
    )
)
call :check_images
if defined MISSING goto net_fail

:images_ok
echo     Образы на месте, флешка больше не нужна

echo [3 из 5] Проверяю порты
rem если запущен другой вариант проекта, убрать его: имена и порты у вариантов общие
set "OTHER="
set "MINE="
for %%s in (jenkins matchmaking) do for /f %%i in ('docker ps -aq --filter "label=com.docker.compose.project=arena" --filter "label=com.docker.compose.service=%%s"') do set "OTHER=1"
for /f %%i in ('docker ps -aq --filter "label=com.docker.compose.project.working_dir=%cd%"') do set "MINE=1"
if defined OTHER if not defined MINE (
    echo     Останавливаю другой вариант проекта
    docker compose --profile ci down -v --remove-orphans >nul 2>nul
)
set "RUNNING="
for /f %%i in ('docker compose ps -q 2^>nul') do set "RUNNING=1"
if defined RUNNING (call :read_env) else (call :all_ports)

echo [4 из 5] Запускаю Jenkins
:start_jenkins
set "FILES=-f docker-compose.yml"
if exist copy-mode.txt set "FILES=-f docker-compose.yml -f compose.copy.yml"
docker compose %FILES% up -d --no-build jenkins 2>"%LOG%"
if not errorlevel 1 goto jenkins_started
call :show_log
if defined UP_RETRY goto second_fail
set "UP_RETRY=1"
echo     С первого раза не вышло. Убираю остатки прошлого запуска, заново проверяю порты и повторяю
call :is_port_error && set "SKIP=!JENKINS_PORT!"
docker compose --profile ci down --remove-orphans >nul 2>nul
call :all_ports
goto start_jenkins
:second_fail
call :is_mount_error || goto up_fail
if exist copy-mode.txt goto up_fail
goto copy_on

:jenkins_started
set /a N=0
:wait_container
docker compose exec -T jenkins true >nul 2>nul
if not errorlevel 1 goto container_ok
set /a N+=1
if !N! geq 15 goto jenkins_fail
timeout /t 2 /nobreak >nul
goto wait_container
:container_ok
if exist copy-mode.txt goto copy_sources
docker compose exec -T jenkins test -f /project/Jenkinsfile
if not errorlevel 1 goto sources_ok
:copy_on
echo     Docker не видит папку проекта, включаю запасной способ: копирую код внутрь Jenkins
echo copy> copy-mode.txt
goto start_jenkins
:copy_sources
for /f %%i in ('docker compose ps -q jenkins') do docker cp . %%i:/project
echo     ВАЖНО: после каждой правки кода запускать START.cmd ещё раз, потом жать "Собрать сейчас"
:sources_ok
set /a N=0
:wait_jenkins
docker compose exec -T jenkins curl -fs -m 5 --noproxy "*" -o /dev/null http://127.0.0.1:8080/login >nul 2>nul
if not errorlevel 1 goto jenkins_ok
set /a N+=1
if !N! geq 200 goto jenkins_fail
timeout /t 3 /nobreak >nul
<nul set /p "=."
goto wait_jenkins
:jenkins_ok
echo.
echo     Jenkins:  http://localhost:!JENKINS_PORT!   логин admin   пароль admin
if not defined OPENED start "" "http://localhost:!JENKINS_PORT!/job/matchmaking-arena/"
set "OPENED=1"

echo [5 из 5] Jenkins сам начал первую сборку. Жду, пока проект запустится: 2-10 минут
set /a N=0
set /a BAD=0
:wait_app
if defined RESCUED (
    docker compose exec -T matchmaking wget -q -T 5 -O /dev/null http://127.0.0.1:8080/info >nul 2>nul
    if not errorlevel 1 goto app_ok
    goto wait_more
)
docker compose exec -T jenkins curl -fs -m 5 --noproxy "*" -o /dev/null http://matchmaking:8080/info -o /dev/null http://grafana:3000/api/health >nul 2>nul
if not errorlevel 1 goto app_ok
docker compose exec -T jenkins curl -gfs -m 5 -u admin:admin "http://127.0.0.1:8080/job/matchmaking-arena/lastBuild/api/json?tree=result" 2>nul | findstr "FAILURE ABORTED" >nul
if errorlevel 1 (set /a BAD=0) else (set /a BAD+=1)
if !BAD! geq 6 goto build_failed
:wait_more
set /a N+=1
if !N! geq 240 goto app_fail
timeout /t 5 /nobreak >nul
<nul set /p "=."
goto wait_app

:build_failed
echo.
docker compose exec -T jenkins curl -gfs -u admin:admin http://127.0.0.1:8080/job/matchmaking-arena/lastBuild/consoleText >"%LOG%" 2>nul
call :is_code_error && goto code_fail
if defined BUILD_RETRY goto rescue
set "BUILD_RETRY=1"
call :explain
call :is_port_error && goto ports_again
echo     Сборка в Jenkins не прошла, повторяю
docker compose restart jenkins
goto sources_ok
:ports_again
echo     Подбираю свободные порты и запускаю заново
docker compose --profile ci down --remove-orphans >nul 2>nul
call :all_ports
set "OPENED="
goto start_jenkins
:rescue
echo.
echo     Через Jenkins не вышло. Запускаю проект без него:  docker compose up -d --build
set "RESCUED=1"
docker compose up -d --build 2>"%LOG%"
if errorlevel 1 call :show_log
docker compose ps -q matchmaking 2>nul | findstr /r "[0-9a-f]" >nul
if errorlevel 1 goto app_fail
set /a N=0
goto wait_app

:app_ok
rem изнутри всё отвечает, теперь проверка снаружи: не мешает ли Windows, VPN или прокси.
rem Docker открывает порт в Windows не сразу, поэтому несколько попыток
set /a K=0
:check_local
curl.exe -fs -m 10 --noproxy "*" -o nul http://localhost:!APP_PORT!/info >nul 2>nul
if not errorlevel 1 goto local_ok
if errorlevel 9009 goto local_ok
set /a K+=1
if !K! geq 6 goto local_bad
timeout /t 5 /nobreak >nul
goto check_local
:local_bad
set "NOLOCAL=1"
:local_ok
start "" "http://localhost:!APP_PORT!/"
start "" "http://localhost:!GRAFANA_PORT!/"
echo.
echo ================================================================
echo   ВСЁ РАБОТАЕТ
echo   Проект:   http://localhost:!APP_PORT!
echo   Jenkins:  http://localhost:!JENKINS_PORT!      admin / admin
echo   Grafana:  http://localhost:!GRAFANA_PORT!      вход не нужен
echo   RabbitMQ: http://localhost:!RABBIT_UI_PORT!     arena / arena
echo   Папка с кодом: %cd%
echo   Графики наполняются 1-2 минуты. Остановить всё: STOP.cmd
echo ================================================================
if defined RESCUED (
    echo   ВНИМАНИЕ: проект запущен без Jenkins. Чтобы попробовать с ним ещё раз: STOP.cmd, потом START.cmd
)
if defined NOLOCAL (
    echo   ВНИМАНИЕ: проект работает, но Windows не пускает к нему по имени localhost
    echo   Открыть http://127.0.0.1:!APP_PORT!  Если не помогло, выключить VPN и прокси
)
set "CODE=0"
goto end

rem ================= вспомогательные части =================

:docker_alive
rem зависший Docker не отвечает вообще, поэтому спрашиваем в фоне и ждём ответа не дольше 20 секунд
set "ALIVE=%TEMP%\arena_alive_!RANDOM!.txt"
start "" /b cmd /c "docker ps >nul 2>nul && (echo ok>"!ALIVE!") || (echo bad>"!ALIVE!")"
for /l %%k in (1,1,20) do if not exist "!ALIVE!" timeout /t 1 /nobreak >nul
findstr /c:"ok" "!ALIVE!" >nul 2>nul
set "RES=!errorlevel!"
del "!ALIVE!" >nul 2>nul
exit /b !RES!

:check_images
set "MISSING="
for %%i in (localhost/arena-java-build:1 localhost/arena-java-run:1 arena-jenkins localhost/arena-alpine:1 localhost/arena-grafana:1 localhost/arena-tempo:1 localhost/arena-prometheus:1 rabbitmq:4.3.6-management-alpine) do (
    docker image inspect %%i >nul 2>nul
    if errorlevel 1 set "MISSING=1"
)
exit /b 0

:read_env
for /f "usebackq tokens=1,2 delims==" %%a in (".env") do set "%%a=%%b"
exit /b 0

:all_ports
for %%v in (APP_PORT NOTIFY_PORT JENKINS_PORT GRAFANA_PORT PROMETHEUS_PORT RABBIT_UI_PORT) do call :check_port %%v
call :read_env
exit /b 0

:check_port
set "P="
for /f "usebackq tokens=2 delims==" %%p in (`findstr /b "%1=" .env`) do set "P=%%p"
if not defined P exit /b 0
set "OLD=!P!"
:next_port
set "BUSY="
if "!P!"=="!SKIP!" set "BUSY=1"
netstat -ano | findstr /r /c:":!P! .*:0 " >nul && set "BUSY=1"
rem этот номер уже записан за другим нашим сервисом
for /f "usebackq tokens=1,2 delims==" %%a in (".env") do if not "%%a"=="%1" if "%%b"=="!P!" set "BUSY=1"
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

:show_log
chcp 65001 >nul & type "%LOG%" & chcp 866 >nul
exit /b 0

:is_port_error
findstr /i /c:"port is already allocated" /c:"ports are not available" /c:"address already in use" "%LOG%" >nul
exit /b %errorlevel%

:is_mount_error
findstr /i /c:"mount" /c:"file sharing" /c:"drive" "%LOG%" >nul
exit /b %errorlevel%

:is_code_error
rem сборка образа остановилась на команде из Dockerfile, и дело не в памяти (код 137)
findstr /c:"exit code: 137" "%LOG%" >nul && exit /b 1
findstr /c:"failed to solve: process" "%LOG%" >nul
exit /b %errorlevel%

:explain
call :is_port_error && echo     Причина: порт занят другой программой или контейнером
findstr /i /c:"address pools" /c:"non-overlapping" "%LOG%" >nul && echo     Причина: в Docker слишком много сетей. Выполнить:  docker network prune  и запустить START.cmd ещё раз
findstr /i /c:"no space left" /c:"read-only file system" "%LOG%" >nul && echo     Причина: кончилось место. Освободить диск C, перезапустить Docker Desktop и START.cmd
findstr /i /c:"is already in use by container" "%LOG%" >nul && echo     Причина: имя контейнера занято. Удалить контейнер из текста выше:  docker rm -f имя
findstr /i /c:"exit code: 137" /c:"cannot allocate memory" "%LOG%" >nul && echo     Причина: не хватило памяти. Закрыть лишние программы. Если будет тормозить: STOP.cmd и запустить вариант на Go, START_GO.cmd
findstr /i /c:"unhealthy" /c:"timeout waiting" "%LOG%" >nul && echo     Причина: сервис не успел запуститься, компьютер медленный
exit /b 0

rem ================= что пошло не так =================

:not_unpacked
echo.
echo ОШИБКА: рядом с этим файлом нет остальных файлов проекта.
echo Если это архив с GitHub: правой кнопкой по архиву, "Извлечь все", и запустить START.cmd уже из папки
goto end
:no_docker
echo.
echo ОШИБКА: Docker Desktop на этом компьютере не найден.
echo Если он есть в меню "Пуск", запустить его самому, дождаться Engine running и снова запустить этот файл
echo Если нет: сесть за другой компьютер
goto end
:docker_fail
echo.
echo ОШИБКА: Docker Desktop не запустился даже после перезапуска. Ответ Docker:
start "" /b docker ps
timeout /t 10 /nobreak >nul
echo.
echo Что делать по порядку:
echo   1. Открыть окно Docker Desktop и прочитать, что там написано. Соглашение: Accept, вход: Skip
echo   2. Значок кита у часов, правая кнопка, Restart, подождать Engine running
echo   3. Пишет про WSL: открыть PowerShell и выполнить  wsl --update
echo   4. Пишет про docker-users или Access denied: нет прав, нужен другой компьютер
echo   5. Перезагрузить компьютер
echo Потом запустить этот файл ещё раз
goto end
:os_fail
echo.
echo ОШИБКА: Docker остался в режиме Windows-контейнеров.
echo Значок кита у часов, правая кнопка, Switch to Linux containers. Потом запустить этот файл ещё раз
goto end
:no_compose
echo.
echo ОШИБКА: в этом Docker нет команды docker compose, он слишком старый. Нужен другой компьютер
goto end
:net_fail
echo.
echo ОШИБКА: образы не скачались ни с Docker Hub, ни с двух зеркал.
echo Нужна флешка с папкой images или другой интернет, например раздать с телефона
set "CODE=3"
goto end
:up_fail
echo.
echo     Jenkins не запустился. Текст ошибки выше
if exist copy-mode.txt del copy-mode.txt
call :explain
goto rescue
:jenkins_fail
echo.
echo     Jenkins не ответил. Последние строки его журнала:
docker compose logs --tail 15 jenkins
goto rescue
:code_fail
echo ОШИБКА: код не компилируется или не прошёл тест. Строки с ошибкой:
echo.
chcp 65001 >nul & docker compose exec -T jenkins sh -c "curl -gfs -u admin:admin http://127.0.0.1:8080/job/matchmaking-arena/lastBuild/consoleText | grep -E 'ERROR\]|FAIL|\.go:[0-9]' | head -8" & chcp 866 >nul
echo.
echo Вернуть последнюю правку, сохранить файл и нажать в Jenkins "Собрать сейчас"
goto end
:app_fail
echo.
echo Проект не ответил. Состояние контейнеров:
docker compose ps -a
call :explain
set "CODE=3"
echo Запустить этот файл ещё раз. Не помогло: значок кита у часов, Restart, и снова этот файл
echo Если компьютер слабый: STOP.cmd, потом запустить вариант на Go, START_GO.cmd
goto end
:end
echo.
if not defined NO_PAUSE pause
exit /b %CODE%
