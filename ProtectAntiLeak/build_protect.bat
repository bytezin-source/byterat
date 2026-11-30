@echo off
setlocal EnableDelayedExpansion

:: ─────────────────────────────────────────────────────
::  build_protect.bat
::  Builds loader + app (main) APKs and applies protection
::  through protect_apk.py on each of them.
::  Run from the ByteRat project root:
::    ProtectAntiLeak\build_protect.bat
:: ─────────────────────────────────────────────────────

set "PROJECT_ROOT=%~dp0.."
set "PROTA_DIR=%~dp0"
set "PROTECT_SCRIPT=%PROTA_DIR%protect_apk.py"
if not defined KEYSTORE set "KEYSTORE=%PROTA_DIR%debug.jks"
if not defined KEY_ALIAS set "KEY_ALIAS=androiddebug"
if not defined KEY_PASS set "KEY_PASS=123789456"
if not defined MAIN_CERT_SHA256 (
    echo [WARN] MAIN_CERT_SHA256 not set: the loader will accept any signer.
)

:: Gradle output APK directories
set "LOADER_OUT=%PROJECT_ROOT%\app\build\outputs\apk\loader\release"
set "APP_OUT=%PROJECT_ROOT%\app\build\outputs\apk\app\release"

:: Directory for the protected APKs
set "PROTECTED_DIR=%PROTA_DIR%protected"
if not exist "%PROTECTED_DIR%" mkdir "%PROTECTED_DIR%"

echo.
echo ════════════════════════════════════════════════════
echo  STEP 1 — Gradle build (loaderRelease + appRelease)
echo ════════════════════════════════════════════════════
cd /d "%PROJECT_ROOT%"
:: Random loader package (10 chars, like com.bytrat.core): set at the
:: Gradle level (-PLOADER_PKG → applicationId); main bakes it in as the broadcast
:: target for disabling the VPN (BuildConfig.LOADER_PACKAGE). No binary rename:
:: it broke components (manifest renamed, DEX classes not).
if not defined LOADER_PKG (
    set "ALPHA=abcdefghijklmnopqrstuvwxyz"
    set "L="
    for /l %%I in (1,1,8) do (
        set /a "IDX=!RANDOM! %% 26"
        for %%A in (!IDX!) do set "L=!L!!ALPHA:~%%A,1!"
    )
    set "LOADER_PKG=!L:~0,1!.!L:~1,2!.!L:~3,5!"
)
:: Fallback: if generation fails, use the default package.
if not defined LOADER_PKG set "LOADER_PKG=com.bytrat.core"
if "!LOADER_PKG!"=="" set "LOADER_PKG=com.bytrat.core"
echo [INFO] Loader package: !LOADER_PKG!
set "GRADLE_ARGS=assembleLoaderRelease assembleAppRelease --no-daemon --no-configuration-cache"
if defined SERVER_URL set "GRADLE_ARGS=!GRADLE_ARGS! -PSERVER_URL=!SERVER_URL!"
if defined APP_NAME set "GRADLE_ARGS=!GRADLE_ARGS! -PAPP_NAME=!APP_NAME!"
set "GRADLE_ARGS=!GRADLE_ARGS! -PLOADER_PKG=!LOADER_PKG!"
if defined MAIN_CERT_SHA256 set "GRADLE_ARGS=!GRADLE_ARGS! -PMAIN_CERT_SHA256=!MAIN_CERT_SHA256!"
call gradlew.bat !GRADLE_ARGS!
if errorlevel 1 (
    echo [ERROR] Gradle build failed.
    exit /b 1
)

:: ── Find the newest loader APK ──────────────────────────
set "LOADER_APK="
for /f "delims=" %%F in ('dir /b /o-d /a-d "%LOADER_OUT%\*.apk" 2^>nul') do (
    if not defined LOADER_APK set "LOADER_APK=%LOADER_OUT%\%%F"
)
if not defined LOADER_APK (
    echo [ERROR] Loader APK not found in %LOADER_OUT%
    exit /b 1
)
echo [INFO] Loader APK: %LOADER_APK%

:: ── Find the newest app (main) APK ──────────────────────
set "APP_APK="
for /f "delims=" %%F in ('dir /b /o-d /a-d "%APP_OUT%\*.apk" 2^>nul') do (
    if not defined APP_APK set "APP_APK=%APP_OUT%\%%F"
)
if not defined APP_APK (
    echo [ERROR] App APK not found in %APP_OUT%
    exit /b 1
)
echo [INFO] App APK: %APP_APK%

echo.
echo ════════════════════════════════════════════════════
echo  STEP 2 — Protect loader APK
echo ════════════════════════════════════════════════════
set "PROTECTED_LOADER=%PROTECTED_DIR%\loader.apk"
set /a RW_LOADER=%RANDOM% * 32
if defined WEIGHT_MB (
    set /a TARGET_WEIGHT=%WEIGHT_MB% * 1048576
    set "RW_LOADER=!TARGET_WEIGHT!"
    set "WEIGHT_ARGS=--max-random-weight !TARGET_WEIGHT! --target-random-weight !TARGET_WEIGHT!"
) else (
    set "WEIGHT_ARGS=--max-random-weight %RW_LOADER%"
)
python "%PROTECT_SCRIPT%" ^
    -i "%LOADER_APK%" ^
    -o "%PROTECTED_LOADER%" ^
    --keystore "%KEYSTORE%" ^
    --key-alias "%KEY_ALIAS%" ^
    --key-pass "%KEY_PASS%" ^
    --strict-key ^
    --keep-package ^
    --no-reference ^
    --dex-debug ^
    --no-zip-header-spoof ^
    !WEIGHT_ARGS!
if errorlevel 1 (
    echo [ERROR] protect_apk.py failed on loader APK.
    exit /b 1
)
echo [OK] Protected loader: %PROTECTED_LOADER%

echo.
echo ════════════════════════════════════════════════════
echo  STEP 3 — Protect app (main) APK
echo ════════════════════════════════════════════════════
set "PROTECTED_APP=%PROTECTED_DIR%\main.apk"
set /a RW_MAIN=%RANDOM% * 32
python "%PROTECT_SCRIPT%" ^
    -i "%APP_APK%" ^
    -o "%PROTECTED_APP%" ^
    --keystore "%KEYSTORE%" ^
    --key-alias "%KEY_ALIAS%" ^
    --key-pass "%KEY_PASS%" ^
    --strict-key ^
    --keep-package ^
    --no-reference ^
    --no-zip-header-spoof ^
    --max-random-weight %RW_MAIN%
if errorlevel 1 (
    echo [ERROR] protect_apk.py failed on app APK.
    exit /b 1
)
echo [OK] Protected main: %PROTECTED_APP%

echo.
echo ════════════════════════════════════════════════════
echo  DONE
echo ════════════════════════════════════════════════════
echo  loader  → %PROTECTED_LOADER%
echo  main    → %PROTECTED_APP%
echo ════════════════════════════════════════════════════
endlocal
