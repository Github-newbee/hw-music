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
go -C ..\backend build -ldflags "-H windowsgui -X main.mygoEnvironment=development" -o ../build/hw-music-dev.exe ./cmd/hw-music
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
