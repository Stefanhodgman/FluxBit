@echo off
echo Building FluxCap...

REM Generate version info resource (icon + manifest + version)
echo Generating version resource...
goversioninfo -o rsrc.syso
if %errorlevel% neq 0 (
    echo WARNING: goversioninfo not found, using existing rsrc.syso
)

REM Build the main GUI executable
echo Building fluxcap.exe (GUI)...
set CGO_ENABLED=0
go build -ldflags="-H windowsgui" -o fluxcap.exe
if %errorlevel% neq 0 (
    echo ERROR: Failed to build fluxcap.exe
    exit /b 1
)
echo fluxcap.exe built successfully.

REM Build the CLI/TUI executable
echo Building fluxcap-cli.exe (Terminal Mode)...
pushd cli
go build -o ..\fluxcap-cli.exe
if %errorlevel% neq 0 (
    echo WARNING: Failed to build fluxcap-cli.exe
    popd
) else (
    popd
    echo fluxcap-cli.exe built successfully.
)

REM Build the MSI installer
echo Building FluxCap.msi...
wix build installer/Package.wxs -loc installer/CustomStrings.wxl -ext WixToolset.UI.wixext -ext WixToolset.Util.wixext -o FluxCap.msi
if %errorlevel% neq 0 (
    echo ERROR: Failed to build MSI
    exit /b 1
)

echo.
echo Build complete!
echo   - fluxcap.exe     (GUI version)
echo   - fluxcap-cli.exe (Terminal Mode)
echo   - FluxCap.msi     (Installer)
