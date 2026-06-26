# Install-Npcap.ps1
# Downloads and launches the latest Npcap installer from the official Npcap website (https://npcap.com)
#
# Npcap is the Windows packet capture library developed by the Nmap Project.
# This script automatically detects the latest version and downloads from npcap.com/dist/
#
# Note: The free version of Npcap does not support silent/unattended installation.
#       A GUI installer will be launched requiring user interaction.

$ErrorActionPreference = "Stop"
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$TempDir = [System.IO.Path]::GetTempPath()

# Show message box to notify user
Add-Type -AssemblyName System.Windows.Forms
[System.Windows.Forms.MessageBox]::Show(
    "Npcap will now be downloaded from npcap.com and launched.`n`nA PowerShell window will show download progress, then the Npcap installer will open.`n`nPlease complete the Npcap installation wizard when it appears.",
    "FluxCap - Installing Npcap",
    [System.Windows.Forms.MessageBoxButtons]::OK,
    [System.Windows.Forms.MessageBoxIcon]::Information
) | Out-Null

Write-Host "Npcap Installer Script" -ForegroundColor Cyan
Write-Host "======================" -ForegroundColor Cyan
Write-Host ""

try {
    # Fetch the Npcap homepage to find the latest version
    Write-Host "Checking for latest Npcap version..." -ForegroundColor Green

    $webClient = New-Object System.Net.WebClient
    $webClient.Headers.Add("User-Agent", "FluxCap Npcap Installer")

    try {
        $html = $webClient.DownloadString("https://npcap.com/")
    }
    catch {
        throw "Failed to fetch npcap.com: $($_.Exception.Message)"
    }

    # Parse the latest version from the download link (e.g., npcap-1.85.exe)
    if ($html -match 'href="[^"]*npcap-(\d+\.\d+)\.exe"') {
        $NpcapVersion = $matches[1]
    }
    elseif ($html -match 'npcap-(\d+\.\d+)\.exe') {
        $NpcapVersion = $matches[1]
    }
    else {
        throw "Could not detect latest Npcap version from npcap.com"
    }

    $NpcapUrl = "https://npcap.com/dist/npcap-$NpcapVersion.exe"
    $InstallerPath = Join-Path $TempDir "npcap-$NpcapVersion-installer.exe"

    Write-Host "Latest version: $NpcapVersion" -ForegroundColor Cyan
    Write-Host "Download URL: $NpcapUrl" -ForegroundColor Gray
    Write-Host ""

    # Clean up any previous download attempt
    if (Test-Path $InstallerPath) {
        Write-Host "Removing previous download..." -ForegroundColor Yellow
        Remove-Item -Path $InstallerPath -Force -ErrorAction SilentlyContinue
    }

    # Download the installer
    Write-Host "Downloading Npcap $NpcapVersion..." -ForegroundColor Green

    try {
        $webClient.DownloadFile($NpcapUrl, $InstallerPath)
    }
    catch [System.Net.WebException] {
        $statusCode = $_.Exception.Response.StatusCode
        throw "Download failed with HTTP status: $statusCode"
    }
    finally {
        $webClient.Dispose()
    }

    # Verify the download exists
    if (-not (Test-Path $InstallerPath)) {
        throw "Download failed: installer file was not created"
    }

    # Verify file size (Npcap installer is typically 1-2MB)
    $size = (Get-Item $InstallerPath).Length
    $sizeKB = [math]::Round($size / 1024, 2)
    Write-Host "Downloaded: $sizeKB KB" -ForegroundColor Green

    if ($size -lt 500000) {
        throw "Download appears incomplete: only $sizeKB KB (expected 500+ KB)"
    }

    # Launch the installer with GUI (silent install not available in free version)
    # Npcap installer will prompt for admin elevation itself
    Write-Host ""
    Write-Host "Launching Npcap installer..." -ForegroundColor Green
    Write-Host "Please accept the UAC prompt and complete the installation wizard." -ForegroundColor Yellow
    Write-Host ""

    $process = Start-Process -FilePath $InstallerPath -Wait -PassThru

    if ($process.ExitCode -eq 0) {
        Write-Host "Npcap installation completed successfully!" -ForegroundColor Green
    }
    else {
        Write-Host "Installer exited with code: $($process.ExitCode)" -ForegroundColor Yellow
    }

    # Cleanup
    Write-Host "Cleaning up..." -ForegroundColor Gray
    Remove-Item -Path $InstallerPath -Force -ErrorAction SilentlyContinue

    exit 0
}
catch {
    Write-Host ""
    Write-Host "ERROR: $($_.Exception.Message)" -ForegroundColor Red
    Write-Host ""
    Write-Host "Opening Npcap download page in browser..." -ForegroundColor Yellow

    # Fallback: open download page for manual download
    Start-Process "https://npcap.com/#download"

    # Clean up partial download
    if (Test-Path $InstallerPath) {
        Remove-Item -Path $InstallerPath -Force -ErrorAction SilentlyContinue
    }

    exit 1
}
