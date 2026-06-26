# FluxCap

A minimal network speed monitor with both Windows GUI and cross-platform CLI versions.

🌐 **[stefanhodgman.github.io/FluxCap](https://stefanhodgman.github.io/FluxCap/)** — screenshots and live demos.

![Windows](https://img.shields.io/badge/Windows-10%2F11-blue)
![Linux](https://img.shields.io/badge/Linux-Supported-green)
![macOS](https://img.shields.io/badge/macOS-Supported-lightgrey)
![Go](https://img.shields.io/badge/Go-1.21+-00ADD8)
![License](https://img.shields.io/badge/License-MIT-green)

> **Project status (May 2026):** FluxCap is a personal / portfolio project, provided free and as-is. It is **not** a commercial product and is not for sale. Active development is frozen.
>
> **Known limitations, stated honestly:**
> - **LAN vs Internet split requires [Npcap](https://npcap.com).** In a packaged MSIX/Store build, Npcap cannot be installed inside the app sandbox, so the LAN/Internet breakdown is unavailable there and the app falls back to total throughput. For the split, run the plain `fluxcap.exe` with Npcap installed.
> - **The built-in speed test is approximate.** It measures against a public Cloudflare endpoint and is **not affiliated with or endorsed by** Cloudflare, Ookla, or Speedtest.net. For authoritative figures use [Ookla Speedtest](https://www.speedtest.net/), [Cloudflare](https://speed.cloudflare.com/), or [fast.com](https://fast.com). Treat FluxCap's number as a rough indicator only.

## Features

### Windows GUI
- Real-time download/upload speed display
- Lightweight floating overlay (sits above taskbar)
- Drag to reposition anywhere on screen
- Multiple graph styles (line, area, bars, stacked, etc.)
- LAN vs Internet traffic separation (requires Npcap; see limitations above)
- Peer discovery on local network
- Built-in speed test (approximate — see limitations above)

### CLI/Terminal Mode (Linux, macOS, Windows)
- Beautiful TUI using Charmbracelet (bubbletea + lipgloss)
- AMOLED-optimized dark theme
- Real-time sparkline graphs
- Speed test functionality
- Keyboard-driven interface

## Screenshots

### Windows GUI
```
┌─────────────────────────────────────────────────┐
│ ▼ 45.2 Mbps  ██████████░░░░░░░░░░  [Graph]     │
│ ▲ 12.1 Mbps  ████░░░░░░░░░░░░░░░░              │
└─────────────────────────────────────────────────┘
```

### CLI/Terminal Mode
```
┌─────────────────────────────────────────────────┐
│  FluxCap   [Dashboard] Graph  Peers  Speed Test │
├─────────────────────────────────────────────────┤
│  ↓ 45.2 Mbps  ████████████░░░░░░                │
│  ▁▂▃▄▅▆▇█▇▆▅▄▃▂▁▂▃▄▅▆▇█                         │
│                                                  │
│  ↑ 12.1 Mbps  ████░░░░░░░░░░░░░░                │
│  ▁▂▃▄▅▄▃▂▁▂▃▄▅▆▇▆▅▄▃▂▁                          │
├─────────────────────────────────────────────────┤
│  tab: switch view  s: speed test  q: quit  ?: help
└─────────────────────────────────────────────────┘
```

## Installation

### Windows (GUI)
1. Download `fluxcap.exe` from [Releases](../../releases)
2. Run it - that's it!

### Linux/macOS (CLI)
```bash
# Clone and build
git clone https://github.com/Stefanhodgman/FluxCap.git
cd FluxCap
./build-linux.sh

# Run
./fluxcap-cli
```

### Termux (Android)
```bash
pkg install golang
git clone https://github.com/Stefanhodgman/FluxCap.git
cd FluxCap
./build-linux.sh
./fluxcap-cli
```

## Usage

### Windows GUI
- **Left-click + drag**: Move the window
- **Right-click**: Open menu
- **Double-click edges**: Collapse to mini mode
- **Scroll on graph**: Zoom time range

### Terminal Mode
- **Tab / ← →**: Switch views
- **s**: Run speed test
- **?**: Toggle help
- **q**: Quit

## Building from Source

### Windows (GUI + CLI)
```batch
build.bat
```
Produces:
- `fluxcap.exe` - Windows GUI
- `fluxcap-cli.exe` - Terminal Mode
- `FluxCap.msi` - Installer

### Linux/macOS (CLI only)
```bash
./build-linux.sh

# Multi-platform build
./build-linux.sh --all
```

## Terminal Mode from Windows

The Windows GUI includes a "Terminal Mode" option in the right-click menu. This launches `fluxcap-cli.exe` in a new terminal window (Windows Terminal or cmd.exe).

## Tech Stack

- **Windows GUI**: Pure Win32 API (no frameworks)
- **Terminal UI**: Charmbracelet (bubbletea, lipgloss, bubbles)
- **Network**: gopacket/pcap for traffic analysis
- **Database**: SQLite for history storage

## Built with AI assistance

FluxCap was developed with substantial AI assistance (Anthropic's Claude / Claude Code). I directed the project end to end — I set the architecture and technical direction, made the design decisions, and reviewed and tested the changes; AI was used as an accelerator for implementation, refactoring, and documentation under my review. I'm noting this openly as a matter of transparency about how the code was produced. The engineering choices — a pure Win32 GUI with no framework, the Charmbracelet TUI, the gopacket-based LAN/Internet split, and the SQLite history layer — are deliberate decisions I stand behind.

## License

MIT — see [LICENSE](LICENSE). FluxCap is a free, open-source personal / portfolio project, provided as-is. It is not a commercial product and is not for sale; active development is frozen.
