@echo off
REM proxybox stop script (Windows)

taskkill /f /im "proxybox*.exe" >nul 2>&1
if %errorlevel%==0 (
  echo proxybox stopped.
) else (
  echo proxybox is not running.
)
