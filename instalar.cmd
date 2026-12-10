@echo off
chcp 65001 >nul
title PEI - Instalacion
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\instalar.ps1" %*
echo.
pause
