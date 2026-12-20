@echo off
chcp 866 >nul
setlocal EnableExtensions
cd /d "%~dp0"
rem сначала программы Windows: у Git и MSYS2 есть свои find и timeout, они работают иначе
set "PATH=%SystemRoot%\System32;%SystemRoot%;%SystemRoot%\System32\WindowsPowerShell\v1.0;%PATH%"
for %%d in ("%ProgramFiles%\Docker\Docker" "%LOCALAPPDATA%\Programs\DockerDesktop") do if exist "%%~d\resources\bin\docker.exe" set "PATH=%PATH%;%%~d\resources\bin"
echo Останавливаю проект вместе с Jenkins и историей сборок. Код и образы остаются на месте
docker compose --profile ci down -v --remove-orphans
if exist copy-mode.txt del copy-mode.txt
echo Готово. Запустить заново: START.cmd
if not defined NO_PAUSE pause
