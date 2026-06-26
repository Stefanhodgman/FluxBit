#!/bin/bash
# Build script for FluxCap CLI (Linux/macOS/Termux)

set -e

# Get the directory where this script is located
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

echo "Building FluxCap CLI..."

cd "$SCRIPT_DIR/cli"

# Build for current platform
echo "Building for current platform..."
go build -o ../fluxcap-cli .

echo ""
echo "Build complete!"
echo "  - fluxcap-cli (CLI/TUI version)"
echo ""
echo "Run with: ./fluxcap-cli"

# Optional: Build for multiple platforms
if [ "$1" == "--all" ]; then
    echo ""
    echo "Building for multiple platforms..."

    # Linux AMD64
    echo "  Building linux-amd64..."
    GOOS=linux GOARCH=amd64 go build -o ../fluxcap-cli-linux-amd64 .

    # Linux ARM64
    echo "  Building linux-arm64..."
    GOOS=linux GOARCH=arm64 go build -o ../fluxcap-cli-linux-arm64 .

    # macOS AMD64
    echo "  Building darwin-amd64..."
    GOOS=darwin GOARCH=amd64 go build -o ../fluxcap-cli-darwin-amd64 .

    # macOS ARM64 (Apple Silicon)
    echo "  Building darwin-arm64..."
    GOOS=darwin GOARCH=arm64 go build -o ../fluxcap-cli-darwin-arm64 .

    # Windows (console app, not GUI)
    echo "  Building windows-amd64..."
    GOOS=windows GOARCH=amd64 go build -o ../fluxcap-cli-windows-amd64.exe .

    echo ""
    echo "Multi-platform build complete!"
fi
