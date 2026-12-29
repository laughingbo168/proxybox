@echo off
REM Install proxybox as a scheduled task (run as Administrator).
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

schtasks /create /tn "proxybox" /tr "\"%BIN%\" -listen %LISTEN% -udp-port-range %UDP_RANGE% -user %USER% -pass %PASS%" /sc onstart /ru SYSTEM /rl highest /f

echo Task "proxybox" installed. It will auto-start on boot.
