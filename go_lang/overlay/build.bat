@echo off
rem RocoWallhack Go build script: outputs roco-nature-viewer-go.exe
rem rsrc.syso (icon resource) is picked up by go build automatically
setlocal
cd /d "%~dp0"

set "ROOT=%~dp0..\.."
if exist "%ROOT%\go_sdk\go\bin\go.exe" (
    set "PATH=%ROOT%\go_sdk\go\bin;%PATH%"
    set "GOPATH=%ROOT%\go_path"
    set "GOMODCACHE=%ROOT%\go_path\pkg\mod"
    set "GOCACHE=%ROOT%\go_cache"
    set "GOPROXY=https://goproxy.cn,direct"
    set "GOSUMDB=off"
)

where go >nul 2>nul
if errorlevel 1 (
    echo [ERROR] Go toolchain not found (Go 1.21+ or bundled go_sdk required)
    exit /b 1
)

go build -trimpath -ldflags "-s -w -H windowsgui" -o roco-nature-viewer-go.exe .
if errorlevel 1 (
    echo [ERROR] build failed
    exit /b 1
)
echo Build done: roco-nature-viewer-go.exe
