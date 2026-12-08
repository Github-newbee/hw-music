@echo off
setlocal
pushd "%~dp0frontend" || exit /b 1

if not exist "node_modules\vite\package.json" (
    call pnpm install --frozen-lockfile
    if errorlevel 1 goto failed
)

if not exist "..\backend\internal\webassets\dist\index.html" (
    call pnpm run build
    if errorlevel 1 goto failed
)

set "GOTOOLCHAIN=auto"
set "MYGO_LDFLAGS=%MYGO_LDFLAGS% -X main.mygoEnvironment=development"
set "MYGO_UPDATER_PUBLIC_KEY="
set "MYGO_UPDATER_PRIVATE_KEY="
go -C ..\backend tool mygo build -platform windows/amd64 -debug -skip-build-command -skip-installer -o ../build/dev
if errorlevel 1 goto failed
move /y "..\build\dev\windows-amd64\HW Music.exe" "..\build\hw-music-dev.exe" >nul
if errorlevel 1 goto failed

node scripts\dev-desktop.mjs
if errorlevel 1 goto failed
popd
exit /b 0

:failed
echo Desktop development startup failed. See the error above.
popd
pause
exit /b 1
