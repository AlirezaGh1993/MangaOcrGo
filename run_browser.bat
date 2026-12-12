@echo off
chcp 65001 >nul
cd /d "%~dp0"
title Manga Browser (Portable Chromium)

if not exist "browser\chrome.exe" (
    echo [INFO] مرورگر پرتابل یافت نشد؛ در حال دانلود و نصب...
    powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0setup_browser.ps1"
    if errorlevel 1 (
        echo [ERROR] نصب مرورگر ناموفق بود.
        pause
        exit /b 1
    )
)

if exist "manga-browser.exe" (
    start "" "manga-browser.exe"
    exit /b 0
)

where go >nul 2>nul
if %errorlevel% equ 0 (
    echo [INFO] ساخت manga-browser.exe ...
    go build -o manga-browser.exe ./cmd/browser
    if errorlevel 1 (
        echo [ERROR] ساخت لانچر ناموفق بود.
        pause
        exit /b 1
    )
    start "" "manga-browser.exe"
) else (
    echo [ERROR] Go نصب نیست و manga-browser.exe هم ساخته نشده است.
    pause
    exit /b 1
)