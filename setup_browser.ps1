# دانلود/تأیید/استخراج ungoogled-chromium پرتابل داخل پوشهٔ browser/
$ErrorActionPreference = "Stop"

$ver   = "158.0.8127.36-1.1"
$asset = "ungoogled-chromium_${ver}_windows_x64.zip"
$url   = "https://github.com/ungoogled-software/ungoogled-chromium-windows/releases/download/$ver/$asset"
$sha   = "bc78b9590881f8ca99aca29288d1b347ffdd689ca8a57384bb0bc113ef687b6b"

$root    = Split-Path -Parent $MyInvocation.MyCommand.Path
$browser = Join-Path $root "browser"
$zip     = Join-Path $env:TEMP $asset

New-Item -ItemType Directory -Force -Path $browser | Out-Null

Write-Host "[1/4] دانلود $url ..."
Invoke-WebRequest -Uri $url -OutFile $zip -UseBasicParsing

Write-Host "[2/4] بررسی SHA256 ..."
$hash = (Get-FileHash -Algorithm SHA256 $zip).Hash.ToLower()
if ($hash -ne $sha) {
    Remove-Item $zip -Force
    throw "SHA256 نامعتبر است: $hash"
}

Write-Host "[3/4] استخراج به $browser ..."
Expand-Archive -Path $zip -DestinationPath $browser -Force
Remove-Item $zip -Force

# اگر chrome.exe داخل یک زیرپوشه بود، محتوا را به ریشهٔ browser/ منتقل کن
if (-not (Test-Path (Join-Path $browser "chrome.exe"))) {
    $sub = Get-ChildItem $browser -Directory |
           Where-Object { Test-Path (Join-Path $_.FullName "chrome.exe") } |
           Select-Object -First 1
    if ($sub) {
        Get-ChildItem $sub.FullName -Force | Move-Item -Destination $browser -Force
        Remove-Item $sub.FullName -Recurse -Force
    }
}

Write-Host "[4/4] حذف بخش‌های اختیاری برای کاهش حجم ..."
$removeDirs = @("WidevineCdm", "MEIPreload", "PrivacySandboxAttestationsPreloaded", "hyphen-data")
foreach ($d in $removeDirs) {
    $p = Join-Path $browser $d
    if (Test-Path $p) { Remove-Item $p -Recurse -Force }
}
$removeFiles = @("chrome_proxy.exe", "chrome_pwa_launcher.exe", "notification_helper.exe", "elevation_service.exe")
foreach ($f in $removeFiles) {
    $p = Join-Path $browser $f
    if (Test-Path $p) { Remove-Item $p -Force }
}
# فقط localeهای انگلیسی و فارسی نگه داشته شوند
$loc = Join-Path $browser "locales"
if (Test-Path $loc) {
    Get-ChildItem $loc -Filter *.pak |
        Where-Object { $_.Name -notin @("en-US.pak", "fa.pak") } |
        Remove-Item -Force
}

Set-Content -Path (Join-Path $browser "version.txt") -Value $ver
Write-Host "تمام. مرورگر پرتابل در $browser آماده است."