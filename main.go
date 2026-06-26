package main

import (
	"database/sql"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/google/gopacket/pcap"
	_ "modernc.org/sqlite"
)

// Loggers for different categories - uses shared log writer
var (
	startupLogger  *log.Logger
	timerLogger    *log.Logger
	trayLogger     *log.Logger
	databaseLogger *log.Logger
	configLogger   *log.Logger
	statsLogger    *log.Logger
)

// Helper functions for logging different categories
func logStartup(format string, args ...interface{}) {
	if startupLogger == nil {
		startupLogger = log.New(GetSharedLogWriter(), "[STARTUP] ", log.LstdFlags)
	}
	startupLogger.Printf(format, args...)
}

func logTimer(format string, args ...interface{}) {
	if timerLogger == nil {
		timerLogger = log.New(GetSharedLogWriter(), "[TIMER] ", log.LstdFlags)
	}
	timerLogger.Printf(format, args...)
}

func logTray(format string, args ...interface{}) {
	if trayLogger == nil {
		trayLogger = log.New(GetSharedLogWriter(), "[TRAY] ", log.LstdFlags)
	}
	trayLogger.Printf(format, args...)
}

func logDatabase(format string, args ...interface{}) {
	if databaseLogger == nil {
		databaseLogger = log.New(GetSharedLogWriter(), "[DATABASE] ", log.LstdFlags)
	}
	databaseLogger.Printf(format, args...)
}

func logConfig(format string, args ...interface{}) {
	if configLogger == nil {
		configLogger = log.New(GetSharedLogWriter(), "[CONFIG] ", log.LstdFlags)
	}
	configLogger.Printf(format, args...)
}

func logStats(format string, args ...interface{}) {
	if statsLogger == nil {
		statsLogger = log.New(GetSharedLogWriter(), "[STATS] ", log.LstdFlags)
	}
	statsLogger.Printf(format, args...)
}

func init() {
	runtime.LockOSThread()
}

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	iphlpapi = syscall.NewLazyDLL("iphlpapi.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")

	// User32
	registerClassExW           = user32.NewProc("RegisterClassExW")
	createWindowExW            = user32.NewProc("CreateWindowExW")
	showWindow                 = user32.NewProc("ShowWindow")
	updateWindow               = user32.NewProc("UpdateWindow")
	getMessage                 = user32.NewProc("GetMessageW")
	translateMessage           = user32.NewProc("TranslateMessage")
	dispatchMessage            = user32.NewProc("DispatchMessageW")
	defWindowProcW             = user32.NewProc("DefWindowProcW")
	postQuitMessage            = user32.NewProc("PostQuitMessage")
	setWindowPos               = user32.NewProc("SetWindowPos")
	getSystemMetrics           = user32.NewProc("GetSystemMetrics")
	getWindowRect              = user32.NewProc("GetWindowRect")
	setTimer                   = user32.NewProc("SetTimer")
	invalidateRect             = user32.NewProc("InvalidateRect")
	beginPaint                 = user32.NewProc("BeginPaint")
	endPaint                   = user32.NewProc("EndPaint")
	fillRect                   = user32.NewProc("FillRect")
	loadImageW                 = user32.NewProc("LoadImageW")
	loadCursorW                = user32.NewProc("LoadCursorW")
	setCursor                  = user32.NewProc("SetCursor")
	setLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
	trackPopupMenu             = user32.NewProc("TrackPopupMenu")
	createPopupMenu            = user32.NewProc("CreatePopupMenu")
	appendMenuW                = user32.NewProc("AppendMenuW")
	destroyMenu                = user32.NewProc("DestroyMenu")
	getCursorPos               = user32.NewProc("GetCursorPos")
	setForegroundWindow        = user32.NewProc("SetForegroundWindow")
	setCapture                 = user32.NewProc("SetCapture")
	releaseCapture             = user32.NewProc("ReleaseCapture")
	sendMessageW               = user32.NewProc("SendMessageW")
	messageBoxW                = user32.NewProc("MessageBoxW")
	drawIconEx                 = user32.NewProc("DrawIconEx")
	destroyWindow              = user32.NewProc("DestroyWindow")
	isDialogMessageW           = user32.NewProc("IsDialogMessageW")
	enableWindow               = user32.NewProc("EnableWindow")
	setFocus                   = user32.NewProc("SetFocus")
	isWindowVisible            = user32.NewProc("IsWindowVisible")
	setWindowTextW             = user32.NewProc("SetWindowTextW")
	getWindowLongW             = user32.NewProc("GetWindowLongW")
	setWindowLongW             = user32.NewProc("SetWindowLongW")

	// GDI32
	setTextColor           = gdi32.NewProc("SetTextColor")
	setBkColor             = gdi32.NewProc("SetBkColor")
	setBkMode              = gdi32.NewProc("SetBkMode")
	createFontW            = gdi32.NewProc("CreateFontW")
	selectObject           = gdi32.NewProc("SelectObject")
	deleteObject           = gdi32.NewProc("DeleteObject")
	createSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	createPen              = gdi32.NewProc("CreatePen")
	moveToEx               = gdi32.NewProc("MoveToEx")
	lineTo                 = gdi32.NewProc("LineTo")
	createCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	createCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	createDIBSection       = gdi32.NewProc("CreateDIBSection")
	deleteDC               = gdi32.NewProc("DeleteDC")
	bitBlt                 = gdi32.NewProc("BitBlt")
	getStockObject         = gdi32.NewProc("GetStockObject")
	createIconIndirect     = user32.NewProc("CreateIconIndirect")
	destroyIcon            = user32.NewProc("DestroyIcon")

	// Shell32
	shellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")

	// Advapi32 (Registry)
	regOpenKeyExW    = advapi32.NewProc("RegOpenKeyExW")
	regCloseKey      = advapi32.NewProc("RegCloseKey")
	regSetValueExW   = advapi32.NewProc("RegSetValueExW")
	regDeleteValueW  = advapi32.NewProc("RegDeleteValueW")
	regQueryValueExW = advapi32.NewProc("RegQueryValueExW")

	// User32 text
	drawTextW = user32.NewProc("DrawTextW")

	// GDI32 text
	textOutW = gdi32.NewProc("TextOutW")

	// IPHelper
	getIfTable                = iphlpapi.NewProc("GetIfTable")
	getExtendedTcpTable       = iphlpapi.NewProc("GetExtendedTcpTable")
	getExtendedUdpTable       = iphlpapi.NewProc("GetExtendedUdpTable")
	setPerTcpConnectionEStats = iphlpapi.NewProc("SetPerTcpConnectionEStats")
	getPerTcpConnectionEStats = iphlpapi.NewProc("GetPerTcpConnectionEStats")
	killTimer                 = user32.NewProc("KillTimer")

	// Kernel32 for mutex
	kernel32     = syscall.NewLazyDLL("kernel32.dll")
	createMutexW = kernel32.NewProc("CreateMutexW")
	openMutexW   = kernel32.NewProc("OpenMutexW")
)

var (
	mainHwnd      syscall.Handle
	lastInBytes   uint64
	lastOutBytes  uint64
	lastTime      time.Time
	downloadSpeed float64
	uploadSpeed   float64
	// Smoothed values for display (reduces jitter)
	displayDownloadSpeed float64
	displayUploadSpeed   float64
	dragging             bool
	resizing             bool
	inSizeMove           bool // True during window resize/move for performance optimization
	dragStartX           int32
	dragStartY           int32
	windowX              int32
	windowY              int32
	windowWidth          int32 = 940
	graphWidth           int32 = 440
	windowVisible        bool  = true
	dockState            int   = DOCK_NONE
	lastDockEdge         int   = DOCK_RIGHT // Remember last dock position
	// Store normal window state for restore
	normalWindowX     int32
	normalWindowY     int32
	normalWindowWidth int32
	// Store collapsed position separately
	collapsedX    int32 = -1 // -1 means not set yet
	collapsedY    int32 = -1
	// Super expanded mode state
	superWidth        int32 = SUPER_WIDTH_DEFAULT
	superHeight       int32 = SUPER_HEIGHT_DEFAULT
	// Store pre-super state for returning to normal
	preSuperWindowX     int32
	preSuperWindowY     int32
	preSuperWindowWidth int32
	preSuperDockState   int
	nid           NOTIFYICONDATAW
	hArrowCursor   uintptr
	hResizeCursor  uintptr
	hHandCursor    uintptr
	hTrayIcon      uintptr
	hFluxCapIcon   uintptr // Small FluxCap icon for peer list

	// History for different time ranges (60 samples each)
	downloadHistory1Min  [GRAPH_SAMPLES]float64
	uploadHistory1Min    [GRAPH_SAMPLES]float64
	downloadHistory1Hour [GRAPH_SAMPLES]float64
	uploadHistory1Hour   [GRAPH_SAMPLES]float64
	downloadHistory1Day  [GRAPH_SAMPLES]float64
	uploadHistory1Day    [GRAPH_SAMPLES]float64
	historyIndex1Min     int
	historyIndex1Hour    int
	historyIndex1Day     int
	sampleCount          int
	currentTimeRange     int     = TIME_1MIN
	currentGraphStyle    int     = GRAPH_AREA
	currentTheme         int     = THEME_DARK
	alwaysOnTop       bool = false
	peersScrollOffset int  = 0

	// Hover states for all buttons
	themeBtnHover    bool = false
	styleBtnHover    bool = false
	colorBtnHover    bool = false
	pinBtnHover      bool = false
	expandBtnHover   bool = false
	scrollUpHover    bool = false
	scrollDownHover  bool = false
	capacityLblHover bool = false // Hover over max capacity labels

	// Color mode: false = bright (original), true = muted
	useMutedColors bool = false

	// Tooltip text
	currentTooltip string = ""
	tooltipX       int32  = 0 // Mouse position for tooltip
	tooltipY       int32  = 0
	hoveredPeerIdx int    = -1 // -1 = no peer hovered, 0+ = peer index being hovered

	timeZoomFactor float64 = 1.0 // 1.0 = default, <1 = zoom in (less time), >1 = zoom out (more time)
	actualTimeSpan       int           // Stores actual time span from last query

	// Accumulators for longer time ranges
	accumDown1Hour  float64
	accumUp1Hour    float64
	accumCount1Hour int
	peakDown1Hour   float64
	peakUp1Hour     float64
	accumDown1Day   float64
	accumUp1Day     float64
	accumCount1Day  int
	peakDown1Day    float64
	peakUp1Day      float64

	// Database
	db *sql.DB

	// Cached GDI objects (created once, reused every frame)
	hBgBrush       uintptr
	hGraphBgBrush  uintptr
	hGripBrush     uintptr
	hFontLarge     uintptr // 13px - speed values
	hFontXLarge    uintptr // 16px bold - main speed display
	hFontMedium    uintptr // 11px - labels
	hFontSmall     uintptr // 12px - time range, peers
	hFontSmallVert uintptr // 12px rotated
	hFontTinyVert  uintptr // 9px rotated for capacity labels
	hFontIcons     uintptr // Segoe MDL2 Assets
	hGreenPen      uintptr
	hOrangePen     uintptr
	// 3D bar brushes
	hUpFrontBrush   uintptr
	hUpTopBrush     uintptr
	hUpSideBrush    uintptr
	hUpDotBrush     uintptr
	hDownFrontBrush uintptr
	hDownTopBrush   uintptr
	hDownSideBrush  uintptr
	hDownDotBrush   uintptr
	// Double buffer cache
	hdcMemCached    uintptr
	hBmpMemCached   uintptr
	memCachedWidth  int32
	memCachedHeight int32

	// Peer discovery
	peersMutex             sync.RWMutex
	activePeers            = make(map[string]*PeerInfo)
	localPeerID            string
	localHostname          string
	localFriendlyName      string // User-set friendly name
	localMAC               string // MAC address of discovery interface
	discoveryConn          *net.UDPConn
	currentView            int             = VIEW_LOCAL
	peersEnabled           bool            = true
	peersLoading           bool            = true              // True until first peer response or timeout
	networkMode            int             = NET_MODE_INTERNET // Default to Internet only
	heartbeatInterval      time.Duration   = 5 * time.Second
	peerTimeout            time.Duration   = 15 * time.Second
	peerSecret             string          // HMAC secret for peer auth
	interfaceConfig        InterfaceConfig // Network interface config
	selectedDiscoveryIface *net.Interface  // Selected interface for discovery
)

