@echo off
chcp 866 >nul
cd /d "%~dp0"
set "PATH=%PATH%;%ProgramFiles%\Docker\Docker\resources\bin"
echo Останавливаю проект вместе с Jenkins и историей сборок. Код и образы остаются на месте
docker compose --profile ci down -v --remove-orphans
if exist copy-mode.txt del copy-mode.txt
echo Готово. Запустить заново: START.cmd
pause
