@echo off
rem Needs Go 1.20.x (the last release that runs on Windows Server 2012)
set CGO_ENABLED=0
go build -trimpath -ldflags="-s -w" -o gopanel.exe .