// buildInterfaceTypeMap creates a map of interface index to whether it's a private (LAN) interface
// getConnectionTrafficRatio analyzes active TCP connections to determine
// what percentage of traffic is LAN vs Internet based on remote IP addresses
// getTrafficRatio returns ratio of LAN vs Internet traffic based on active connections
// Npcap-based traffic monitoring for accurate LAN/Internet separation
var (
	// Pcap state
	pcapHandle    *pcap.Handle
	pcapAvailable bool
	pcapChecked   bool

	// Traffic counters
	pcapMutex   sync.Mutex
	pcapLanIn   uint64
	pcapLanOut  uint64
	pcapInetIn  uint64
	pcapInetOut uint64

	// Local IP addresses for direction detection
	localIPs map[string]bool

	// Detailed traffic stats
	lastLanInBytes   uint64
	lastLanOutBytes  uint64
	lastInetInBytes  uint64
	lastInetOutBytes uint64

	lanDownloadSpeed  float64
	lanUploadSpeed    float64
	inetDownloadSpeed float64
	inetUploadSpeed   float64

	// Line Capacity (in Bytes/s) - Per-gateway, set by speed tests only
	maxDownloadCapacity float64 = 125000 // Default 1 Mbps until speed test (internet)
	maxUploadCapacity   float64 = 125000 // Default 1 Mbps until speed test (internet)

	// User override (0 = use speed test result, >0 = manual override)
	userSetDownloadCap float64 = 0
	userSetUploadCap   float64 = 0
)

// getEffectiveCapacity returns the capacity to use based on network mode
func getEffectiveCapacity() (downCap, upCap float64) {
	// User override takes precedence
	if userSetDownloadCap > 0 && userSetUploadCap > 0 {
		return userSetDownloadCap, userSetUploadCap
	}

	// Use LAN capacity for LAN-only mode
	if networkMode == NET_MODE_LAN {
		lanDown, lanUp := getLANCapacity()
		if lanDown > 0 {
			return lanDown, lanUp
		}
	}

	// Default to internet capacity
	return maxDownloadCapacity, maxUploadCapacity
}

var (

	// Speed test tracking
	lastSpeedTestTime    time.Time
	speedTestRunning     bool
	speedTestAnimFrame   int // Animation frame for loading indicator

	// Timers
	timerIdNpcapCheck     uintptr = 2
	timerIdSpeedTest      uintptr = 3
	timerIdSpeedTestAnim  uintptr = 4 // Fast animation timer during speed test
	speedTestDelaySec     int     = 10  // Delay before initial test
	speedTestIntervalDays int     = 30  // Days between periodic tests

	// Installer State
	downloadingNpcap      bool
	npcapDownloadProgress float64 // 0.0 to 1.0
)

func wndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	// Panic recovery to prevent crashes from propagating
	defer func() {
		if r := recover(); r != nil {
			// Log panic but don't crash - return default handling
			logStartup("ERROR: Panic recovered in wndProc: %v", r)
		}
	}()

	switch msg {
	case WM_NCHITTEST:
		// Custom hit testing for borderless resizable super mode window
		if dockState == DOCK_SUPER {
			// Get cursor position in screen coordinates
			cursorX := int32(int16(lParam & 0xFFFF))
			cursorY := int32(int16((lParam >> 16) & 0xFFFF))

			// Get window rect to convert to client coordinates
			var rect RECT
			getWindowRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rect)))

			// Convert to window-relative coordinates
			x := cursorX - rect.Left
			y := cursorY - rect.Top
			w := rect.Right - rect.Left
			h := rect.Bottom - rect.Top

			// Define resize border size
			borderSize := int32(8)

			// Check corners first (larger hit areas)
			if x < borderSize && y < borderSize {
				return HTTOPLEFT
			}
			if x >= w-borderSize && y < borderSize {
				return HTTOPRIGHT
			}
			if x < borderSize && y >= h-borderSize {
				return HTBOTTOMLEFT
			}
			if x >= w-borderSize && y >= h-borderSize {
				return HTBOTTOMRIGHT
			}

			// Check edges
			if x < borderSize {
				return HTLEFT
			}
			if x >= w-borderSize {
				return HTRIGHT
			}
			if y < borderSize {
				return HTTOP
			}
			if y >= h-borderSize {
				return HTBOTTOM
			}

			// Everything else is client area
			return HTCLIENT
		}
		// Let default handler handle non-super mode
		ret, _, _ := defWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return ret

	case WM_GETMINMAXINFO:
		// Set minimum size constraints for super expanded mode
		if dockState == DOCK_SUPER {
			mmi := (*MINMAXINFO)(unsafe.Pointer(lParam))
			mmi.PtMinTrackSize.X = SUPER_WIDTH_MIN
			mmi.PtMinTrackSize.Y = SUPER_HEIGHT_MIN
		}
		return 0

	case WM_DESTROY:
		logStartup("WM_DESTROY received, cleaning up")
		logConfig("Saving configuration before shutdown")
		saveConfig()
		logStartup("Cleaning up GDI cache")
		cleanupGDICache()
		logStartup("Shutting down peer discovery")
		shutdownPeerDiscovery()
		logStartup("Stopping IPC server")
		stopIPCServer()
		if db != nil {
			logDatabase("Closing database connection")
			db.Close()
		}
		logTray("Removing system tray icon")
		shellNotifyIconW.Call(NIM_DELETE, uintptr(unsafe.Pointer(&nid)))
		logStartup("Posting quit message")
		postQuitMessage.Call(0)
		return 0

	case WM_MOVE:
		windowX = int32(int16(lParam & 0xFFFF))
		windowY = int32(int16((lParam >> 16) & 0xFFFF))
		return 0

	case WM_SIZE:
		// Track window size changes in super mode
		if dockState == DOCK_SUPER {
			newWidth := int32(int16(lParam & 0xFFFF))
			newHeight := int32(int16((lParam >> 16) & 0xFFFF))
			if newWidth > 0 && newHeight > 0 {
				superWidth = newWidth
				superHeight = newHeight
			}
		}
		return 0

	case WM_ENTERSIZEMOVE:
		// Window is being resized or moved - set flag to optimize drawing
		inSizeMove = true
		return 0

	case WM_EXITSIZEMOVE:
		// Resize/move complete - clear flag and force full redraw
		inSizeMove = false
		invalidateRect.Call(uintptr(hwnd), 0, 0)
		// When drag ends, snap minimized widget to nearest edge (but not in super mode)
		if dockState != DOCK_NONE && dockState != DOCK_SUPER {
			snapToNearestEdge(mainHwnd)
		}
		return 0

	case WM_SETCURSOR:
		var pt POINT
		getCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		clientX := pt.X - windowX
		clientY := pt.Y - windowY

		// In minimized state, always show arrow cursor
		if dockState != DOCK_NONE {
			setCursor.Call(hArrowCursor)
			return 1
		}

		if clientX >= 0 && clientX < windowWidth {
			styleX := int32(TEXT_WIDTH)
			// Check theme/graph/color/pin buttons (y: 4-50)
			if clientX >= styleX && clientX < styleX+12 && clientY >= 4 && clientY < 50 {
				setCursor.Call(hHandCursor)
			} else if isInResizeZone(clientX) {
				setCursor.Call(hResizeCursor)
			} else {
				setCursor.Call(hArrowCursor)
			}
			return 1
		}
		return 0

	case WM_TIMER:
		// Handle Npcap recheck timer (ID 2)
		if wParam == timerIdNpcapCheck {
			logTimer("Npcap recheck timer triggered (ID 2)")
			// Check if Npcap is now available
			wasAvailable := pcapAvailable
			if !wasAvailable && checkNpcapInstalled(true) {
				// Npcap just became available!
				logTimer("Npcap became available, starting capture")
				startPcapCapture()
				// Kill the timer since we don't need to check anymore
				killTimer.Call(uintptr(hwnd), timerIdNpcapCheck)
				logTimer("Npcap recheck timer stopped (ID 2)")
				// Trigger window repaint to update UI
				invalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}

		// Handle speed test timer (ID 3) - for initial/periodic tests
		if wParam == timerIdSpeedTest {
			logTimer("Speed test timer triggered (ID 3)")
			killTimer.Call(uintptr(hwnd), timerIdSpeedTest)
			if !speedTestRunning {
				logTimer("Starting automatic speed test")
				go runAutoSpeedTest(hwnd)
			} else {
				logTimer("Speed test already running, skipping")
			}
			return 0
		}

		// Handle speed test animation timer (ID 4) - fast 50ms updates
		if wParam == timerIdSpeedTestAnim {
			if speedTestRunning {
				speedTestAnimFrame++
				invalidateRect.Call(uintptr(hwnd), 0, 0)
			} else {
				// Speed test finished, kill animation timer
				logTimer("Speed test animation timer stopped (ID 4)")
				killTimer.Call(uintptr(hwnd), timerIdSpeedTestAnim)
			}
			return 0
		}

		// Handle main timer (ID 1)
		inBytes, outBytes := getNetworkBytes()
		now := time.Now()
		elapsed := now.Sub(lastTime).Seconds()
		if elapsed > 0 && lastInBytes > 0 {
			// Handle counter overflow (uint32 wrap) independently for each counter
			validSample := true
			if inBytes >= lastInBytes {
				downloadSpeed = float64(inBytes-lastInBytes) / elapsed
			} else {
				// Download counter wrapped, skip this value
				logStats("Download counter wrapped, skipping sample")
				downloadSpeed = 0
				validSample = false
			}
			if outBytes >= lastOutBytes {
				uploadSpeed = float64(outBytes-lastOutBytes) / elapsed
			} else {
				// Upload counter wrapped, skip this value
				logStats("Upload counter wrapped, skipping sample")
				uploadSpeed = 0
				validSample = false
			}

			// Log network stats update every 5 seconds to avoid log spam
			if int(now.Unix())%5 == 0 {
				logStats("Speed calculated: Download=%.2f B/s (%.2f Mbps), Upload=%.2f B/s (%.2f Mbps)",
					downloadSpeed, downloadSpeed*8/1000000,
					uploadSpeed, uploadSpeed*8/1000000)
			}

			// Apply exponential moving average for smoother display
			// Alpha of 0.25 means 25% new value, 75% old value (balanced)
			const smoothingAlpha = 0.25
			if displayDownloadSpeed == 0 {
				displayDownloadSpeed = downloadSpeed // Initialize on first sample
			} else {
				displayDownloadSpeed = smoothingAlpha*downloadSpeed + (1-smoothingAlpha)*displayDownloadSpeed
			}
			if displayUploadSpeed == 0 {
				displayUploadSpeed = uploadSpeed
			} else {
				displayUploadSpeed = smoothingAlpha*uploadSpeed + (1-smoothingAlpha)*displayUploadSpeed
			}

			// Update WebView2 dashboard if in super mode
			if dockState == DOCK_SUPER && webViewReady {
				downMbps := displayDownloadSpeed * 8 / 1000000
				upMbps := displayUploadSpeed * 8 / 1000000
				maxMbps := maxDownloadCapacity * 8 / 1000000
				updateWebViewSpeeds(downMbps, upMbps, maxMbps)

				// Update stats and peers every 5 seconds
				if int(now.Unix())%5 == 0 {
					peakMbps := getPeakSpeed() * 8 / 1000000
					updateWebViewStats(peakMbps, peakMbps*0.3, 0, 0) // TODO: track totals

					// Update peers
					peerList := getPeersList()
					peerData := make([]PeerData, 0, len(peerList))
					for _, p := range peerList {
						peerData = append(peerData, PeerData{
							Name:      p.Hostname,
							IP:        p.IP,
							Active:    p.LastSeen.After(now.Add(-30 * time.Second)),
							DownSpeed: p.DownloadSpeed / 1e6, // Convert B/s to MB/s
							UpSpeed:   p.UploadSpeed / 1e6,
						})
					}
					updateWebViewPeers(peerData)
				}
			}

			// Calculate detailed stats if PCAP is active
			if pcapAvailable && pcapHandle != nil && elapsed > 0 {
				lIn, lOut, iIn, iOut := getTrafficStats()

				// Only update if counters are valid (monotonic increase or reset)
				// Note: Npcap counters don't wrap often (uint64), but we handle startup 0 case
				if lastLanInBytes > 0 {
					if lIn >= lastLanInBytes {
						lanDownloadSpeed = float64(lIn-lastLanInBytes) / elapsed
					}
					if lOut >= lastLanOutBytes {
						lanUploadSpeed = float64(lOut-lastLanOutBytes) / elapsed
					}
					if iIn >= lastInetInBytes {
						inetDownloadSpeed = float64(iIn-lastInetInBytes) / elapsed
					}
					if iOut >= lastInetOutBytes {
						inetUploadSpeed = float64(iOut-lastInetOutBytes) / elapsed
					}
				}

				lastLanInBytes = lIn
				lastLanOutBytes = lOut
				lastInetInBytes = iIn
				lastInetOutBytes = iOut
			}

			// Only save valid samples (don't save 0-speed from overflow)
			if validSample {
				// Line capacity is now per-gateway, no continuous learning
				// Capacity only changes via speed tests or manual override

				// 1 minute history (every second)
				downloadHistory1Min[historyIndex1Min] = downloadSpeed
				uploadHistory1Min[historyIndex1Min] = uploadSpeed
				historyIndex1Min = (historyIndex1Min + 1) % GRAPH_SAMPLES

				// Save to database (log periodically to avoid spam)
				if int(now.Unix())%10 == 0 {
					logDatabase("Saving sample: timestamp=%d, download=%.2f, upload=%.2f", now.Unix(), downloadSpeed, uploadSpeed)
				}
				saveSample(now.Unix(), downloadSpeed, uploadSpeed)
			}

			// Check for gateway change every 10 seconds
			if int(now.Unix())%10 == 0 {
				handleGatewayCheck(hwnd)
			}

			// Accumulate for 1 hour (every 60 seconds = 1 min per sample)
			accumDown1Hour += downloadSpeed
			accumUp1Hour += uploadSpeed
			accumCount1Hour++
			if downloadSpeed > peakDown1Hour {
				peakDown1Hour = downloadSpeed
			}
			if uploadSpeed > peakUp1Hour {
				peakUp1Hour = uploadSpeed
			}
			if accumCount1Hour >= 60 {
				// Store peak instead of average for better visibility
				logStats("Storing 1-hour peak: download=%.2f, upload=%.2f (sample %d)", peakDown1Hour, peakUp1Hour, historyIndex1Hour)
				downloadHistory1Hour[historyIndex1Hour] = peakDown1Hour
				uploadHistory1Hour[historyIndex1Hour] = peakUp1Hour
				historyIndex1Hour = (historyIndex1Hour + 1) % GRAPH_SAMPLES
				accumDown1Hour = 0
				accumUp1Hour = 0
				accumCount1Hour = 0
				peakDown1Hour = 0
				peakUp1Hour = 0
			}

			// Accumulate for 1 day (every 300 seconds = 5 min per sample, 288 samples = 24 hours)
			accumDown1Day += downloadSpeed
			accumUp1Day += uploadSpeed
			accumCount1Day++
			if downloadSpeed > peakDown1Day {
				peakDown1Day = downloadSpeed
			}
			if uploadSpeed > peakUp1Day {
				peakUp1Day = uploadSpeed
			}
			if accumCount1Day >= 300 {
				// Store peak instead of average for better visibility
				logStats("Storing 1-day peak: download=%.2f, upload=%.2f (sample %d)", peakDown1Day, peakUp1Day, historyIndex1Day)
				downloadHistory1Day[historyIndex1Day] = peakDown1Day
				uploadHistory1Day[historyIndex1Day] = peakUp1Day
				historyIndex1Day = (historyIndex1Day + 1) % GRAPH_SAMPLES
				accumDown1Day = 0
				accumUp1Day = 0
				accumCount1Day = 0
				peakDown1Day = 0
				peakUp1Day = 0
			}
		}
		lastInBytes = inBytes
		lastOutBytes = outBytes
		lastTime = now

		// Calculate network totals for tooltip
		peerCount := getPeerCount()
		yourTotal := downloadSpeed + uploadSpeed
		var tip string
		if peerCount > 0 {
			peers := getPeersList()
			var peerTotal float64
			for _, p := range peers {
				peerTotal += p.DownloadSpeed + p.UploadSpeed
			}
			tip = fmt.Sprintf("You: %s | Net: %s (%d)", formatSpeedFull(yourTotal), formatSpeedFull(yourTotal+peerTotal), peerCount)
		} else {
			tip = fmt.Sprintf("D: %s U: %s", formatSpeedFull(downloadSpeed), formatSpeedFull(uploadSpeed))
		}
		for i := 0; i < 127 && i < len(tip); i++ {
			nid.SzTip[i] = uint16(tip[i])
		}
		nid.SzTip[len(tip)] = 0 // null terminate
		if int(now.Unix())%10 == 0 {
			logTray("Updating tray icon tooltip: %s", tip)
		}
		updateTrayIcon()

		invalidateRect.Call(uintptr(hwnd), 0, 0)
		return 0

	case WM_PAINT:
		if drawLogger != nil {
			drawLogger.Println("Paint requested - rendering window")
		}
		var ps PAINTSTRUCT
		hdcScreen, _, _ := beginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))

		// Get current window dimensions based on state
		var currentWidth, currentHeight int32
		if dockState == DOCK_SUPER {
			currentWidth = superWidth
			currentHeight = superHeight
		} else if dockState != DOCK_NONE {
			currentWidth, currentHeight = getMiniDimensions()
		} else {
			currentWidth = windowWidth
			currentHeight = int32(WINDOW_HEIGHT)
		}

		// Use cached double buffer, recreate only if window size changed
		if hdcMemCached == 0 || memCachedWidth != currentWidth || memCachedHeight != currentHeight {
			if hBmpMemCached != 0 {
				deleteObject.Call(hBmpMemCached)
			}
			if hdcMemCached != 0 {
				deleteDC.Call(hdcMemCached)
			}
			hdcMemCached, _, _ = createCompatibleDC.Call(hdcScreen)
			hBmpMemCached, _, _ = createCompatibleBitmap.Call(hdcScreen, uintptr(currentWidth), uintptr(currentHeight))
			selectObject.Call(hdcMemCached, hBmpMemCached)
			memCachedWidth = currentWidth
			memCachedHeight = currentHeight
		}

		hdc := hdcMemCached // Draw to cached off-screen buffer

		// Get theme colors for text
		colors := getThemeColors()

		if dockState == DOCK_SUPER {
			// SUPER EXPANDED STATE - full dashboard view
			if inSizeMove {
				// Simplified drawing during resize for performance
				rect := RECT{0, 0, superWidth, superHeight}
				fillRect.Call(hdc, uintptr(unsafe.Pointer(&rect)), hBgBrush)
				// Just show a simple message
				setBkMode.Call(hdc, TRANSPARENT)
				selectObject.Call(hdc, hFontLarge)
				setTextColor.Call(hdc, colors.textPrimary)
				msgRect := RECT{0, superHeight/2 - 20, superWidth, superHeight/2 + 20}
				msg := "Resizing..."
				drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(msg))),
					uintptr(len(msg)), uintptr(unsafe.Pointer(&msgRect)), DT_CENTER|DT_VCENTER|DT_SINGLELINE)
			} else {
				drawSuperExpandedView(hdc, superWidth, superHeight)
			}

			// Copy off-screen buffer to screen
			bitBlt.Call(hdcScreen, 0, 0, uintptr(superWidth), uintptr(superHeight), hdcMemCached, 0, 0, SRCCOPY)
		} else if dockState != DOCK_NONE {
			// MINIMIZED STATE - compact view
			miniW, miniH := getMiniDimensions()
			rect := RECT{0, 0, miniW, miniH}
			fillRect.Call(hdc, uintptr(unsafe.Pointer(&rect)), hBgBrush)

			setBkMode.Call(hdc, TRANSPARENT)

			isHorizontal := (dockState == DOCK_TOP || dockState == DOCK_BOTTOM)

			if isHorizontal {
				// HORIZONTAL layout (top/bottom dock): "D:x [graph] U:x [graph] [>]"
				oldFont, _, _ := selectObject.Call(hdc, hFontSmall)

				// Download speed "D:x"
				setTextColor.Call(hdc, colors.downloadColor)
				downText := "D:" + formatSpeedShort(downloadSpeed)
				downRect := RECT{2, 2, 38, miniH - 2}
				drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(downText))),
					uintptr(len(downText)), uintptr(unsafe.Pointer(&downRect)), DT_LEFT|DT_VCENTER|DT_SINGLELINE)

				// Mini graph for download (small bar showing recent activity)
				hDownBrush, _, _ := createSolidBrush.Call(colors.downloadColor)
				drawMiniGraph(hdc, 40, 4, 30, miniH-8, true, hDownBrush)
				deleteObject.Call(hDownBrush)

				// Upload speed "U:x"
				setTextColor.Call(hdc, colors.uploadColor)
				upText := "U:" + formatSpeedShort(uploadSpeed)
				upRect := RECT{74, 2, 108, miniH - 2}
				drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(upText))),
					uintptr(len(upText)), uintptr(unsafe.Pointer(&upRect)), DT_LEFT|DT_VCENTER|DT_SINGLELINE)

				// Mini graph for upload
				hUpBrush, _, _ := createSolidBrush.Call(colors.uploadColor)
				drawMiniGraph(hdc, 112, 4, 30, miniH-8, false, hUpBrush)
				deleteObject.Call(hUpBrush)

				// Expand button on right - arrow pointing down (outward)
				setTextColor.Call(hdc, colors.textDim)
				expandIcon := "▼" // Points down for top dock
				if dockState == DOCK_BOTTOM {
					expandIcon = "▲" // Points up for bottom dock
				}
				expandRect := RECT{miniW - 14, 2, miniW - 2, miniH - 2}
				drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(expandIcon))),
					1, uintptr(unsafe.Pointer(&expandRect)), DT_LEFT|DT_VCENTER|DT_SINGLELINE)

				selectObject.Call(hdc, oldFont)
			} else {
				// VERTICAL layout (left/right dock): rotated text, expand at top
				oldFont, _, _ := selectObject.Call(hdc, hFontSmall)

				// Expand button at top
				setTextColor.Call(hdc, colors.textDim)
				expandIcon := "▶" // Points right for left dock
				if dockState == DOCK_RIGHT {
					expandIcon = "◀" // Points left for right dock
				}
				expandRect := RECT{2, 2, miniW - 2, 14}
				drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(expandIcon))),
					1, uintptr(unsafe.Pointer(&expandRect)), DT_LEFT|DT_VCENTER|DT_SINGLELINE)

				// Use rotated font for vertical text
				selectObject.Call(hdc, hFontSmallVert)

				// With escapement 900, text rotates 90° counter-clockwise
				// X = horizontal position (column)
				// Y = vertical start point (text goes UP from here)
				textY := miniH - 2

				setTextColor.Call(hdc, colors.downloadColor)
				downText := "D:" + formatSpeedShort(downloadSpeed)
				downTextW := syscall.StringToUTF16Ptr(downText)
				textOutW.Call(hdc, 2, uintptr(textY), uintptr(unsafe.Pointer(downTextW)), uintptr(len([]rune(downText))))

				setTextColor.Call(hdc, colors.uploadColor)
				upText := "U:" + formatSpeedShort(uploadSpeed)
				upTextW := syscall.StringToUTF16Ptr(upText)
				textOutW.Call(hdc, 14, uintptr(textY), uintptr(unsafe.Pointer(upTextW)), uintptr(len([]rune(upText))))

				selectObject.Call(hdc, oldFont)
			}

			// Copy off-screen buffer to screen
			bitBlt.Call(hdcScreen, 0, 0, uintptr(miniW), uintptr(miniH), hdcMemCached, 0, 0, SRCCOPY)
		} else {
			// NORMAL STATE - full view
			rect := RECT{0, 0, windowWidth, WINDOW_HEIGHT}
			fillRect.Call(hdc, uintptr(unsafe.Pointer(&rect)), hBgBrush)

			// Graph background (use cached brush) - starts after toolbar buttons
			graphRect := RECT{int32(TEXT_WIDTH + 6), 5, windowWidth - 14, 5 + GRAPH_HEIGHT}
			fillRect.Call(hdc, uintptr(unsafe.Pointer(&graphRect)), hGraphBgBrush)

			// Use cached font
			oldFont, _, _ := selectObject.Call(hdc, hFontXLarge)
			setBkMode.Call(hdc, TRANSPARENT)

			// BLOCK 1: Integrated speed + capacity display (no header)
			// Reserve space for toggle buttons on the right
			btnAreaWidth := int32(58) // 52px toggles + margins
			contentWidth := int32(TEXT_WIDTH) - btnAreaWidth
			speedBlockW := contentWidth/2 - 4

			// Get effective capacity based on network mode
			effectiveDownCap, effectiveUpCap := getEffectiveCapacity()

			// Download row: capacity bar with speed text
			{
				barX := int32(4)
				barY := int32(6)
				barW := speedBlockW - 8
				barH := int32(24)

				// Background track (theme-aware)
				bgRect := RECT{barX, barY, barX + barW, barY + barH}
				hBgBrush, _, _ := createSolidBrush.Call(colors.graphBgColor)
				fillRect.Call(hdc, uintptr(unsafe.Pointer(&bgRect)), hBgBrush)
				deleteObject.Call(hBgBrush)

				if speedTestRunning {
					// Animated loading - bouncing highlight (ping-pong)
					highlightW := int32(40)
					travelDist := barW - highlightW
					// Ping-pong: 0->max->0->max...
					cycle := int32(speedTestAnimFrame*4) % (travelDist * 2)
					var highlightX int32
					if cycle < travelDist {
						highlightX = barX + cycle
					} else {
						highlightX = barX + travelDist*2 - cycle
					}

					// Draw the highlight bar
					highlightRect := RECT{highlightX, barY, highlightX + highlightW, barY + barH}
					hHighlight, _, _ := createSolidBrush.Call(colors.downloadColor)
					fillRect.Call(hdc, uintptr(unsafe.Pointer(&highlightRect)), hHighlight)
					deleteObject.Call(hHighlight)

					// Show "Testing speed" text
					selectObject.Call(hdc, hFontLarge)
					setTextColor.Call(hdc, colors.textPrimary)
					testLabel := "Testing speed"
					downRect := RECT{barX + 4, barY, barX + barW - 4, barY + barH}
					drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(testLabel))),
						uintptr(len(testLabel)), uintptr(unsafe.Pointer(&downRect)), DT_CENTER|DT_VCENTER|DT_SINGLELINE)
				} else {
					// Normal state - segmented capacity bar
					downRatio := displayDownloadSpeed / effectiveDownCap
					if downRatio > 1.0 {
						downRatio = 1.0
					}

					// Draw segmented bar with gradient from green to warm colors
					drawSegmentedBar(hdc, barX, barY, barW, barH, downRatio, colors.downloadBarColor, true)

					// Draw speed text on top of bar
					downValue, downUnit := formatSpeedParts(displayDownloadSpeed)
					downLabel := "D: " + downValue + " " + downUnit

					selectObject.Call(hdc, hFontLarge)
					setTextColor.Call(hdc, colors.textPrimary)
					downRect := RECT{barX + 4, barY, barX + barW - 4, barY + barH}
					drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(downLabel))),
						uintptr(len(downLabel)), uintptr(unsafe.Pointer(&downRect)), DT_LEFT|DT_VCENTER|DT_SINGLELINE)

					// Show percentage on right side
					pctLabel := fmt.Sprintf("%d%%", int(downRatio*100))
					selectObject.Call(hdc, hFontSmall)
					drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(pctLabel))),
						uintptr(len(pctLabel)), uintptr(unsafe.Pointer(&downRect)), DT_RIGHT|DT_VCENTER|DT_SINGLELINE)
				}

				// Draw rotated max capacity label directly after bar
				selectObject.Call(hdc, hFontSmallVert)
				setTextColor.Call(hdc, 0x888888) // Light gray
				maxDownLabel := formatSpeedTiny(effectiveDownCap)
				maxDownLabelW := syscall.StringToUTF16Ptr(maxDownLabel)
				textOutW.Call(hdc, uintptr(barX+barW-2), uintptr(barY+barH/2+10), uintptr(unsafe.Pointer(maxDownLabelW)), uintptr(len([]rune(maxDownLabel))))
			}

			// Upload row: capacity bar with speed text
			{
				barX := int32(4)
				barY := int32(34)
				barW := speedBlockW - 8
				barH := int32(24)

				// Background track (theme-aware)
				bgRect := RECT{barX, barY, barX + barW, barY + barH}
				hBgBrush, _, _ := createSolidBrush.Call(colors.graphBgColor)
				fillRect.Call(hdc, uintptr(unsafe.Pointer(&bgRect)), hBgBrush)
				deleteObject.Call(hBgBrush)

				if speedTestRunning {
					// Animated loading - bouncing highlight (ping-pong)
					highlightW := int32(40)
					travelDist := barW - highlightW
					cycle := int32(speedTestAnimFrame*4) % (travelDist * 2)
					var highlightX int32
					if cycle < travelDist {
						highlightX = barX + cycle
					} else {
						highlightX = barX + travelDist*2 - cycle
					}

					highlightRect := RECT{highlightX, barY, highlightX + highlightW, barY + barH}
					hHighlight, _, _ := createSolidBrush.Call(colors.uploadColor)
					fillRect.Call(hdc, uintptr(unsafe.Pointer(&highlightRect)), hHighlight)
					deleteObject.Call(hHighlight)

					selectObject.Call(hdc, hFontLarge)
					setTextColor.Call(hdc, colors.textPrimary)
					testLabel := "Testing speed"
					upRect := RECT{barX + 4, barY, barX + barW - 4, barY + barH}
					drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(testLabel))),
						uintptr(len(testLabel)), uintptr(unsafe.Pointer(&upRect)), DT_CENTER|DT_VCENTER|DT_SINGLELINE)
				} else {
					// Normal state - segmented capacity bar
					upRatio := displayUploadSpeed / effectiveUpCap
					if upRatio > 1.0 {
						upRatio = 1.0
					}

					// Draw segmented bar with gradient from blue to warm colors
					drawSegmentedBar(hdc, barX, barY, barW, barH, upRatio, colors.uploadBarColor, true)

					// Draw speed text on top of bar
					upValue, upUnit := formatSpeedParts(displayUploadSpeed)
					upLabel := "U: " + upValue + " " + upUnit

					selectObject.Call(hdc, hFontLarge)
					setTextColor.Call(hdc, colors.textPrimary)
					upRect := RECT{barX + 4, barY, barX + barW - 4, barY + barH}
					drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(upLabel))),
						uintptr(len(upLabel)), uintptr(unsafe.Pointer(&upRect)), DT_LEFT|DT_VCENTER|DT_SINGLELINE)

					// Show percentage on right side
					pctLabel := fmt.Sprintf("%d%%", int(upRatio*100))
					selectObject.Call(hdc, hFontSmall)
					drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(pctLabel))),
						uintptr(len(pctLabel)), uintptr(unsafe.Pointer(&upRect)), DT_RIGHT|DT_VCENTER|DT_SINGLELINE)
				}

				// Draw rotated max capacity label directly after bar
				selectObject.Call(hdc, hFontSmallVert)
				setTextColor.Call(hdc, 0x888888) // Light gray
				maxUpLabel := formatSpeedTiny(effectiveUpCap)
				maxUpLabelW := syscall.StringToUTF16Ptr(maxUpLabel)
				textOutW.Call(hdc, uintptr(barX+barW-2), uintptr(barY+barH/2+10), uintptr(unsafe.Pointer(maxUpLabelW)), uintptr(len([]rune(maxUpLabel))))
			}

			// BLOCK 2: Peers section with header
			selectObject.Call(hdc, hFontSmall)
			peers := getPeersList()

			// Sort peers by total bandwidth (descending)
			for i := 0; i < len(peers); i++ {
				for j := i + 1; j < len(peers); j++ {
					bwI := peers[i].DownloadSpeed + peers[i].UploadSpeed
					bwJ := peers[j].DownloadSpeed + peers[j].UploadSpeed
					if bwJ > bwI {
						peers[i], peers[j] = peers[j], peers[i]
					}
				}
			}

			peerBlockX := contentWidth/2 + 4

			// Show loading, peers, or hide block
			if peersEnabled && peersLoading && len(peers) == 0 {
				// Show loading indicator centered
				setTextColor.Call(hdc, colors.textDim)
				loadingText := "Scanning..."
				loadingRect := RECT{peerBlockX, 24, peerBlockX + 80, 40}
				drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(loadingText))),
					uintptr(len(loadingText)), uintptr(unsafe.Pointer(&loadingRect)), DT_LEFT|DT_VCENTER|DT_SINGLELINE)
			} else if peersEnabled && len(peers) > 0 {
				// Calculate vertical centering for peers (up to 3 peers, 18px each)
				numPeers := len(peers)
				if numPeers > 3 {
					numPeers = 3
				}
				peerRowHeight := int32(18)
				totalPeersHeight := int32(numPeers) * peerRowHeight
				startY := int32(4) + (int32(56)-totalPeersHeight)/2

				// Full width bar for peers section (leave space for scroll arrows)
				barFullW := contentWidth - peerBlockX - 18

				// Clamp scroll offset to valid range
				maxScroll := len(peers) - 3
				if maxScroll < 0 {
					maxScroll = 0
				}
				if peersScrollOffset > maxScroll {
					peersScrollOffset = maxScroll
				}
				if peersScrollOffset < 0 {
					peersScrollOffset = 0
				}

				// Show 3 peers from scroll offset
				for i := 0; i < 3 && peersScrollOffset+i < len(peers); i++ {
					peer := peers[peersScrollOffset+i]
					y := startY + int32(i)*peerRowHeight
					barH := int32(14)
					barY := y + 1

					// Get peer name
					name := peer.Hostname
					if peer.FriendlyName != "" {
						name = peer.FriendlyName
					}
					if len(name) > 10 {
						name = name[:10]
					}

					if peer.IsFluxCap {
						// FluxCap peer: two 7px bars (download + upload) with segmented style
						iconSpace := int32(16)
						barStartX := peerBlockX + iconSpace
						barW := barFullW - iconSpace
						thinBarH := int32(7)

						// Download bar (top)
						downBarY := barY
						downRatio := peer.DownloadSpeed / effectiveDownCap
						if downRatio > 1.0 {
							downRatio = 1.0
						}

						// Draw segmented download bar
						drawSegmentedBar(hdc, barStartX, downBarY, barW, thinBarH, downRatio, colors.downloadBarColor, true)

						// Upload bar (bottom)
						upBarY := barY + thinBarH
						upRatio := peer.UploadSpeed / effectiveUpCap
						if upRatio > 1.0 {
							upRatio = 1.0
						}

						// Draw segmented upload bar
						drawSegmentedBar(hdc, barStartX, upBarY, barW, thinBarH, upRatio, colors.uploadBarColor, true)

						// Draw FluxCap icon on left (over background area)
						// Background for icon area (theme-aware)
						iconBgRect := RECT{peerBlockX, barY, peerBlockX + iconSpace, barY + barH}
						hIconBg, _, _ := createSolidBrush.Call(colors.graphBgColor)
						fillRect.Call(hdc, uintptr(unsafe.Pointer(&iconBgRect)), hIconBg)
						deleteObject.Call(hIconBg)

						if hFluxCapIcon != 0 {
							iconY := barY + (barH-12)/2
							drawIconEx.Call(hdc, uintptr(peerBlockX+2), uintptr(iconY), hFluxCapIcon, 12, 12, 0, 0, 0x0003)
						} else {
							selectObject.Call(hdc, hFontIcons)
							setTextColor.Call(hdc, 0x00CCFF)
							iconRect := RECT{peerBlockX + 2, barY, peerBlockX + 14, barY + barH}
							drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(ICON_FLUXCAP))),
								1, uintptr(unsafe.Pointer(&iconRect)), DT_LEFT|DT_VCENTER|DT_SINGLELINE)
						}

						// Draw name and speed text overlay (centered within bar area)
						selectObject.Call(hdc, hFontSmall)
						setTextColor.Call(hdc, colors.textPrimary)
						nameRect := RECT{peerBlockX + 16, barY, peerBlockX + barFullW/2, barY + barH}
						drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(name))),
							uintptr(len(name)), uintptr(unsafe.Pointer(&nameRect)), DT_LEFT|DT_VCENTER|DT_SINGLELINE)

						speedText := fmt.Sprintf("%s/%s", formatSpeedShort(peer.DownloadSpeed), formatSpeedShort(peer.UploadSpeed))
						speedRect := RECT{peerBlockX + barFullW/2, barY, peerBlockX + barFullW - 4, barY + barH}
						drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(speedText))),
							uintptr(len(speedText)), uintptr(unsafe.Pointer(&speedRect)), DT_RIGHT|DT_VCENTER|DT_SINGLELINE)
					} else {
						// Non-FluxCap peer: show gray bar with just name and IP
						isStale := isPeerStale(peer)

						// Use theme-aware colors, dimmer for stale peers
						var barColor, nameColor, ipColor uintptr
						if isStale {
							barColor = colors.graphBgColor
							nameColor = colors.textDim
							ipColor = colors.textDim
						} else {
							barColor = colors.graphBgColor
							nameColor = colors.textPrimary
							ipColor = colors.textSecondary
						}

						barRect := RECT{peerBlockX, barY, peerBlockX + barFullW, barY + barH}
						hBrush, _, _ := createSolidBrush.Call(barColor)
						fillRect.Call(hdc, uintptr(unsafe.Pointer(&barRect)), hBrush)
						deleteObject.Call(hBrush)

						// Draw name on left, IP on right (centered within bar area)
						setTextColor.Call(hdc, nameColor)
						nameRect := RECT{peerBlockX + 4, barY, peerBlockX + barFullW/2, barY + barH}
						drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(name))),
							uintptr(len(name)), uintptr(unsafe.Pointer(&nameRect)), DT_LEFT|DT_VCENTER|DT_SINGLELINE)

						setTextColor.Call(hdc, ipColor)
						ipRect := RECT{peerBlockX + barFullW/2, barY, peerBlockX + barFullW - 4, barY + barH}
						drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(peer.IP))),
							uintptr(len(peer.IP)), uintptr(unsafe.Pointer(&ipRect)), DT_RIGHT|DT_VCENTER|DT_SINGLELINE)
					}
				}

				// Draw scroll indicators if there are more peers than visible
				if len(peers) > 3 {
					selectObject.Call(hdc, hFontSmall)
					indicatorX := peerBlockX + barFullW + 2

					// Up arrow
					upRect := RECT{indicatorX, 10, indicatorX + 12, 24}
					if scrollUpHover && peersScrollOffset > 0 {
						// Draw hover background
						hoverBg, _, _ := createSolidBrush.Call(colors.graphBgColor)
						fillRect.Call(hdc, uintptr(unsafe.Pointer(&upRect)), hoverBg)
						deleteObject.Call(hoverBg)
						setTextColor.Call(hdc, colors.textPrimary)
					} else if peersScrollOffset > 0 {
						setTextColor.Call(hdc, colors.textSecondary)
					} else {
						setTextColor.Call(hdc, colors.textDim)
					}
					drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("▲"))),
						1, uintptr(unsafe.Pointer(&upRect)), DT_CENTER|DT_VCENTER|DT_SINGLELINE)

					// Down arrow
					downRect := RECT{indicatorX, 38, indicatorX + 12, 52}
					if scrollDownHover && peersScrollOffset < maxScroll {
						// Draw hover background
						hoverBg, _, _ := createSolidBrush.Call(colors.graphBgColor)
						fillRect.Call(hdc, uintptr(unsafe.Pointer(&downRect)), hoverBg)
						deleteObject.Call(hoverBg)
						setTextColor.Call(hdc, colors.textPrimary)
					} else if peersScrollOffset < maxScroll {
						setTextColor.Call(hdc, colors.textSecondary)
					} else {
						setTextColor.Call(hdc, colors.textDim)
					}
					drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("▼"))),
						1, uintptr(unsafe.Pointer(&downRect)), DT_CENTER|DT_VCENTER|DT_SINGLELINE)
				}
			}
			// If no peers and not loading, block is hidden

			// Draw toolbar toggle buttons with text labels
			toggleW := int32(52)  // Width for text labels
			toggleH := int32(12)  // Height
			toggleSpacing := int32(11)
			toggleStartY := int32(5)
			toggleX := int32(TEXT_WIDTH) - toggleW - 4

			// Helper to draw a two-option text toggle
			drawTextToggle := func(yPos int32, isOn bool, labelOn, labelOff string, isHover bool) {
				halfW := toggleW / 2
				tealColor := uintptr(0x808000)

				// Left side (selected when !isOn)
				leftColor := colors.graphBgColor
				leftTextColor := colors.textSecondary
				if !isOn {
					leftColor = tealColor // Teal when selected
					leftTextColor = colors.bgColor
				}
				if isHover && isOn {
					leftColor = colors.textDim
					leftTextColor = colors.textPrimary
				}
				leftRect := RECT{toggleX, yPos, toggleX + halfW, yPos + toggleH}
				hLeftBrush, _, _ := createSolidBrush.Call(leftColor)
				fillRect.Call(hdc, uintptr(unsafe.Pointer(&leftRect)), hLeftBrush)
				deleteObject.Call(hLeftBrush)

				// Right side (selected when isOn)
				rightColor := colors.graphBgColor
				rightTextColor := colors.textSecondary
				if isOn {
					rightColor = tealColor // Teal when selected
					rightTextColor = colors.bgColor
				}
				if isHover && !isOn {
					rightColor = colors.textDim
					rightTextColor = colors.textPrimary
				}
				rightRect := RECT{toggleX + halfW, yPos, toggleX + toggleW, yPos + toggleH}
				hRightBrush, _, _ := createSolidBrush.Call(rightColor)
				fillRect.Call(hdc, uintptr(unsafe.Pointer(&rightRect)), hRightBrush)
				deleteObject.Call(hRightBrush)

				// Draw text labels
				selectObject.Call(hdc, hFontSmall)
				setTextColor.Call(hdc, leftTextColor)
				drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(labelOff))),
					uintptr(len(labelOff)), uintptr(unsafe.Pointer(&leftRect)), DT_CENTER|DT_VCENTER|DT_SINGLELINE)
				setTextColor.Call(hdc, rightTextColor)
				drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(labelOn))),
					uintptr(len(labelOn)), uintptr(unsafe.Pointer(&rightRect)), DT_CENTER|DT_VCENTER|DT_SINGLELINE)
			}

			// Helper to draw graph style button with icon
			drawGraphStyleButton := func(yPos int32, style int, isHover bool) {
				btnColor := colors.graphBgColor
				if isHover {
					btnColor = colors.textDim
				}
				btnRect := RECT{toggleX, yPos, toggleX + toggleW, yPos + toggleH}
				hBtnBrush, _, _ := createSolidBrush.Call(btnColor)
				fillRect.Call(hdc, uintptr(unsafe.Pointer(&btnRect)), hBtnBrush)
				deleteObject.Call(hBtnBrush)

				// Draw icon representing the graph style
				iconX := toggleX + 4
				iconY := yPos + 2
				iconW := toggleW - 8
				iconH := toggleH - 4
				tealColor := uintptr(0x808000) // Teal/cyan color (BGR)

				hIconPen, _, _ := createPen.Call(PS_SOLID, 1, tealColor)
				oldPen, _, _ := selectObject.Call(hdc, hIconPen)
				hTealBrush, _, _ := createSolidBrush.Call(tealColor)

				switch style {
				case GRAPH_LINE: // Diagonal line going up
					moveToEx.Call(hdc, uintptr(iconX), uintptr(iconY+iconH))
					lineTo.Call(hdc, uintptr(iconX+iconW/3), uintptr(iconY+iconH/2))
					lineTo.Call(hdc, uintptr(iconX+iconW*2/3), uintptr(iconY+iconH*3/4))
					lineTo.Call(hdc, uintptr(iconX+iconW), uintptr(iconY))
				case GRAPH_AREA: // Filled area shape
					pts := []struct{ x, y int32 }{
						{iconX, iconY + iconH},
						{iconX + iconW/3, iconY + iconH/3},
						{iconX + iconW*2/3, iconY + iconH*2/3},
						{iconX + iconW, iconY},
						{iconX + iconW, iconY + iconH},
					}
					for i := 0; i < len(pts)-1; i++ {
						r := RECT{pts[i].x, pts[i].y, pts[i+1].x + 1, iconY + iconH + 1}
						if r.Top > r.Bottom {
							r.Top, r.Bottom = r.Bottom, r.Top
						}
						fillRect.Call(hdc, uintptr(unsafe.Pointer(&r)), hTealBrush)
					}
				case GRAPH_MIRROR: // Two mirrored lines
					midY := iconY + iconH/2
					moveToEx.Call(hdc, uintptr(iconX), uintptr(midY))
					lineTo.Call(hdc, uintptr(iconX+iconW/2), uintptr(iconY))
					lineTo.Call(hdc, uintptr(iconX+iconW), uintptr(midY-1))
					moveToEx.Call(hdc, uintptr(iconX), uintptr(midY))
					lineTo.Call(hdc, uintptr(iconX+iconW/2), uintptr(iconY+iconH))
					lineTo.Call(hdc, uintptr(iconX+iconW), uintptr(midY+1))
				case GRAPH_STACKED: // Stacked bars
					barW := iconW / 5
					for i := int32(0); i < 4; i++ {
						bx := iconX + i*(barW+2)
						h1 := iconH * (i + 2) / 6
						h2 := iconH * (4 - i) / 8
						r1 := RECT{bx, iconY + iconH - h1, bx + barW, iconY + iconH}
						r2 := RECT{bx, iconY + iconH - h1 - h2, bx + barW, iconY + iconH - h1}
						fillRect.Call(hdc, uintptr(unsafe.Pointer(&r1)), hTealBrush)
						fillRect.Call(hdc, uintptr(unsafe.Pointer(&r2)), hTealBrush)
					}
				case GRAPH_BARS: // Vertical bars
					barW := iconW / 6
					heights := []int32{iconH * 3 / 4, iconH / 2, iconH, iconH * 2 / 3}
					for i, h := range heights {
						bx := iconX + int32(i)*(barW+2)
						r := RECT{bx, iconY + iconH - h, bx + barW, iconY + iconH}
						fillRect.Call(hdc, uintptr(unsafe.Pointer(&r)), hTealBrush)
					}
				case GRAPH_DOTS: // Dots
					dotR := int32(2)
					dots := []struct{ x, y int32 }{
						{iconX + 2, iconY + iconH - 2},
						{iconX + iconW/3, iconY + iconH/3},
						{iconX + iconW*2/3, iconY + iconH*2/3},
						{iconX + iconW - 2, iconY + 2},
					}
					for _, d := range dots {
						r := RECT{d.x - dotR, d.y - dotR, d.x + dotR, d.y + dotR}
						fillRect.Call(hdc, uintptr(unsafe.Pointer(&r)), hTealBrush)
					}
				case GRAPH_STEP: // Step pattern
					moveToEx.Call(hdc, uintptr(iconX), uintptr(iconY+iconH))
					lineTo.Call(hdc, uintptr(iconX), uintptr(iconY+iconH*2/3))
					lineTo.Call(hdc, uintptr(iconX+iconW/3), uintptr(iconY+iconH*2/3))
					lineTo.Call(hdc, uintptr(iconX+iconW/3), uintptr(iconY+iconH/3))
					lineTo.Call(hdc, uintptr(iconX+iconW*2/3), uintptr(iconY+iconH/3))
					lineTo.Call(hdc, uintptr(iconX+iconW*2/3), uintptr(iconY))
					lineTo.Call(hdc, uintptr(iconX+iconW), uintptr(iconY))
				}

				selectObject.Call(hdc, oldPen)
				deleteObject.Call(hIconPen)
				deleteObject.Call(hTealBrush)

				// Draw text label over the icon
				labels := []string{"Line", "Area", "Mirror", "Stack", "Bars", "Dots", "Step"}
				selectObject.Call(hdc, hFontSmall)
				setTextColor.Call(hdc, colors.textPrimary)
				drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(labels[style]))),
					uintptr(len(labels[style])), uintptr(unsafe.Pointer(&btnRect)), DT_CENTER|DT_VCENTER|DT_SINGLELINE)
			}

			// Theme toggle: Light/Dark
			drawTextToggle(toggleStartY, currentTheme == THEME_DARK, "Dark", "Light", themeBtnHover)

			// Graph style: cycles through options with icon
			drawGraphStyleButton(toggleStartY+toggleSpacing, currentGraphStyle, styleBtnHover)

			// Color mode toggle: Vivid/Muted
			drawTextToggle(toggleStartY+toggleSpacing*2, useMutedColors, "Muted", "Vivid", colorBtnHover)

			// Pin toggle: Float/Pin
			drawTextToggle(toggleStartY+toggleSpacing*3, alwaysOnTop, "Pin", "Float", pinBtnHover)

			// Expand button (single action button)
			expandY := toggleStartY + toggleSpacing*4
			expandBtnColor := colors.graphBgColor
			if expandBtnHover {
				expandBtnColor = colors.textDim
			}
			expandRect := RECT{toggleX, expandY, toggleX + toggleW, expandY + toggleH}
			hExpandBrush, _, _ := createSolidBrush.Call(expandBtnColor)
			fillRect.Call(hdc, uintptr(unsafe.Pointer(&expandRect)), hExpandBrush)
			deleteObject.Call(hExpandBrush)
			selectObject.Call(hdc, hFontSmall)
			setTextColor.Call(hdc, colors.textPrimary)
			expandLabel := "⛶ Expand"
			drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(expandLabel))),
				uintptr(len(expandLabel)), uintptr(unsafe.Pointer(&expandRect)), DT_CENTER|DT_VCENTER|DT_SINGLELINE)

			// Restore font
			selectObject.Call(hdc, hFontSmall)

			// VISUAL: Npcap Installer Progress Overlay
			if downloadingNpcap {
				// Draw progress box
				boxW := int32(200)
				boxH := int32(60)
				boxX := (windowWidth - boxW) / 2
				boxY := (WINDOW_HEIGHT - boxH) / 2

				boxRect := RECT{boxX, boxY, boxX + boxW, boxY + boxH}
				hBoxBrush, _, _ := createSolidBrush.Call(colors.bgColor)
				fillRect.Call(hdc, uintptr(unsafe.Pointer(&boxRect)), hBoxBrush)
				deleteObject.Call(hBoxBrush)

				// Border
				moveToEx.Call(hdc, uintptr(boxX), uintptr(boxY), 0)
				lineTo.Call(hdc, uintptr(boxX+boxW-1), uintptr(boxY))
				lineTo.Call(hdc, uintptr(boxX+boxW-1), uintptr(boxY+boxH-1))
				lineTo.Call(hdc, uintptr(boxX), uintptr(boxY+boxH-1))
				lineTo.Call(hdc, uintptr(boxX), uintptr(boxY))

				// Text "Downloading Npcap..."
				selectObject.Call(hdc, hFontLarge)
				setTextColor.Call(hdc, colors.textPrimary)
				textRect := RECT{boxX, boxY + 10, boxX + boxW, boxY + 30}
				dlText := "Downloading Npcap..."
				drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(dlText))),
					uintptr(len(dlText)), uintptr(unsafe.Pointer(&textRect)), DT_CENTER|DT_VCENTER|DT_SINGLELINE)

				// Progress bar
				barRect := RECT{boxX + 20, boxY + 35, boxX + boxW - 20, boxY + 45}
				hTrackBrush, _, _ := createSolidBrush.Call(0x404040)
				fillRect.Call(hdc, uintptr(unsafe.Pointer(&barRect)), hTrackBrush)
				deleteObject.Call(hTrackBrush)

				if npcapDownloadProgress > 0 {
					fillW := int32(float64(boxW-40) * npcapDownloadProgress)
					if fillW > 0 {
						progressFillRect := RECT{boxX + 20, boxY + 35, boxX + 20 + fillW, boxY + 45}
						hFillBrush, _, _ := createSolidBrush.Call(colors.downloadColor)
						fillRect.Call(hdc, uintptr(unsafe.Pointer(&progressFillRect)), hFillBrush)
						deleteObject.Call(hFillBrush)
					}
				}
			}

			// Draw drag handle (use cached brush)
			for row := 0; row < 4; row++ {
				y := int32(20 + row*6)
				dot1 := RECT{windowWidth - 10, y, windowWidth - 7, y + 3}
				fillRect.Call(hdc, uintptr(unsafe.Pointer(&dot1)), hGripBrush)
				dot2 := RECT{windowWidth - 5, y, windowWidth - 2, y + 3}
				fillRect.Call(hdc, uintptr(unsafe.Pointer(&dot2)), hGripBrush)
			}

			// Draw graph (after toolbar buttons)
			graphContentX := int32(TEXT_WIDTH + 6)
			effectiveGraphWidth := windowWidth - graphContentX - 14
			if graphContentX >= 0 && effectiveGraphWidth > 0 {
				drawGraph(hdc, graphContentX, 5, effectiveGraphWidth, GRAPH_HEIGHT)

				// Draw time labels below graph
				selectObject.Call(hdc, hFontSmall)
				setTextColor.Call(hdc, colors.textSecondary)
				drawTimeLabels(hdc, graphContentX, effectiveGraphWidth)
			}

			// Draw tooltip near mouse cursor if hovering over a button
			if currentTooltip != "" {
				selectObject.Call(hdc, hFontSmall)

				// Calculate tooltip size and position
				tipWidth := int32(len(currentTooltip)*6 + 8)
				tipHeight := int32(16)
				tipX := tooltipX + 12 // Offset from cursor
				tipY := tooltipY + 16

				// Keep tooltip within window bounds
				if tipX+tipWidth > windowWidth-5 {
					tipX = tooltipX - tipWidth - 5
				}
				if tipY+tipHeight > WINDOW_HEIGHT-2 {
					tipY = tooltipY - tipHeight - 5
				}

				// Draw tooltip background
				tipBgRect := RECT{tipX - 4, tipY - 1, tipX + tipWidth, tipY + tipHeight - 1}
				tipBg, _, _ := createSolidBrush.Call(colors.graphBgColor)
				fillRect.Call(hdc, uintptr(unsafe.Pointer(&tipBgRect)), tipBg)
				deleteObject.Call(tipBg)

				// Draw tooltip text
				setTextColor.Call(hdc, colors.textPrimary)
				tooltipRect := RECT{tipX, tipY, tipX + tipWidth, tipY + tipHeight}
				drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(currentTooltip))),
					uintptr(len(currentTooltip)), uintptr(unsafe.Pointer(&tooltipRect)), DT_LEFT|DT_VCENTER|DT_SINGLELINE)
			}

			// Draw peer tooltip at bottom of window when hovering over a peer
			if hoveredPeerIdx >= 0 {
				peers := getPeersList()
				if hoveredPeerIdx < len(peers) {
					peer := peers[hoveredPeerIdx]
					selectObject.Call(hdc, hFontSmall)

					// Build tooltip text
					name := peer.Hostname
					if peer.FriendlyName != "" {
						name = peer.FriendlyName
					}
					var peerTip string
					if peer.IsFluxCap {
						peerTip = fmt.Sprintf("%s (%s) - %s down, %s up", name, peer.IP, formatSpeedShort(peer.DownloadSpeed), formatSpeedShort(peer.UploadSpeed))
					} else {
						peerTip = fmt.Sprintf("%s (%s) - network device", name, peer.IP)
					}

					// Position at bottom of window, spanning the peers area
					btnAreaW := int32(58)
					contentW := int32(TEXT_WIDTH) - btnAreaW
					peerBlockX := contentW/2 + 4
					tipWidth := int32(len(peerTip)*6 + 8)
					tipHeight := int32(14)
					tipX := peerBlockX
					tipY := WINDOW_HEIGHT - tipHeight - 2

					// Draw tooltip background
					tipBgRect := RECT{tipX - 2, tipY, tipX + tipWidth + 2, tipY + tipHeight}
					tipBg, _, _ := createSolidBrush.Call(colors.graphBgColor)
					fillRect.Call(hdc, uintptr(unsafe.Pointer(&tipBgRect)), tipBg)
					deleteObject.Call(tipBg)

					// Draw tooltip text
					setTextColor.Call(hdc, colors.textPrimary)
					tooltipRect := RECT{tipX, tipY, tipX + tipWidth, tipY + tipHeight}
					drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(peerTip))),
						uintptr(len(peerTip)), uintptr(unsafe.Pointer(&tooltipRect)), DT_LEFT|DT_VCENTER|DT_SINGLELINE)
				}
			}

			selectObject.Call(hdc, oldFont)

			// Copy off-screen buffer to screen
			bitBlt.Call(hdcScreen, 0, 0, uintptr(windowWidth), WINDOW_HEIGHT, hdcMemCached, 0, 0, SRCCOPY)
		}

		endPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		return 0

	case WM_RBUTTONDOWN:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))

		if inputLogger != nil {
			inputLogger.Printf("Right mouse button down at (%d, %d)", x, y)
		}

		// Check if right-click is on capacity labels (to run speed test)
		if dockState == DOCK_NONE {
			btnAreaW := int32(58)
			contentW := int32(TEXT_WIDTH) - btnAreaW
			speedBlockW := contentW/2 - 4
			capacityLabelX := speedBlockW - 10
			if x >= capacityLabelX && x < speedBlockW+5 && y >= 6 && y < 60 {
				if !speedTestRunning {
					if inputLogger != nil {
						inputLogger.Println("Capacity label right-clicked - starting speed test")
					}
					go runAutoSpeedTest(hwnd)
				}
				return 0
			}
		}

		// Check if right-click is on a peer
		if dockState == DOCK_NONE {
			btnAreaW := int32(58)
			contentW := int32(TEXT_WIDTH) - btnAreaW
			peerBlockX := contentW/2 + 4
			peers := getPeersList()
			if len(peers) > 0 && x >= peerBlockX && x < contentW {
				// Calculate peer list position (same logic as WM_PAINT)
				numPeers := len(peers)
				if numPeers > 3 {
					numPeers = 3
				}
				peerRowHeight := int32(16)
				totalPeersHeight := int32(numPeers) * peerRowHeight
				startY := int32(16) + (int32(44)-totalPeersHeight)/2

				for i := 0; i < numPeers; i++ {
					rowY := startY + int32(i)*peerRowHeight
					if y >= rowY && y < rowY+peerRowHeight {
						// Right-clicked on peer i
						if inputLogger != nil {
							inputLogger.Printf("Right-click on peer: %s", peers[i].Hostname)
						}
						showPeerContextMenu(hwnd, peers[i])
						return 0
					}
				}
			}
		}

		showContextMenu(hwnd)
		return 0

	case WM_LBUTTONDOWN:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))

		if inputLogger != nil {
			inputLogger.Printf("Left mouse button down at (%d, %d)", x, y)
		}

		// If in super expanded mode, handle clicks
		if dockState == DOCK_SUPER {
			headerH := int32(30)
			btnW := int32(80)

			// Collapse button in header bar on right side
			if y < headerH && x > superWidth-btnW-10 {
				if windowLogger != nil {
					windowLogger.Println("Collapse button clicked - exiting super mode")
				}
				exitSuperMode(hwnd)
				invalidateRect.Call(uintptr(hwnd), 0, 0)
				return 0
			}

			// Drag from header area (like a title bar)
			if y < headerH {
				if inputLogger != nil {
					inputLogger.Println("Dragging super mode window from header")
				}
				releaseCapture.Call()
				sendMessageW.Call(uintptr(hwnd), WM_NCLBUTTONDOWN, HTCAPTION, 0)
				return 0
			}

			// Other clicks in super mode - just consume them for now
			return 0
		}

		// If in docked/minimized state, check for expand button click
		if dockState != DOCK_NONE {
			miniW, _ := getMiniDimensions()
			isHorizontal := (dockState == DOCK_TOP || dockState == DOCK_BOTTOM)
			expandClicked := false

			if isHorizontal {
				// Horizontal layout (top/bottom) - expand button on RIGHT
				if x >= miniW-14 {
					expandClicked = true
				}
			} else {
				// Vertical layout (left/right) - expand button at TOP
				if y < 16 {
					expandClicked = true
				}
			}

			if expandClicked {
				if inputLogger != nil {
					inputLogger.Println("Expand button clicked - undocking window")
				}
				undock(hwnd)
				invalidateRect.Call(uintptr(hwnd), 0, 0)
				return 0
			}
			// Otherwise allow dragging
			if inputLogger != nil {
				inputLogger.Println("Starting window drag (collapsed state)")
			}
			releaseCapture.Call()
			sendMessageW.Call(uintptr(hwnd), WM_NCLBUTTONDOWN, HTCAPTION, 0)
			return 0
		}

		// Check if click is on peer scroll arrows
		peers := getPeersList()
		if peersEnabled && len(peers) > 3 {
			btnAreaW := int32(58)
			contentW := int32(TEXT_WIDTH) - btnAreaW
			peerBlockX := contentW/2 + 4
			barFullW := contentW - peerBlockX - 18
			indicatorX := peerBlockX + barFullW + 2

			// Up arrow: y = 10-24
			if x >= indicatorX && x < indicatorX+12 && y >= 10 && y < 24 {
				if peersScrollOffset > 0 {
					peersScrollOffset--
					invalidateRect.Call(uintptr(hwnd), 0, 0)
				}
				return 0
			}
			// Down arrow: y = 38-52
			if x >= indicatorX && x < indicatorX+12 && y >= 38 && y < 52 {
				maxScroll := len(peers) - 3
				if peersScrollOffset < maxScroll {
					peersScrollOffset++
					invalidateRect.Call(uintptr(hwnd), 0, 0)
				}
				return 0
			}
		}

		// Check if click is on toggle switches
		toggleW := int32(52)
		toggleH := int32(12)
		toggleSpacing := int32(11)
		toggleStartY := int32(5)
		toggleX := int32(TEXT_WIDTH) - toggleW - 4

		// Theme toggle
		if x >= toggleX && x < toggleX+toggleW && y >= toggleStartY && y < toggleStartY+toggleH {
			oldTheme := currentTheme
			currentTheme = (currentTheme + 1) % THEME_COUNT
			if themeLogger != nil {
				themeNames := []string{"Dark", "Light"}
				themeLogger.Printf("Theme changed: %s -> %s", themeNames[oldTheme], themeNames[currentTheme])
			}
			reinitGDICache()
			invalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}

		// Graph style toggle
		if x >= toggleX && x < toggleX+toggleW && y >= toggleStartY+toggleSpacing && y < toggleStartY+toggleSpacing+toggleH {
			if inputLogger != nil {
				inputLogger.Printf("Graph style button clicked - new style: %d", (currentGraphStyle+1)%GRAPH_STYLES)
			}
			currentGraphStyle = (currentGraphStyle + 1) % GRAPH_STYLES
			invalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}

		// Color mode toggle
		if x >= toggleX && x < toggleX+toggleW && y >= toggleStartY+toggleSpacing*2 && y < toggleStartY+toggleSpacing*2+toggleH {
			useMutedColors = !useMutedColors
			if inputLogger != nil {
				inputLogger.Printf("Color mode toggled: muted=%v", useMutedColors)
			}
			reinitGDICache()
			invalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}

		// Always-on-top toggle
		if x >= toggleX && x < toggleX+toggleW && y >= toggleStartY+toggleSpacing*3 && y < toggleStartY+toggleSpacing*3+toggleH {
			alwaysOnTop = !alwaysOnTop
			if windowLogger != nil {
				windowLogger.Printf("Always-on-top toggled: %v", alwaysOnTop)
			}
			// Update window z-order
			if alwaysOnTop {
				setWindowPos.Call(uintptr(hwnd), HWND_TOPMOST, 0, 0, 0, 0, 0x0001|0x0002) // SWP_NOMOVE | SWP_NOSIZE
			} else {
				setWindowPos.Call(uintptr(hwnd), HWND_NOTOPMOST, 0, 0, 0, 0, 0x0001|0x0002) // SWP_NOMOVE | SWP_NOSIZE
			}
			// Also update log viewer
			updateLogViewerTopmost()
			invalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}

		// Expand button - enter super mode
		if x >= toggleX && x < toggleX+toggleW && y >= toggleStartY+toggleSpacing*4 && y < toggleStartY+toggleSpacing*4+toggleH {
			if windowLogger != nil {
				windowLogger.Println("Expand button clicked - entering super mode")
			}
			enterSuperMode(hwnd)
			invalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}

		if isInResizeZone(x) {
			if inputLogger != nil {
				inputLogger.Println("Starting window resize")
			}
			setCapture.Call(uintptr(hwnd))
			resizing = true
			dragStartX = x
		} else {
			// Use Windows built-in drag
			if inputLogger != nil {
				inputLogger.Println("Starting window drag (expanded state)")
			}
			releaseCapture.Call()
			sendMessageW.Call(uintptr(hwnd), WM_NCLBUTTONDOWN, HTCAPTION, 0)
		}
		return 0

	case WM_LBUTTONDBLCLK:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))

		if inputLogger != nil {
			inputLogger.Printf("Double-click at (%d, %d)", x, y)
		}

		// Super expanded mode: double-click anywhere to exit
		if dockState == DOCK_SUPER {
			if inputLogger != nil {
				inputLogger.Println("Double-click in super mode - exiting")
			}
			exitSuperMode(hwnd)
			invalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}

		// Don't collapse if double-click is on a button
		if dockState == DOCK_NONE {
			// Check toggle buttons area (5 buttons with spacing=11: Y=5 to 61)
			toggleW := int32(52)
			toggleX := int32(TEXT_WIDTH) - toggleW - 4
			if x >= toggleX && x < toggleX+toggleW && y >= 5 && y < 65 {
				return 0
			}

			// Check scroll arrows
			peers := getPeersList()
			if peersEnabled && len(peers) > 3 {
				btnAreaW := int32(58)
				contentW := int32(TEXT_WIDTH) - btnAreaW
				peerBlockX := contentW/2 + 4
				barFullW := contentW - peerBlockX - 18
				indicatorX := peerBlockX + barFullW + 2
				// Block double-click on scroll arrow area
				if x >= indicatorX && x < indicatorX+12 && ((y >= 10 && y < 24) || (y >= 38 && y < 52)) {
					return 0
				}
			}

			// Double-click on graph area resets zoom to default (1 minute)
			if x >= int32(TEXT_WIDTH+16) && x < windowWidth-30 {
				if inputLogger != nil {
					inputLogger.Println("Graph zoom reset to default (1 minute)")
				}
				timeZoomFactor = 1.0
				invalidateRect.Call(uintptr(hwnd), 0, 0)
				return 0
			}
		}

		// Double-click to toggle collapsed/expanded
		if dockState != DOCK_NONE {
			if inputLogger != nil {
				inputLogger.Println("Double-click to expand from collapsed")
			}
			undock(hwnd)
		} else {
			if inputLogger != nil {
				inputLogger.Println("Double-click to collapse window")
			}
			dockToEdge(hwnd, lastDockEdge)
		}
		invalidateRect.Call(uintptr(hwnd), 0, 0)
		return 0

	case WM_MOUSEMOVE:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))

		if resizing {
			delta := x - dragStartX
			newWidth := windowWidth + delta
			newGraphWidth := graphWidth + delta
			if newGraphWidth >= MIN_GRAPH_WIDTH && newWidth >= 150 && newWidth <= 2000 {
				if windowLogger != nil && delta != 0 {
					windowLogger.Printf("Resizing window: width %d -> %d", windowWidth, newWidth)
				}
				windowWidth = newWidth
				graphWidth = newGraphWidth
				dragStartX = x
				setWindowPos.Call(uintptr(hwnd), getWindowZOrder(), uintptr(windowX), uintptr(windowY), uintptr(windowWidth), WINDOW_HEIGHT, 0)
				invalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}

		// Check hover state for all buttons (only in normal view)
		if dockState == DOCK_NONE {
			needsRedraw := false
			oldTooltip := currentTooltip
			currentTooltip = ""

			// Toggle switch positions
			toggleW := int32(52)
			toggleH := int32(12)
			toggleSpacing := int32(11)
			toggleStartY := int32(5)
			toggleX := int32(TEXT_WIDTH) - toggleW - 4

			// Theme toggle
			newHover := x >= toggleX && x < toggleX+toggleW && y >= toggleStartY && y < toggleStartY+toggleH
			if newHover != themeBtnHover {
				themeBtnHover = newHover
				needsRedraw = true
			}
			if themeBtnHover {
				currentTooltip = "Toggle light/dark theme"
			}

			// Graph style toggle
			newHover = x >= toggleX && x < toggleX+toggleW && y >= toggleStartY+toggleSpacing && y < toggleStartY+toggleSpacing+toggleH
			if newHover != styleBtnHover {
				styleBtnHover = newHover
				needsRedraw = true
			}
			if styleBtnHover {
				currentTooltip = "Toggle graph style"
			}

			// Color mode toggle
			newHover = x >= toggleX && x < toggleX+toggleW && y >= toggleStartY+toggleSpacing*2 && y < toggleStartY+toggleSpacing*2+toggleH
			if newHover != colorBtnHover {
				colorBtnHover = newHover
				needsRedraw = true
			}
			if colorBtnHover {
				if useMutedColors {
					currentTooltip = "Use vivid colors"
				} else {
					currentTooltip = "Use muted colors"
				}
			}

			// Pin toggle
			newHover = x >= toggleX && x < toggleX+toggleW && y >= toggleStartY+toggleSpacing*3 && y < toggleStartY+toggleSpacing*3+toggleH
			if newHover != pinBtnHover {
				pinBtnHover = newHover
				needsRedraw = true
			}
			if pinBtnHover {
				if alwaysOnTop {
					currentTooltip = "Disable always on top"
				} else {
					currentTooltip = "Enable always on top"
				}
			}

			// Expand button
			newHover = x >= toggleX && x < toggleX+toggleW && y >= toggleStartY+toggleSpacing*4 && y < toggleStartY+toggleSpacing*4+toggleH
			if newHover != expandBtnHover {
				expandBtnHover = newHover
				needsRedraw = true
			}
			if expandBtnHover {
				currentTooltip = "Open dashboard view"
			}

			// Scroll arrows hover
			peers := getPeersList()
			if peersEnabled && len(peers) > 3 {
				btnAreaW := int32(58)
				contentW := int32(TEXT_WIDTH) - btnAreaW
				peerBlockX := contentW/2 + 4
				barFullW := contentW - peerBlockX - 18
				indicatorX := peerBlockX + barFullW + 2

				// Up arrow hover
				newHover = x >= indicatorX && x < indicatorX+12 && y >= 10 && y < 24
				if newHover != scrollUpHover {
					scrollUpHover = newHover
					needsRedraw = true
				}

				// Down arrow hover
				newHover = x >= indicatorX && x < indicatorX+12 && y >= 38 && y < 52
				if newHover != scrollDownHover {
					scrollDownHover = newHover
					needsRedraw = true
				}
			} else {
				if scrollUpHover || scrollDownHover {
					scrollUpHover = false
					scrollDownHover = false
					needsRedraw = true
				}
			}

			// Capacity labels hover (right edge of speed bars)
			btnAreaW := int32(58)
			contentW := int32(TEXT_WIDTH) - btnAreaW
			speedBlockW := contentW/2 - 4
			capacityLabelX := speedBlockW - 10 // Right edge where rotated labels are
			inCapacityArea := x >= capacityLabelX && x < speedBlockW+5 && y >= 6 && y < 60
			if inCapacityArea != capacityLblHover {
				capacityLblHover = inCapacityArea
				needsRedraw = true
			}
			if capacityLblHover {
				// Build tooltip with gateway info and last test date
				currentGatewayMu.RLock()
				gatewayInfo := "unknown"
				if currentGateway != nil {
					gatewayInfo = currentGateway.IP
				}
				currentGatewayMu.RUnlock()
				testDateStr := "never"
				if !lastSpeedTestTime.IsZero() {
					testDateStr = lastSpeedTestTime.Format("Jan 2")
				}
				currentTooltip = fmt.Sprintf("Max for %s (tested %s) - right-click to retest", gatewayInfo, testDateStr)
			}

			// Peer hover detection - just track which peer is hovered
			oldHoveredPeer := hoveredPeerIdx
			hoveredPeerIdx = -1
			if peersEnabled && len(peers) > 0 && currentTooltip == "" {
				btnAreaW := int32(58)
				contentW := int32(TEXT_WIDTH) - btnAreaW
				peerBlockX := contentW/2 + 4
				barFullW := contentW - peerBlockX - 18
				numPeers := len(peers)
				if numPeers > 3 {
					numPeers = 3
				}
				peerRowHeight := int32(18)
				totalPeersHeight := int32(numPeers) * peerRowHeight
				startY := int32(4) + (int32(56)-totalPeersHeight)/2

				// Check if mouse is over a peer row
				if x >= peerBlockX && x < peerBlockX+barFullW {
					for i := 0; i < numPeers; i++ {
						rowY := startY + int32(i)*peerRowHeight
						if y >= rowY && y < rowY+peerRowHeight {
							hoveredPeerIdx = peersScrollOffset + i
							break
						}
					}
				}
			}
			if hoveredPeerIdx != oldHoveredPeer {
				needsRedraw = true
			}

			// Store mouse position for tooltip only when tooltip changes (not continuously)
			if currentTooltip != "" && currentTooltip != oldTooltip {
				tooltipX = x
				tooltipY = y
			}
			if needsRedraw || currentTooltip != oldTooltip {
				if inputLogger != nil && currentTooltip != oldTooltip && currentTooltip != "" {
					inputLogger.Printf("Hover state changed - tooltip: %s", currentTooltip)
				}
				invalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}
		return 0

	case WM_LBUTTONUP:
		if resizing {
			if windowLogger != nil {
				windowLogger.Printf("Resize complete - final width: %d", windowWidth)
			}
			resizing = false
			releaseCapture.Call()
			invalidateRect.Call(uintptr(hwnd), 0, 0)
		}
		return 0

	case WM_MOUSEWHEEL:
		// Get mouse position relative to window
		var pt POINT
		getCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		mouseX := pt.X - windowX
		mouseY := pt.Y - windowY

		// wParam high word contains wheel delta (positive = scroll up, negative = scroll down)
		delta := int16((wParam >> 16) & 0xFFFF)

		// Super expanded mode - scroll anywhere zooms the graph
		if dockState == DOCK_SUPER {
			oldZoom := timeZoomFactor
			if delta > 0 {
				// Scroll up = zoom in (show less time, more detail)
				timeZoomFactor *= 0.8
				if timeZoomFactor < 0.1 {
					timeZoomFactor = 0.1
				}
			} else {
				// Scroll down = zoom out (show more time, less detail)
				timeZoomFactor *= 1.25
				if timeZoomFactor > 1440.0 { // Max 24 hours (1440 minutes)
					timeZoomFactor = 1440.0
				}
			}
			if inputLogger != nil && oldZoom != timeZoomFactor {
				inputLogger.Printf("Super mode graph zoom: %.2fx -> %.2fx", oldZoom, timeZoomFactor)
			}
			invalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}

		// Check if mouse is over the peers area (block 2)
		peerBlockX := int32(BLOCK_WIDTH + 8)
		peerBlockEndX := int32(TEXT_WIDTH - 20)
		if dockState == DOCK_NONE && peersEnabled && mouseX >= peerBlockX && mouseX < peerBlockEndX && mouseY >= 16 && mouseY < 60 {
			// Scroll peers list
			peers := getPeersList()
			maxOffset := len(peers) - 3
			if maxOffset < 0 {
				maxOffset = 0
			}

			oldOffset := peersScrollOffset
			if delta > 0 {
				// Scroll up
				peersScrollOffset--
				if peersScrollOffset < 0 {
					peersScrollOffset = 0
				}
			} else {
				// Scroll down
				peersScrollOffset++
				if peersScrollOffset > maxOffset {
					peersScrollOffset = maxOffset
				}
			}
			if inputLogger != nil && oldOffset != peersScrollOffset {
				inputLogger.Printf("Peers list scrolled: offset %d -> %d", oldOffset, peersScrollOffset)
			}
		} else if dockState == DOCK_NONE && mouseX >= int32(TEXT_WIDTH+16) && mouseX < windowWidth-30 && mouseY >= 0 && mouseY < WINDOW_HEIGHT {
			// Only zoom graph when mouse is over the graph area
			oldZoom := timeZoomFactor
			if delta > 0 {
				// Scroll up = zoom in (show less time, more detail)
				timeZoomFactor *= 0.8
				if timeZoomFactor < 0.1 {
					timeZoomFactor = 0.1
				}
			} else {
				// Scroll down = zoom out (show more time, less detail)
				timeZoomFactor *= 1.25
				if timeZoomFactor > 1440.0 { // Max 24 hours (1440 minutes)
					timeZoomFactor = 1440.0
				}
			}
			if inputLogger != nil && oldZoom != timeZoomFactor {
				inputLogger.Printf("Graph zoom changed: %.2fx -> %.2fx", oldZoom, timeZoomFactor)
			}
		}
		invalidateRect.Call(uintptr(hwnd), 0, 0)
		return 0

	case WM_TRAYICON:
		logTray("Tray message received: lParam=%d", lParam)
		if lParam == WM_RBUTTONDOWN {
			showContextMenu(hwnd)
		} else if lParam == WM_LBUTTONUP || lParam == WM_LBUTTONDOWN {
			logTray("Tray left click - showing window. dockState=%d, visible=%v, pos=(%d,%d)", dockState, windowVisible, windowX, windowY)
			// Single-click on tray icon - show/restore and expand window
			showWindow.Call(uintptr(hwnd), SW_SHOW)
			windowVisible = true
			// If collapsed (but not super mode), expand to normal
			if dockState != DOCK_NONE && dockState != DOCK_SUPER {
				undock(hwnd)
			}
			// Bring to front
			setForegroundWindow.Call(uintptr(hwnd))
			if dockState == DOCK_SUPER {
				logTray("Restoring super mode window: %dx%d at (%d,%d)", superWidth, superHeight, windowX, windowY)
				setWindowPos.Call(uintptr(hwnd), getWindowZOrder(), uintptr(windowX), uintptr(windowY), uintptr(superWidth), uintptr(superHeight), SWP_SHOWWINDOW)
			} else {
				logTray("Restoring normal window: %dx%d at (%d,%d)", windowWidth, WINDOW_HEIGHT, windowX, windowY)
				setWindowPos.Call(uintptr(hwnd), getWindowZOrder(), uintptr(windowX), uintptr(windowY), uintptr(windowWidth), WINDOW_HEIGHT, SWP_SHOWWINDOW)
			}
			invalidateRect.Call(uintptr(hwnd), 0, 0)
		}
		return 0
	}

	ret, _, _ := defWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return ret
}

