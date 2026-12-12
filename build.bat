@echo off
chcp 65001 >nul
cd /d "%~dp0"
echo Building mangaserver.exe ...
go build -o mangaserver.exe .
if %errorlevel% neq 0 (
    echo Build FAILED
    pause
    exit /b 1
)
echo Building manga-browser.exe (Portable Chromium launcher) ...
go build -o manga-browser.exe ./cmd/browser
if %errorlevel% neq 0 (
    echo Browser launcher build FAILED
    pause
    exit /b 1
)
echo.
echo DONE:
echo   mangaserver.exe
echo   manga-browser.exe
echo   run_browser.bat
pause