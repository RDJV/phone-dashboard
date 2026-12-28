@echo off
title Telefoon-dashboard
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0telefoon-dashboard.ps1" %*
pause