func main() {
	logStartup("=== FluxCap Starting ===")
	logStartup("App startup initiated")

	// Initialize UI logger
	initUILogger()
	logStartup("UI logger initialized")

	// Prevent multiple instances
	logStartup("Checking for multiple instances")
	mutexName := syscall.StringToUTF16Ptr("FluxCapMutex")
	h, _, _ := openMutexW.Call(0x00100000, 0, uintptr(unsafe.Pointer(mutexName)))
	if h != 0 {
		logStartup("Another instance is already running, exiting")
		return
	}
	createMutexW.Call(0, 0, uintptr(unsafe.Pointer(mutexName)))
	logStartup("Single instance check passed")

	// Initialize database
	logDatabase("Initializing database")
	if err := initDB(); err != nil {
		// Show notification but continue without persistence
		logDatabase("ERROR: Database initialization failed: %v", err)
		showDBErrorNotification(err)
		db = nil
	} else {
		logDatabase("Database initialized successfully")
	}

	logStartup("Loading cursors and icons")
	className := syscall.StringToUTF16Ptr("FluxCapClass")
	hArrowCursor, _, _ = loadCursorW.Call(0, uintptr(IDC_ARROW))
	hResizeCursor, _, _ = loadCursorW.Call(0, uintptr(IDC_SIZEWE))
	hHandCursor, _, _ = loadCursorW.Call(0, uintptr(IDC_HAND))

	// Load FluxCap icon for peer list (12x12 size)
	exePath, _ := os.Executable()
	iconPath := filepath.Join(filepath.Dir(exePath), "icon.ico")
	logStartup("Loading icon from: %s", iconPath)
	hFluxCapIcon, _, _ = loadImageW.Call(
		0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(iconPath))),
		IMAGE_ICON,
		12, 12,
		0x00000010, // LR_LOADFROMFILE
	)

	logStartup("Registering window class")
	wc := WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(WNDCLASSEXW{})),
		Style:         0x0008, // CS_DBLCLKS - receive double-click messages
		LpfnWndProc:   syscall.NewCallback(wndProc),
		LpszClassName: className,
		HCursor:       syscall.Handle(hArrowCursor),
		HbrBackground: syscall.Handle(0),
	}
	registerClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	logStartup("Window class registered successfully")

	screenW, _, _ := getSystemMetrics.Call(SM_CXSCREEN)
	screenH, _, _ := getSystemMetrics.Call(SM_CYSCREEN)
	logStartup("Screen resolution: %dx%d", screenW, screenH)

	// Default: collapsed at bottom-right, above system tray
	dockState = DOCK_BOTTOM
	lastDockEdge = DOCK_BOTTOM
	windowX = int32(screenW) - MINI_WIDTH_H // All the way right
	windowY = int32(screenH) - MINI_HEIGHT_H - 48
	logStartup("Initial window position: x=%d, y=%d (docked)", windowX, windowY)

	// Save normal window defaults for when user expands
	normalWindowX = int32(screenW) - windowWidth - 120
	normalWindowY = int32(screenH) - 48 - WINDOW_HEIGHT
	normalWindowWidth = windowWidth

	// Load saved settings and history from database (overrides defaults if saved)
	// Load settings
	logConfig("Loading configuration from database")
	loadConfig()

	// Detect current gateway and load capacity for this network
	logConfig("Detecting current network gateway...")
	gateway, err := detectCurrentGateway()
	if err != nil {
		logConfig("Could not detect gateway: %v (using defaults)", err)
	} else {
		currentGatewayMu.Lock()
		currentGateway = gateway
		lastGatewayCheckIP = gateway.IP
		currentGatewayMu.Unlock()

		gatewayID := getGatewayIdentifier(gateway)
		logConfig("Current gateway: %s (ID: %s)", gateway.IP, gatewayID)

		// Try to load capacity for this gateway
		if cap := loadGatewayCapacity(gatewayID); cap != nil {
			maxDownloadCapacity = cap.DownloadCapacity
			maxUploadCapacity = cap.UploadCapacity
			lastSpeedTestTime = cap.LastSpeedTest
			logConfig("Loaded capacity for gateway %s: Down=%.2f Mbps, Up=%.2f Mbps",
				gatewayID, maxDownloadCapacity*8/1000000, maxUploadCapacity*8/1000000)

			// Update last seen
			updateGatewayLastSeen(gatewayID)
		} else {
			logConfig("New gateway detected - will run speed test")
			// Mark as needing initial speed test (capacity at default)
			maxDownloadCapacity = 125000 // 1 Mbps default
			maxUploadCapacity = 125000
		}
	}

	// Load user-set capacity overrides (applies globally, not per-gateway)
	if val := loadSetting("userSetDownloadCap"); val != "" {
		if v, err := strconv.ParseFloat(val, 64); err == nil {
			userSetDownloadCap = v
			logConfig("Loaded user-set download cap: %.2f B/s", userSetDownloadCap)
		}
	}
	if val := loadSetting("userSetUploadCap"); val != "" {
		if v, err := strconv.ParseFloat(val, 64); err == nil {
			userSetUploadCap = v
			logConfig("Loaded user-set upload cap: %.2f B/s", userSetUploadCap)
		}
	}

	// Load history
	logDatabase("Loading network history from database")
	loadHistory()
	// Load interface config for peer discovery
	if val := loadSetting("peer_interface_mode"); val != "" {
		interfaceConfig.Mode = val
		logConfig("Loaded peer interface mode: %s", interfaceConfig.Mode)
	} else {
		interfaceConfig.Mode = "private_only" // Default to private networks only
		logConfig("Using default peer interface mode: private_only")
	}

	// Load peer enabled setting
	if val := loadSetting(PEER_ENABLED_KEY); val != "" {
		peersEnabled = val == "true"
		logConfig("Peers enabled: %v", peersEnabled)
	}

	// Load network mode setting
	if val := loadSetting("networkMode"); val != "" {
		fmt.Sscanf(val, "%d", &networkMode)
		logConfig("Network mode: %d", networkMode)
	}

	// Initialize cached GDI objects
	logStartup("Initializing GDI cache")
	initGDICache()

	// Initialize packet capture for LAN/Internet filtering (optional - requires Npcap)
	logStartup("Checking for Npcap installation")
	if checkNpcapInstalled(false) {
		logStartup("Npcap is installed, starting packet capture")
		startPcapCapture()
	} else {
		logStartup("Npcap not installed, advanced traffic monitoring unavailable")
	}

	// Initialize peer discovery (ignore errors - feature is optional)
	logStartup("Initializing peer discovery")
	initPeerDiscovery()
	logStartup("Initializing speed test server")
	initSpeedTestServer()

	// Start IPC server for CLI integration
	logStartup("Starting IPC server for CLI")
	startIPCServer()

	// Determine window size based on dock state
	// Don't restore to super mode on startup - reset to normal expanded
	if dockState == DOCK_SUPER {
		logStartup("Resetting from saved DOCK_SUPER to DOCK_NONE")
		dockState = DOCK_NONE
		// Also reset position to center of screen
		windowX = (int32(screenW) - windowWidth) / 2
		windowY = (int32(screenH) - WINDOW_HEIGHT) / 2
	}

	createWidth := windowWidth
	createHeight := int32(WINDOW_HEIGHT)
	if dockState != DOCK_NONE {
		miniW, miniH := getMiniDimensions()
		createWidth = miniW
		createHeight = miniH
		logStartup("Creating window in docked state: %dx%d", createWidth, createHeight)
	} else {
		// Ensure valid window width for normal state
		if windowWidth < 200 {
			windowWidth = 940
			createWidth = 940
		}
		logStartup("Creating window in normal state: %dx%d", createWidth, createHeight)
	}

	logStartup("Creating main window")
	hwndPtr, _, _ := createWindowExW.Call(
		WS_EX_LAYERED|WS_EX_TOOLWINDOW,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("FluxCap"))),
		WS_POPUP|WS_VISIBLE,
		uintptr(windowX), uintptr(windowY),
		uintptr(createWidth), uintptr(createHeight),
		0, 0, 0, 0,
	)
	mainHwnd = syscall.Handle(hwndPtr)
	logStartup("Main window created with handle: %v", mainHwnd)

	// Set initial z-order based on alwaysOnTop setting
	if alwaysOnTop {
		setWindowPos.Call(uintptr(mainHwnd), HWND_TOPMOST, 0, 0, 0, 0, 0x0001|0x0002)
	}

	setLayeredWindowAttributes.Call(uintptr(mainHwnd), 0, 245, LWA_ALPHA)
	logStartup("Window transparency set (alpha=245)")

	// Create system tray icon (dynamic)
	logTray("Creating system tray icon")
	hTrayIcon = createTrayIcon(0, 0)
	nid = NOTIFYICONDATAW{
		CbSize:           uint32(unsafe.Sizeof(NOTIFYICONDATAW{})),
		HWnd:             mainHwnd,
		UID:              1,
		UFlags:           NIF_ICON | NIF_TIP | NIF_MESSAGE,
		UCallbackMessage: WM_TRAYICON,
		HIcon:            syscall.Handle(hTrayIcon),
	}
	tip := "FluxCap - Network Monitor"
	for i := 0; i < len(tip) && i < 127; i++ {
		nid.SzTip[i] = uint16(tip[i])
	}
	shellNotifyIconW.Call(NIM_ADD, uintptr(unsafe.Pointer(&nid)))
	logTray("System tray icon created")

	logStartup("Showing main window")
	showWindow.Call(uintptr(mainHwnd), SW_SHOW)
	updateWindow.Call(uintptr(mainHwnd))

	// Show first-run startup dialog if user hasn't made a choice yet
	if !wasStartupDecisionMade() {
		logStartup("First run detected, showing startup dialog")
		wantStartup := showFirstRunStartupDialog(mainHwnd)
		saveStartupDecision(wantStartup)
		logConfig("Startup decision saved: %v", wantStartup)
	}

	// Schedule initial speed test if needed (or periodic verification)
	logStartup("Scheduling speed test if needed")
	scheduleSpeedTestIfNeeded(mainHwnd)

	// Schedule LAN speed test if we have FluxCap peers (after a delay)
	go func() {
		time.Sleep(30 * time.Second) // Wait for peers to be discovered
		scheduleLANSpeedTest(mainHwnd)
	}()

	logTimer("Setting up main timer (1 second interval)")
	lastInBytes, lastOutBytes = getNetworkBytes()
	lastTime = time.Now()
	setTimer.Call(uintptr(mainHwnd), 1, 1000, 0)
	logTimer("Main timer started (ID 1, interval 1000ms)")

	// Start Npcap recheck timer if Npcap is not available
	// This will check every 5 seconds until Npcap is installed
	if !pcapAvailable {
		logTimer("Starting Npcap recheck timer (ID 2, interval 5000ms)")
		setTimer.Call(uintptr(mainHwnd), timerIdNpcapCheck, 5000, 0)
	}

	logStartup("=== FluxCap Initialization Complete ===")
	logStartup("Entering message loop")

	var msg MSG
	for {
		ret, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if ret == 0 {
			logStartup("Received WM_QUIT, exiting message loop")
			break
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}

	logStartup("=== FluxCap Shutting Down ===")
}
