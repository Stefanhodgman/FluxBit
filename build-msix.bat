@echo off
echo Building FluxCap MSIX Package (Microsoft Store version)...

set MAKEAPPX="C:\Program Files (x86)\Windows Kits\10\bin\10.0.22621.0\x64\makeappx.exe"
set MSIX_DIR=msix
set OUTPUT=FluxCap.msix

REM Generate version info resource (icon + manifest + version)
echo Generating version resource...
goversioninfo -o rsrc.syso
if %errorlevel% neq 0 (
    echo WARNING: goversioninfo not found, using existing rsrc.syso
)

REM Build a Store-specific exe with -tags store (disables Npcap download functionality)
echo Building fluxcap.exe for Microsoft Store (with -tags store)...
set CGO_ENABLED=0
go build -tags store -ldflags="-H windowsgui" -o %MSIX_DIR%\fluxcap.exe
if %errorlevel% neq 0 (
    echo ERROR: Failed to build fluxcap.exe for Store
    exit /b 1
)
echo Store version built successfully (Npcap download disabled).

REM Create the MSIX package
echo Creating MSIX package...
%MAKEAPPX% pack /d %MSIX_DIR% /p %OUTPUT% /o

if %errorlevel% neq 0 (
    echo ERROR: Failed to create MSIX package
    exit /b 1
)

echo.
echo MSIX package created: %OUTPUT%
echo.
echo NOTE: This MSIX is unsigned. Sign it with your own certificate before distributing,
echo   and update the Publisher identity in msix\AppxManifest.xml to match that certificate.
