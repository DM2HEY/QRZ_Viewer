@echo off
cd /d "%~dp0"
go build -trimpath -ldflags "-H windowsgui" -o QRZViewer.exe .
pause
