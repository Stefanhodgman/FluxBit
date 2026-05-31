@echo off
echo Building FluxBit...

REM Generate version info resource (icon + manifest + version)
echo Generating version resource...
goversioninfo -o rsrc.syso
if %errorlevel% neq 0 (
    echo WARNING: goversioninfo not found, using existing rsrc.syso
)

REM Build the main GUI executable
echo Building fluxbit.exe (GUI)...
set CGO_ENABLED=0
go build -ldflags="-H windowsgui" -o fluxbit.exe
if %errorlevel% neq 0 (
    echo ERROR: Failed to build fluxbit.exe
    exit /b 1
)
echo fluxbit.exe built successfully.

REM Build the CLI/TUI executable
echo Building fluxbit-cli.exe (Terminal Mode)...
pushd cli
go build -o ..\fluxbit-cli.exe
if %errorlevel% neq 0 (
    echo WARNING: Failed to build fluxbit-cli.exe
    popd
) else (
    popd
    echo fluxbit-cli.exe built successfully.
)

REM Build the MSI installer
echo Building FluxBit.msi...
wix build installer/Package.wxs -loc installer/CustomStrings.wxl -ext WixToolset.UI.wixext -ext WixToolset.Util.wixext -o FluxBit.msi
if %errorlevel% neq 0 (
    echo ERROR: Failed to build MSI
    exit /b 1
)

echo.
echo Build complete!
echo   - fluxbit.exe     (GUI version)
echo   - fluxbit-cli.exe (Terminal Mode)
echo   - FluxBit.msi     (Installer)
