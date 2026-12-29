@echo off
setlocal
REM proxybox start script (Windows) — run in background (hidden window, detached).
REM Use stop.bat to stop it.
REM Place this script in the same directory as proxybox.exe.

set "BIN=%~dp0proxybox.exe"
if not exist "%BIN%" for %%f in ("%~dp0proxybox*.exe") do set "BIN=%%~f"
set "LISTEN=0.0.0.0:8888"
set "UDP_RANGE=20000:21000"
set "USER=myuser"
set "PASS=mypass"

if not exist "%BIN%" (
  echo Binary not found: proxybox.exe / proxybox-*.exe in %~dp0
  exit /b 1
)

set "ARGS=-listen %LISTEN%"
if not "%UDP_RANGE%"=="" set "ARGS=%ARGS% -udp-port-range %UDP_RANGE%"
if not "%USER%"=="" if not "%PASS%"=="" set "ARGS=%ARGS% -user %USER% -pass %PASS%"

powershell -NoProfile -Command "Start-Process -FilePath \"%BIN%\" -ArgumentList '%ARGS%' -WindowStyle Hidden"

if %errorlevel%==0 (
  echo proxybox started in background. Use stop.bat to stop it.
) else (
  echo Failed to start proxybox.
  exit /b 1
)
