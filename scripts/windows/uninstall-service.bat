@echo off
REM Remove the proxybox scheduled task (run as Administrator).

schtasks /delete /tn "proxybox" /f
echo Task "proxybox" removed.
