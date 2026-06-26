package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
	"unsafe"
)

// UI loggers - granular categories
var (
	menuLogger   *log.Logger
	windowLogger *log.Logger
	drawLogger   *log.Logger
	inputLogger  *log.Logger
	themeLogger  *log.Logger
)

func initUILogger() {
	menuLogger = log.New(GetSharedLogWriter(), "[MENU] ", log.LstdFlags)
	windowLogger = log.New(GetSharedLogWriter(), "[WINDOW] ", log.LstdFlags)
	drawLogger = log.New(GetSharedLogWriter(), "[DRAW] ", log.LstdFlags)
	inputLogger = log.New(GetSharedLogWriter(), "[INPUT] ", log.LstdFlags)
	themeLogger = log.New(GetSharedLogWriter(), "[THEME] ", log.LstdFlags)
}

// UI-related functions extracted from main.go

// getMiniDimensions returns the dimensions for the mini (collapsed) window
// based on the current dock state
func getMiniDimensions() (int32, int32) {
	if dockState == DOCK_LEFT || dockState == DOCK_RIGHT {
		return MINI_WIDTH_V, MINI_HEIGHT_V // Vertical (tall) for left/right edges
	}
	return MINI_WIDTH_H, MINI_HEIGHT_H // Horizontal (wide) for top/bottom edges
}

// dockToEdge docks the window to the specified edge of the screen
func dockToEdge(hwnd syscall.Handle, direction int) {
	if windowLogger != nil {
		dockNames := map[int]string{
			DOCK_LEFT:   "LEFT",
			DOCK_RIGHT:  "RIGHT",
			DOCK_TOP:    "TOP",
			DOCK_BOTTOM: "BOTTOM",
		}
		windowLogger.Printf("Docking window to %s edge", dockNames[direction])
	}

	screenW, _, _ := getSystemMetrics.Call(SM_CXSCREEN)
	screenH, _, _ := getSystemMetrics.Call(SM_CYSCREEN)

	// Save current expanded state before docking (only when going from expanded to collapsed)
	wasExpanded := dockState == DOCK_NONE
	if wasExpanded {
		normalWindowX = windowX
		normalWindowY = windowY
		normalWindowWidth = windowWidth
		if windowLogger != nil {
			windowLogger.Printf("Saved expanded state - pos: (%d, %d), width: %d", normalWindowX, normalWindowY, normalWindowWidth)
		}
	}

	dockState = direction
	lastDockEdge = direction // Remember for next time

	// Get dimensions based on dock direction
	var miniW, miniH int32
	if direction == DOCK_LEFT || direction == DOCK_RIGHT {
		miniW, miniH = MINI_WIDTH_V, MINI_HEIGHT_V // Vertical (tall) for side edges
	} else {
		miniW, miniH = MINI_WIDTH_H, MINI_HEIGHT_H // Horizontal (wide) for top/bottom
	}

	var newX, newY int32

	// If we have a saved collapsed position and we're coming from expanded state, use it
	if wasExpanded && collapsedX >= 0 && collapsedY >= 0 {
		newX = collapsedX
		newY = collapsedY
		// Adjust Y for edge snapping
		switch direction {
		case DOCK_LEFT:
			newX = 0
		case DOCK_RIGHT:
			newX = int32(screenW) - miniW
		case DOCK_TOP:
			newY = 0
		case DOCK_BOTTOM:
			newY = int32(screenH) - miniH - 48
		}
	} else {
		// Calculate new position based on current position
		switch direction {
		case DOCK_LEFT:
			newX = 0
			newY = windowY
			if newY < 0 {
				newY = 0
			}
			if newY > int32(screenH)-miniH-48 {
				newY = int32(screenH) - miniH - 48
			}
		case DOCK_RIGHT:
			newX = int32(screenW) - miniW
			newY = windowY
			if newY < 0 {
				newY = 0
			}
			if newY > int32(screenH)-miniH-48 {
				newY = int32(screenH) - miniH - 48
			}
		case DOCK_TOP:
			newX = windowX
			newY = 0
			if newX < 0 {
				newX = 0
			}
			if newX > int32(screenW)-miniW {
				newX = int32(screenW) - miniW
			}
		case DOCK_BOTTOM:
			newX = windowX
			newY = int32(screenH) - miniH - 48
			if newX < 0 {
				newX = 0
			}
			if newX > int32(screenW)-miniW {
				newX = int32(screenW) - miniW
			}
		}
	}

	windowX = newX
	windowY = newY
	setWindowPos.Call(uintptr(hwnd), getWindowZOrder(), uintptr(newX), uintptr(newY), uintptr(miniW), uintptr(miniH), 0)

	if windowLogger != nil {
		windowLogger.Printf("Window docked - final pos: (%d, %d), size: %dx%d", newX, newY, miniW, miniH)
	}
}

// snapToNearestEdge snaps the window to the nearest edge of the screen
func snapToNearestEdge(hwnd syscall.Handle) {
	if windowLogger != nil {
		windowLogger.Printf("Snapping window to nearest edge from pos: (%d, %d)", windowX, windowY)
	}

	screenW, _, _ := getSystemMetrics.Call(SM_CXSCREEN)
	screenH, _, _ := getSystemMetrics.Call(SM_CYSCREEN)

	// Use current dimensions for distance calculation
	miniW, miniH := getMiniDimensions()

	// Calculate center point of the widget
	centerX := windowX + miniW/2
	centerY := windowY + miniH/2

	// Calculate distances from center to each edge
	distLeft := centerX
	distRight := int32(screenW) - centerX
	distTop := centerY
	distBottom := int32(screenH) - centerY - 48

	// Find minimum distance
	minDist := distLeft
	edge := DOCK_LEFT

	if distRight < minDist {
		minDist = distRight
		edge = DOCK_RIGHT
	}
	if distTop < minDist {
		minDist = distTop
		edge = DOCK_TOP
	}
	if distBottom < minDist {
		edge = DOCK_BOTTOM
	}

	if windowLogger != nil {
		edgeNames := map[int]string{
			DOCK_LEFT:   "LEFT",
			DOCK_RIGHT:  "RIGHT",
			DOCK_TOP:    "TOP",
			DOCK_BOTTOM: "BOTTOM",
		}
		windowLogger.Printf("Nearest edge: %s (distance: %d)", edgeNames[edge], minDist)
	}

	// Snap to the nearest edge
	dockToEdge(hwnd, edge)

	// Save the new collapsed position
	collapsedX = windowX
	collapsedY = windowY
}

// undock expands the window from collapsed state
func undock(hwnd syscall.Handle) {
	if dockState == DOCK_NONE || dockState == DOCK_SUPER {
		return // Already expanded or in super mode
	}

	if windowLogger != nil {
		windowLogger.Println("Undocking window - expanding from collapsed state")
	}

	dockState = DOCK_NONE

	// Restore normal window state
	if normalWindowWidth > 0 {
		windowX = normalWindowX
		windowY = normalWindowY
		windowWidth = normalWindowWidth
		if windowLogger != nil {
			windowLogger.Printf("Restored window state - pos: (%d, %d), width: %d", windowX, windowY, windowWidth)
		}
	}

	setWindowPos.Call(uintptr(hwnd), getWindowZOrder(), uintptr(windowX), uintptr(windowY), uintptr(windowWidth), WINDOW_HEIGHT, 0)
}

// enterSuperMode transitions from normal expanded to super expanded dashboard view
// Now uses WebView2 for the dashboard UI (like Steam)
func enterSuperMode(hwnd syscall.Handle) {
	if dockState == DOCK_SUPER {
		return // Already in super mode
	}

	if windowLogger != nil {
		windowLogger.Println("Entering super expanded mode (WebView2)")
	}

	// Default width for normal expanded view (same as main.go default)
	defaultWidth := int32(940)

	// Save current state for returning to normal
	preSuperWindowX = windowX
	preSuperWindowY = windowY
	preSuperWindowWidth = windowWidth
	preSuperDockState = dockState

	// If coming from collapsed state, first save normal state
	if dockState != DOCK_NONE && normalWindowWidth > 0 {
		preSuperWindowX = normalWindowX
		preSuperWindowY = normalWindowY
		preSuperWindowWidth = normalWindowWidth
		preSuperDockState = DOCK_NONE
	}

	// Ensure we have a valid width saved
	if preSuperWindowWidth <= 0 {
		preSuperWindowWidth = defaultWidth
	}

	// Ensure we have a valid position saved
	if preSuperWindowX <= 0 && preSuperWindowY <= 0 {
		screenW, _, _ := getSystemMetrics.Call(SM_CXSCREEN)
		screenH, _, _ := getSystemMetrics.Call(SM_CYSCREEN)
		preSuperWindowX = (int32(screenW) - preSuperWindowWidth) / 2
		preSuperWindowY = (int32(screenH) - WINDOW_HEIGHT) / 2
	}

	dockState = DOCK_SUPER

	// Hide main window and launch WebView2 dashboard
	showWindow.Call(uintptr(hwnd), SW_HIDE)

	// Launch WebView2 in a goroutine
	go func() {
		if err := initSuperWebView(); err != nil {
			if windowLogger != nil {
				windowLogger.Printf("WebView2 error: %v, falling back to native", err)
			}
			// Fallback: show main window again
			showWindow.Call(uintptr(hwnd), SW_SHOW)
			dockState = preSuperDockState
			return
		}

		// Run WebView2 (blocks until closed)
		runSuperWebView()

		// WebView2 closed - restore main window
		destroySuperWebView()
		exitSuperMode(hwnd)
		showWindow.Call(uintptr(hwnd), SW_SHOW)
		setForegroundWindow.Call(uintptr(hwnd))
	}()
}

// enterSuperModeNative is the old GDI-based super mode (kept as fallback)
func enterSuperModeNative(hwnd syscall.Handle) {
	if dockState == DOCK_SUPER {
		return
	}

	dockState = DOCK_SUPER

	// Change window style to popup with thick frame (resizable, no title bar)
	currentStyle, _, _ := getWindowLongW.Call(uintptr(hwnd), GWL_STYLE)
	newStyle := (currentStyle &^ WS_OVERLAPPEDWINDOW) | WS_POPUP | WS_THICKFRAME
	setWindowLongW.Call(uintptr(hwnd), GWL_STYLE, newStyle)

	// Remove tool window style so it appears in taskbar
	currentExStyle, _, _ := getWindowLongW.Call(uintptr(hwnd), GWL_EXSTYLE)
	newExStyle := currentExStyle &^ WS_EX_TOOLWINDOW
	setWindowLongW.Call(uintptr(hwnd), GWL_EXSTYLE, newExStyle)

	// Center on screen
	screenW, _, _ := getSystemMetrics.Call(SM_CXSCREEN)
	screenH, _, _ := getSystemMetrics.Call(SM_CYSCREEN)
	newX := (int32(screenW) - superWidth) / 2
	newY := (int32(screenH) - superHeight) / 2

	if newY < 0 {
		newY = 0
	}
	if newY > int32(screenH)-superHeight-48 {
		newY = int32(screenH) - superHeight - 48
	}

	windowX = newX
	windowY = newY

	// Apply changes with frame update
	setWindowPos.Call(uintptr(hwnd), getWindowZOrder(),
		uintptr(newX), uintptr(newY), uintptr(superWidth), uintptr(superHeight),
		SWP_FRAMECHANGED)

	if windowLogger != nil {
		windowLogger.Printf("Super mode - pos: (%d, %d), size: %dx%d", newX, newY, superWidth, superHeight)
	}
}

// exitSuperMode returns from super expanded to normal expanded view
func exitSuperMode(hwnd syscall.Handle) {
	if dockState != DOCK_SUPER {
		return // Not in super mode
	}

	if windowLogger != nil {
		windowLogger.Println("Exiting super expanded mode")
	}

	// Change window style back to popup (borderless)
	currentStyle, _, _ := getWindowLongW.Call(uintptr(hwnd), GWL_STYLE)
	newStyle := (currentStyle &^ WS_OVERLAPPEDWINDOW) | WS_POPUP
	setWindowLongW.Call(uintptr(hwnd), GWL_STYLE, newStyle)

	// Add tool window style back so it doesn't appear in taskbar
	currentExStyle, _, _ := getWindowLongW.Call(uintptr(hwnd), GWL_EXSTYLE)
	newExStyle := currentExStyle | WS_EX_TOOLWINDOW
	setWindowLongW.Call(uintptr(hwnd), GWL_EXSTYLE, newExStyle)

	// Validate pre-super state values - use defaults if invalid
	defaultWidth := int32(940) // Same as main.go default
	if preSuperWindowWidth <= 0 {
		preSuperWindowWidth = defaultWidth
		if windowLogger != nil {
			windowLogger.Printf("Invalid preSuperWindowWidth, using default: %d", defaultWidth)
		}
	}

	// Get screen dimensions for position validation
	screenW, _, _ := getSystemMetrics.Call(SM_CXSCREEN)
	screenH, _, _ := getSystemMetrics.Call(SM_CYSCREEN)

	// Validate position - center on screen if invalid
	if preSuperWindowX <= 0 && preSuperWindowY <= 0 {
		preSuperWindowX = (int32(screenW) - preSuperWindowWidth) / 2
		preSuperWindowY = (int32(screenH) - WINDOW_HEIGHT) / 2
		if windowLogger != nil {
			windowLogger.Printf("Invalid pre-super position, centering window at (%d, %d)", preSuperWindowX, preSuperWindowY)
		}
	}

	// Restore pre-super state
	dockState = preSuperDockState
	if dockState == DOCK_NONE {
		windowX = preSuperWindowX
		windowY = preSuperWindowY
		windowWidth = preSuperWindowWidth
		setWindowPos.Call(uintptr(hwnd), getWindowZOrder(),
			uintptr(windowX), uintptr(windowY), uintptr(windowWidth), WINDOW_HEIGHT,
			SWP_FRAMECHANGED)
	} else {
		// Restore to collapsed state
		normalWindowX = preSuperWindowX
		normalWindowY = preSuperWindowY
		normalWindowWidth = preSuperWindowWidth
		dockToEdge(hwnd, dockState)
	}

	if windowLogger != nil {
		windowLogger.Printf("Restored to state %d - pos: (%d, %d), width: %d", dockState, windowX, windowY, windowWidth)
	}
}

// getThemeIcon returns the icon for the current theme
func getThemeIcon() string {
	if currentTheme == THEME_LIGHT {
		return "☀" // sun for light theme
	}
	return "☾" // moon for dark theme
}

// getAlwaysOnTopIcon returns the icon for always on top state
func getAlwaysOnTopIcon() string {
	if alwaysOnTop {
		return "◉" // filled circle - pinned
	}
	return "○" // empty circle - unpinned
}

// getColorModeIcon returns the icon for color mode (muted vs bright)
func getColorModeIcon() string {
	if useMutedColors {
		return "◐" // half-filled - muted colors
	}
	return "◓" // bright/filled - original colors
}

// getWindowZOrder returns the correct HWND for SetWindowPos based on alwaysOnTop
func getWindowZOrder() uintptr {
	if alwaysOnTop {
		return HWND_TOPMOST
	}
	return HWND_NOTOPMOST
}

// Startup registry management
const startupRegPath = `Software\Microsoft\Windows\CurrentVersion\Run`
const startupValueName = "FluxCap"

// isStartupEnabled checks if FluxCap is configured to start with Windows
func isStartupEnabled() bool {
	var hKey uintptr
	pathPtr, _ := syscall.UTF16PtrFromString(startupRegPath)

	ret, _, _ := regOpenKeyExW.Call(
		HKEY_CURRENT_USER,
		uintptr(unsafe.Pointer(pathPtr)),
		0,
		KEY_READ,
		uintptr(unsafe.Pointer(&hKey)),
	)
	if ret != 0 {
		if menuLogger != nil {
			menuLogger.Println("Error reading startup registry key")
		}
		return false
	}
	defer regCloseKey.Call(hKey)

	valuePtr, _ := syscall.UTF16PtrFromString(startupValueName)
	ret, _, _ = regQueryValueExW.Call(
		hKey,
		uintptr(unsafe.Pointer(valuePtr)),
		0,
		0,
		0,
		0,
	)
	enabled := ret == 0
	if menuLogger != nil {
		menuLogger.Printf("Checked startup enabled status: %v", enabled)
	}
	return enabled
}

// setStartupEnabled enables or disables FluxCap startup with Windows
func setStartupEnabled(enabled bool) error {
	if menuLogger != nil {
		menuLogger.Printf("Setting startup enabled: %v", enabled)
	}

	var hKey uintptr
	pathPtr, _ := syscall.UTF16PtrFromString(startupRegPath)

	ret, _, _ := regOpenKeyExW.Call(
		HKEY_CURRENT_USER,
		uintptr(unsafe.Pointer(pathPtr)),
		0,
		KEY_WRITE,
		uintptr(unsafe.Pointer(&hKey)),
	)
	if ret != 0 {
		err := fmt.Errorf("failed to open registry key: %d", ret)
		if menuLogger != nil {
			menuLogger.Printf("Error setting startup: %v", err)
		}
		return err
	}
	defer regCloseKey.Call(hKey)

	valuePtr, _ := syscall.UTF16PtrFromString(startupValueName)

	if enabled {
		// Get the path to the current executable
		exePath, err := os.Executable()
		if err != nil {
			if menuLogger != nil {
				menuLogger.Printf("Error getting executable path: %v", err)
			}
			return err
		}
		exePathW, _ := syscall.UTF16FromString(exePath)

		ret, _, _ = regSetValueExW.Call(
			hKey,
			uintptr(unsafe.Pointer(valuePtr)),
			0,
			REG_SZ,
			uintptr(unsafe.Pointer(&exePathW[0])),
			uintptr(len(exePathW)*2),
		)
		if ret != 0 {
			err := fmt.Errorf("failed to set registry value: %d", ret)
			if menuLogger != nil {
				menuLogger.Printf("Error setting registry value: %v", err)
			}
			return err
		}
	} else {
		regDeleteValueW.Call(
			hKey,
			uintptr(unsafe.Pointer(valuePtr)),
		)
	}

	if menuLogger != nil {
		menuLogger.Printf("Startup setting saved successfully: %v", enabled)
	}
	return nil
}

// wasStartupDecisionMade checks if user has already made a startup preference decision
func wasStartupDecisionMade() bool {
	val := loadSetting("startup_decision_made")
	return val == "true"
}

// saveStartupDecision saves user's startup preference and marks decision as made
func saveStartupDecision(enabled bool) {
	if menuLogger != nil {
		menuLogger.Printf("Saving startup decision: %v", enabled)
	}
	if enabled {
		setStartupEnabled(true)
	} else {
		setStartupEnabled(false)
	}
	saveSetting("startup_decision_made", "true")
}

// showFirstRunStartupDialog shows a dialog asking user if they want auto-startup
// Returns: true if user wants auto-startup, false otherwise
func showFirstRunStartupDialog(hwnd syscall.Handle) bool {
	if inputLogger != nil {
		inputLogger.Println("Showing first run startup dialog")
	}

	title, _ := syscall.UTF16PtrFromString("FluxCap - Startup Preference")
	message, _ := syscall.UTF16PtrFromString("Would you like FluxCap to start automatically when Windows starts?\n\nYou can change this later from the system tray menu.")

	ret, _, _ := messageBoxW.Call(
		uintptr(hwnd),
		uintptr(unsafe.Pointer(message)),
		uintptr(unsafe.Pointer(title)),
		uintptr(MB_YESNOCANCEL|MB_ICONQUESTION),
	)

	var result bool
	switch ret {
	case 6: // IDYES
		result = true
	case IDNO:
		result = false
	default: // IDCANCEL or other
		result = false
	}

	if inputLogger != nil {
		inputLogger.Printf("First run startup dialog result: %v", result)
	}
	return result
}

// showNpcapInstallDialog shows a dialog explaining Npcap benefits and offering to install
// Returns: true if user wants to install, false if they want to skip
func showNpcapInstallDialog(hwnd syscall.Handle) bool {
	if inputLogger != nil {
		inputLogger.Println("Showing Npcap install dialog")
	}

	title, _ := syscall.UTF16PtrFromString("FluxCap - Enhanced Features Available")
	message, _ := syscall.UTF16PtrFromString("Npcap enables advanced network monitoring features:\n\n• Separate LAN vs Internet traffic tracking\n• More accurate network statistics\n• Free and open source\n\nNpcap is third-party software from npcap.com (the makers of Nmap/Wireshark).\nIt has its own license terms which you will see during installation.\n\nWould you like to download and install Npcap now?")

	ret, _, _ := messageBoxW.Call(
		uintptr(hwnd),
		uintptr(unsafe.Pointer(message)),
		uintptr(unsafe.Pointer(title)),
		uintptr(MB_YESNO|MB_ICONINFORMATION),
	)

	result := ret == 6 // IDYES
	if inputLogger != nil {
		inputLogger.Printf("Npcap install dialog result: %v", result)
	}
	return result
}

// formatTimeValue formats a time value in seconds to a human-readable string

// formatSpeed formats bytes per second to a human-readable string
// formatSpeed formats bytes per second to a human-readable string (in bits per second)
func formatSpeed(bytesPerSec float64) string {
	bitsPerSec := bytesPerSec * 8
	if bitsPerSec < 1000 {
		return fmt.Sprintf("%.1f bps", bitsPerSec)
	} else if bitsPerSec < 1000*1000 {
		return fmt.Sprintf("%.1f Kbps", bitsPerSec/1000)
	} else if bitsPerSec < 1000*1000*1000 {
		return fmt.Sprintf("%.1f Mbps", bitsPerSec/(1000*1000))
	}
	return fmt.Sprintf("%.1f Gbps", bitsPerSec/(1000*1000*1000))
}

// formatSpeedFull formats bytes per second with full precision
// formatSpeedFull formats bytes per second with full precision (in bits per second)
func formatSpeedFull(bytesPerSec float64) string {
	bitsPerSec := bytesPerSec * 8
	if bitsPerSec < 1000 {
		return fmt.Sprintf("%.2f bps", bitsPerSec)
	} else if bitsPerSec < 1000*1000 {
		return fmt.Sprintf("%.2f Kbps", bitsPerSec/1000)
	} else if bitsPerSec < 1000*1000*1000 {
		return fmt.Sprintf("%.2f Mbps", bitsPerSec/(1000*1000))
	}
	return fmt.Sprintf("%.2f Gbps", bitsPerSec/(1000*1000*1000))
}

// formatSpeedShort formats bytes per second with full units (Kbps, Mbps, Gbps)
func formatSpeedShort(bytesPerSec float64) string {
	bitsPerSec := bytesPerSec * 8
	if bitsPerSec < 1000 {
		return fmt.Sprintf("%.0f bps", bitsPerSec)
	} else if bitsPerSec < 1000*1000 {
		return fmt.Sprintf("%.0f Kbps", bitsPerSec/1000)
	} else if bitsPerSec < 1000*1000*1000 {
		return fmt.Sprintf("%.0f Mbps", bitsPerSec/(1000*1000))
	}
	return fmt.Sprintf("%.0f Gbps", bitsPerSec/(1000*1000*1000))
}

// formatSpeedTiny formats bytes per second with minimal units (K, M, G) for tight spaces
func formatSpeedTiny(bytesPerSec float64) string {
	bitsPerSec := bytesPerSec * 8
	if bitsPerSec < 1000 {
		return fmt.Sprintf("%.0f", bitsPerSec)
	} else if bitsPerSec < 1000*1000 {
		return fmt.Sprintf("%.0fK", bitsPerSec/1000)
	} else if bitsPerSec < 1000*1000*1000 {
		return fmt.Sprintf("%.0fM", bitsPerSec/(1000*1000))
	}
	return fmt.Sprintf("%.0fG", bitsPerSec/(1000*1000*1000))
}

// formatSpeedParts returns the numeric value and unit separately for styled display
func formatSpeedParts(bytesPerSec float64) (string, string) {
	bitsPerSec := bytesPerSec * 8
	if bitsPerSec < 1000 {
		return fmt.Sprintf("%.1f", bitsPerSec), "bps"
	} else if bitsPerSec < 1000*1000 {
		return fmt.Sprintf("%.1f", bitsPerSec/1000), "Kbps"
	} else if bitsPerSec < 1000*1000*1000 {
		return fmt.Sprintf("%.1f", bitsPerSec/(1000*1000)), "Mbps"
	}
	return fmt.Sprintf("%.1f", bitsPerSec/(1000*1000*1000)), "Gbps"
}

// drawSegmentedBar draws a segmented activity bar with filled segments based on ratio
// hdc: device context, x,y: position, w,h: dimensions, ratio: 0.0-1.0 fill level
// baseColor: starting color (BGR), toRed: if true, gradient from base to red as ratio increases
func drawSegmentedBar(hdc uintptr, x, y, w, h int32, ratio float64, baseColor uintptr, toRed bool) {
	if ratio > 1.0 {
		ratio = 1.0
	}
	if ratio < 0 {
		ratio = 0
	}

	// Get theme-aware background color
	colors := getThemeColors()
	bgColor := colors.graphBgColor

	// Draw full background first
	bgRect := RECT{x, y, x + w, y + h}
	hBgBrush, _, _ := createSolidBrush.Call(bgColor)
	fillRect.Call(hdc, uintptr(unsafe.Pointer(&bgRect)), hBgBrush)
	deleteObject.Call(hBgBrush)

	// Adaptive segment count based on width - aim for ~2px segments with 1px gaps
	gap := int32(1)
	minSegmentW := int32(2)
	numSegments := w / (minSegmentW + gap)
	if numSegments < 10 {
		numSegments = 10 // Minimum 10 segments
	}
	if numSegments > 50 {
		numSegments = 50 // Maximum 50 segments
	}

	// Calculate actual segment width to fit exactly within bounds
	totalGaps := (numSegments - 1) * gap
	segmentW := (w - totalGaps) / numSegments
	if segmentW < 1 {
		segmentW = 1
		numSegments = w / (segmentW + gap)
		if numSegments < 1 {
			numSegments = 1
		}
	}

	// Calculate how many segments to fill
	filledSegments := int32(float64(numSegments) * ratio)

	// Extract base color components (BGR format)
	baseR := uint8(baseColor & 0xFF)
	baseG := uint8((baseColor >> 8) & 0xFF)
	baseB := uint8((baseColor >> 16) & 0xFF)

	// Only draw filled segments (background already drawn)
	for i := int32(0); i < filledSegments; i++ {
		segX := x + i*(segmentW+gap)
		// Ensure segment doesn't extend beyond bar width
		segEndX := segX + segmentW
		if segEndX > x+w {
			segEndX = x + w
		}
		if segX >= x+w {
			break
		}
		segRect := RECT{segX, y, segEndX, y + h}

		var segColor uintptr
		if toRed {
			// Calculate gradient position within filled portion
			segRatio := float64(i) / float64(numSegments)
			// Blend from base color toward warm red/orange as usage increases
			r := baseR + uint8(float64(200-int(baseR))*segRatio)
			g := uint8(float64(baseG) * (1 - segRatio*0.8))
			b := uint8(float64(baseB) * (1 - segRatio*0.9))
			segColor = uintptr(uint32(r) | uint32(g)<<8 | uint32(b)<<16)
		} else {
			segColor = baseColor
		}

		hBrush, _, _ := createSolidBrush.Call(segColor)
		fillRect.Call(hdc, uintptr(unsafe.Pointer(&segRect)), hBrush)
		deleteObject.Call(hBrush)
	}
}

// Input dialog - native Windows implementation
var (
	inputDialogResult      string
	inputDialogHwnd        syscall.Handle
	inputDialogEditHwnd    syscall.Handle
	inputDialogParentHwnd  syscall.Handle
	inputDialogClassPtr    *uint16
	inputDialogProcPtr     uintptr
	inputDialogInitialized bool
)

const (
	DEFAULT_GUI_FONT = 17
	EM_LIMITTEXT     = 0x00C5
	WM_SETFONT       = 0x0030
)

func initInputDialog() {
	if inputDialogInitialized {
		return
	}
	inputDialogClassPtr = syscall.StringToUTF16Ptr("FluxCapInputDialog")
	inputDialogProcPtr = syscall.NewCallback(inputDialogProc)
	wc := WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(WNDCLASSEXW{})),
		Style:         0x0008, // CS_DBLCLKS
		LpfnWndProc:   inputDialogProcPtr,
		LpszClassName: inputDialogClassPtr,
		HbrBackground: syscall.Handle(16), // COLOR_BTNFACE + 1
	}
	registerClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	inputDialogInitialized = true
}

func showInputDialog(hwnd syscall.Handle, title, prompt, defaultValue string) string {
	if inputLogger != nil {
		inputLogger.Printf("Showing input dialog - title: %s, prompt: %s", title, prompt)
	}

	// Initialize class once
	initInputDialog()

	// Reset state
	inputDialogResult = ""
	inputDialogParentHwnd = hwnd

	// Get screen dimensions for centering
	screenW, _, _ := getSystemMetrics.Call(SM_CXSCREEN)
	screenH, _, _ := getSystemMetrics.Call(SM_CYSCREEN)

	// Increased dimensions for better layout
	dialogW := int32(320)
	dialogH := int32(145)
	dialogX := (int32(screenW) - dialogW) / 2
	dialogY := (int32(screenH) - dialogH) / 2

	// Create dialog window
	hwndDialog, _, _ := createWindowExW.Call(
		WS_EX_TOPMOST|0x00000001, // WS_EX_DLGMODALFRAME
		uintptr(unsafe.Pointer(inputDialogClassPtr)),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(title))),
		0x80000000|0x00C00000|0x00080000, // WS_POPUP | WS_CAPTION | WS_SYSMENU
		uintptr(dialogX), uintptr(dialogY),
		uintptr(dialogW), uintptr(dialogH),
		uintptr(hwnd), 0, 0, 0,
	)
	if hwndDialog == 0 {
		return "" // Window creation failed
	}
	inputDialogHwnd = syscall.Handle(hwndDialog)

	// Get system font for native look
	hFont, _, _ := getStockObject.Call(DEFAULT_GUI_FONT)

	// Create static label for prompt
	labelHwnd, _, _ := createWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("STATIC"))),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(prompt))),
		0x50000000, // WS_CHILD | WS_VISIBLE
		15, 15, uintptr(dialogW-30), 20,
		hwndDialog, 0, 0, 0,
	)
	sendMessageW.Call(labelHwnd, WM_SETFONT, hFont, 1)

	// Create edit control
	editHwnd, _, _ := createWindowExW.Call(
		0x00000200, // WS_EX_CLIENTEDGE
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("EDIT"))),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(defaultValue))),
		0x50010080, // WS_CHILD | WS_VISIBLE | WS_TABSTOP | ES_AUTOHSCROLL
		15, 40, uintptr(dialogW-30), 24,
		hwndDialog, 100, 0, 0,
	)
	inputDialogEditHwnd = syscall.Handle(editHwnd)
	sendMessageW.Call(editHwnd, WM_SETFONT, hFont, 1)
	sendMessageW.Call(editHwnd, EM_LIMITTEXT, 255, 0) // Limit to buffer size

	// Calculate button positions for proper centering
	btnW := int32(85)
	btnH := int32(28)
	btnGap := int32(15)
	totalBtnW := btnW*2 + btnGap
	btnStartX := (dialogW - totalBtnW) / 2

	// Create OK button
	okHwnd, _, _ := createWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("BUTTON"))),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("OK"))),
		0x50010001, // WS_CHILD | WS_VISIBLE | WS_TABSTOP | BS_DEFPUSHBUTTON
		uintptr(btnStartX), 78, uintptr(btnW), uintptr(btnH),
		hwndDialog, IDOK, 0, 0,
	)
	sendMessageW.Call(okHwnd, WM_SETFONT, hFont, 1)

	// Create Cancel button
	cancelHwnd, _, _ := createWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("BUTTON"))),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Cancel"))),
		0x50010000, // WS_CHILD | WS_VISIBLE | WS_TABSTOP
		uintptr(btnStartX+btnW+btnGap), 78, uintptr(btnW), uintptr(btnH),
		hwndDialog, IDCANCEL, 0, 0,
	)
	sendMessageW.Call(cancelHwnd, WM_SETFONT, hFont, 1)

	// Disable parent window for true modal behavior
	enableWindow.Call(uintptr(hwnd), 0)

	// Show dialog and set focus to edit control
	showWindow.Call(hwndDialog, SW_SHOW)
	updateWindow.Call(hwndDialog)
	setFocus.Call(editHwnd)

	// Select all text in edit control
	sendMessageW.Call(editHwnd, 0x00B1, 0, uintptr(0xFFFFFFFF)) // EM_SETSEL

	// Modal message loop with proper keyboard handling
	var msg MSG
	for inputDialogHwnd != 0 {
		ret, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if ret == 0 || int32(ret) == -1 { // 0 = WM_QUIT, -1 = error
			break
		}
		// IsDialogMessage handles Tab, Enter, Escape
		handled, _, _ := isDialogMessageW.Call(hwndDialog, uintptr(unsafe.Pointer(&msg)))
		if handled == 0 {
			translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}

	// Re-enable parent window
	enableWindow.Call(uintptr(hwnd), 1)
	setForegroundWindow.Call(uintptr(hwnd))

	if inputLogger != nil {
		inputLogger.Printf("Input dialog closed - result: %s", inputDialogResult)
	}

	return inputDialogResult
}

func inputDialogProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case 0x0111: // WM_COMMAND
		cmdId := int(wParam & 0xFFFF)
		if cmdId == IDOK {
			// Get text from edit control
			buf := make([]uint16, 256)
			sendMessageW.Call(uintptr(inputDialogEditHwnd), 0x000D, 256, uintptr(unsafe.Pointer(&buf[0]))) // WM_GETTEXT
			inputDialogResult = syscall.UTF16ToString(buf)
			destroyWindow.Call(uintptr(hwnd))
			return 0
		} else if cmdId == IDCANCEL {
			inputDialogResult = "" // Return empty string on cancel
			destroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case WM_DESTROY:
		inputDialogHwnd = 0 // Signal modal loop to exit
		return 0
	case 0x0010: // WM_CLOSE
		inputDialogResult = "" // Treat close as cancel
		destroyWindow.Call(uintptr(hwnd))
		return 0
	}
	ret, _, _ := defWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return ret
}

// showContextMenu displays the right-click context menu
func showContextMenu(hwnd syscall.Handle) {
	if menuLogger != nil {
		menuLogger.Println("Creating context menu")
	}

	var pt POINT
	getCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	menu, _, _ := createPopupMenu.Call()

	// Network info (non-clickable) at top
	peerCount := getPeerCount()
	var netInfo string
	if peerCount > 0 {
		peers := getPeersList()
		var total float64
		for _, p := range peers {
			total += p.DownloadSpeed + p.UploadSpeed
		}
		total += downloadSpeed + uploadSpeed
		netInfo = fmt.Sprintf("Network: %s (%d peers)", formatSpeed(total), peerCount)
	} else {
		netInfo = fmt.Sprintf("Network: %s", formatSpeed(downloadSpeed+uploadSpeed))
	}
	appendMenuW.Call(menu, MF_STRING|0x00000001, 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(netInfo)))) // 0x00000001=1
	peakInfo := fmt.Sprintf("Peak: %s", formatSpeed(getPeakSpeed()))
	appendMenuW.Call(menu, MF_STRING|0x00000001, 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(peakInfo)))) // 0x00000001=1
	appendMenuW.Call(menu, 0x00000800, 0, 0)                                                                     // MF_SEPARATOR

	// Network mode submenu
	netSubmenu, _, _ := createPopupMenu.Call()
	internetFlags := MF_STRING
	lanFlags := MF_STRING
	mixedFlags := MF_STRING

	// Disable Internet/LAN options if Npcap not available
	if !pcapAvailable {
		internetFlags |= 0x00000001
		lanFlags |= 0x00000001
	}

	if networkMode == NET_MODE_INTERNET {
		internetFlags |= MF_CHECKED
	} else if networkMode == NET_MODE_LAN {
		lanFlags |= MF_CHECKED
	} else {
		mixedFlags |= MF_CHECKED
	}

	internetLabel := "Internet Only"
	lanLabel := "LAN Only"
	if !pcapAvailable {
		internetLabel = "Internet Only (requires Npcap)"
		lanLabel = "LAN Only (requires Npcap)"
	}

	appendMenuW.Call(netSubmenu, uintptr(internetFlags), IDM_NET_INTERNET, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(internetLabel))))
	appendMenuW.Call(netSubmenu, uintptr(lanFlags), IDM_NET_LAN, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(lanLabel))))
	appendMenuW.Call(netSubmenu, uintptr(mixedFlags), IDM_NET_MIXED, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Mixed (All)"))))
	// Only show Npcap download option for non-Store builds (Store builds can't install drivers)
	if !pcapAvailable && !isStoreBuild {
		appendMenuW.Call(netSubmenu, 0x00000800, 0, 0) // MF_SEPARATOR
		appendMenuW.Call(netSubmenu, MF_STRING, IDM_INSTALL_NPCAP, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Get Npcap (npcap.com)..."))))
	}
	appendMenuW.Call(menu, MF_STRING|0x00000010, netSubmenu, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Network Mode")))) // MF_POPUP=0x10

	// Start with Windows option (with checkmark if enabled)
	startupFlags := MF_STRING | MF_UNCHECKED
	if isStartupEnabled() {
		startupFlags = MF_STRING | MF_CHECKED
	}
	appendMenuW.Call(menu, uintptr(startupFlags), IDM_STARTUP, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Start with Windows"))))

	// Peer discovery option (with checkmark if enabled)
	peerFlags := MF_STRING | MF_UNCHECKED
	if peersEnabled {
		peerFlags = MF_STRING | MF_CHECKED
	}
	appendMenuW.Call(menu, uintptr(peerFlags), IDM_PEERS, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Enable Peer Discovery"))))

	// Set friendly name option
	nameLabel := "Set My Name..."
	if localFriendlyName != "" {
		nameLabel = fmt.Sprintf("My Name: %s", localFriendlyName)
	}
	appendMenuW.Call(menu, MF_STRING, IDM_SET_NAME, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(nameLabel))))

	// Line capacity submenu
	capSubmenu, _, _ := createPopupMenu.Call()
	// Show current capacity with mode indicator
	downCapLabel := fmt.Sprintf("Download: %s", formatSpeed(maxDownloadCapacity))
	upCapLabel := fmt.Sprintf("Upload: %s", formatSpeed(maxUploadCapacity))
	if userSetDownloadCap > 0 {
		downCapLabel += " (manual)"
	} else {
		downCapLabel += " (auto)"
	}
	if userSetUploadCap > 0 {
		upCapLabel += " (manual)"
	} else {
		upCapLabel += " (auto)"
	}
	appendMenuW.Call(capSubmenu, MF_STRING|0x00000001, 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(downCapLabel))))
	appendMenuW.Call(capSubmenu, MF_STRING|0x00000001, 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(upCapLabel))))
	appendMenuW.Call(capSubmenu, 0x00000800, 0, 0) // Separator
	appendMenuW.Call(capSubmenu, MF_STRING, IDM_LINE_SPEED_TEST, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Test Line Speed..."))))
	appendMenuW.Call(capSubmenu, 0x00000800, 0, 0) // Separator
	appendMenuW.Call(capSubmenu, MF_STRING, IDM_SET_DOWN_CAP, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Set Download Speed..."))))
	appendMenuW.Call(capSubmenu, MF_STRING, IDM_SET_UP_CAP, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Set Upload Speed..."))))
	appendMenuW.Call(capSubmenu, MF_STRING, IDM_RESET_CAPACITY, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Reset to Auto-Learn"))))
	appendMenuW.Call(menu, MF_STRING|0x00000010, capSubmenu, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Line Capacity"))))

	appendMenuW.Call(menu, MF_STRING, IDM_SHOW_LOG, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Show Log"))))
	appendMenuW.Call(menu, MF_STRING, IDM_TERMINAL_MODE, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Terminal Mode"))))
	appendMenuW.Call(menu, 0x00000800, 0, 0) // Separator
	appendMenuW.Call(menu, MF_STRING, IDM_RESET, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Reset to Default"))))
	appendMenuW.Call(menu, MF_STRING, IDM_QUIT, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Quit"))))
	setForegroundWindow.Call(uintptr(hwnd))
	cmd, _, _ := trackPopupMenu.Call(menu, TPM_RIGHTBUTTON|TPM_RETURNCMD, uintptr(pt.X), uintptr(pt.Y), 0, uintptr(hwnd), 0)
	destroyMenu.Call(menu)

	if menuLogger != nil && cmd != 0 {
		menuLogger.Printf("Menu item selected - command ID: %d", cmd)
	}

	if cmd == IDM_STARTUP {
		if menuLogger != nil {
			menuLogger.Println("Menu item clicked: Toggle startup")
		}
		// Toggle startup setting
		newState := !isStartupEnabled()
		setStartupEnabled(newState)
		// Mark decision as made so first-run dialog won't appear again
		saveSetting("startup_decision_made", "true")
	} else if cmd == IDM_PEERS {
		if menuLogger != nil {
			menuLogger.Printf("Menu item clicked: Toggle peer discovery (new state: %v)", !peersEnabled)
		}
		// Toggle peer discovery
		peersEnabled = !peersEnabled
		saveSetting(PEER_ENABLED_KEY, fmt.Sprintf("%v", peersEnabled))
		if peersEnabled && discoveryConn == nil {
			initPeerDiscovery()
		} else if !peersEnabled {
			shutdownPeerDiscovery()
		}
	} else if cmd == IDM_NET_INTERNET {
		if menuLogger != nil {
			menuLogger.Println("Menu item clicked: Set network mode to Internet Only")
		}
		networkMode = NET_MODE_INTERNET
		saveSetting("networkMode", "0")
	} else if cmd == IDM_NET_LAN {
		if menuLogger != nil {
			menuLogger.Println("Menu item clicked: Set network mode to LAN Only")
		}
		networkMode = NET_MODE_LAN
		saveSetting("networkMode", "1")
	} else if cmd == IDM_NET_MIXED {
		if menuLogger != nil {
			menuLogger.Println("Menu item clicked: Set network mode to Mixed")
		}
		networkMode = NET_MODE_MIXED
		saveSetting("networkMode", "2")
	} else if cmd == IDM_INSTALL_NPCAP {
		if menuLogger != nil {
			menuLogger.Println("Menu item clicked: Download Npcap installer")
		}
		// Download and launch Npcap installer
		go func() {
			path, err := downloadNpcapInstaller()
			if err != nil {
				if menuLogger != nil {
					menuLogger.Printf("Error downloading Npcap installer: %v", err)
				}
				messageBoxW.Call(
					uintptr(hwnd),
					uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Failed to download Npcap installer.\n\nPlease visit https://npcap.com to download manually."))),
					uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Download Error"))),
					MB_ICONWARNING,
				)
				return
			}
			launchNpcapInstaller(path)
		}()
	} else if cmd == IDM_SET_NAME {
		if menuLogger != nil {
			menuLogger.Println("Menu item clicked: Set friendly name")
		}
		// Show input dialog for friendly name
		newName := showInputDialog(hwnd, "Set My Name", "Enter a friendly name for this computer:", localFriendlyName)
		if newName != "" && newName != localFriendlyName {
			if menuLogger != nil {
				menuLogger.Printf("Friendly name changed to: %s", newName)
			}
			localFriendlyName = newName
			saveSetting("friendlyName", localFriendlyName)
			// Broadcast new name to peers
			sendDiscoveryMessage("HELLO")
		}
	} else if cmd == IDM_SET_DOWN_CAP {
		if menuLogger != nil {
			menuLogger.Println("Menu item clicked: Set download capacity")
		}
		// Show input dialog for download capacity
		currentMbps := (maxDownloadCapacity * 8) / (1000 * 1000)
		defaultVal := fmt.Sprintf("%.0f", currentMbps)
		result := showInputDialog(hwnd, "Set Download Speed", "Enter your max download speed in Mbps:", defaultVal)
		if result != "" {
			mbps, err := strconv.ParseFloat(result, 64)
			if err == nil && mbps > 0 {
				userSetDownloadCap = (mbps * 1000 * 1000) / 8 // Convert Mbps to bytes/s
				maxDownloadCapacity = userSetDownloadCap
				if menuLogger != nil {
					menuLogger.Printf("Download capacity changed: %.2f Mbps (manual)", mbps)
				}
				saveSetting("userSetDownloadCap", fmt.Sprintf("%f", userSetDownloadCap))
				saveSetting("maxDownloadCapacity", fmt.Sprintf("%f", maxDownloadCapacity))
			}
		}
	} else if cmd == IDM_SET_UP_CAP {
		if menuLogger != nil {
			menuLogger.Println("Menu item clicked: Set upload capacity")
		}
		// Show input dialog for upload capacity
		currentMbps := (maxUploadCapacity * 8) / (1000 * 1000)
		defaultVal := fmt.Sprintf("%.0f", currentMbps)
		result := showInputDialog(hwnd, "Set Upload Speed", "Enter your max upload speed in Mbps:", defaultVal)
		if result != "" {
			mbps, err := strconv.ParseFloat(result, 64)
			if err == nil && mbps > 0 {
				userSetUploadCap = (mbps * 1000 * 1000) / 8 // Convert Mbps to bytes/s
				maxUploadCapacity = userSetUploadCap
				if menuLogger != nil {
					menuLogger.Printf("Upload capacity changed: %.2f Mbps (manual)", mbps)
				}
				saveSetting("userSetUploadCap", fmt.Sprintf("%f", userSetUploadCap))
				saveSetting("maxUploadCapacity", fmt.Sprintf("%f", maxUploadCapacity))
			}
		}
	} else if cmd == IDM_RESET_CAPACITY {
		if menuLogger != nil {
			menuLogger.Println("Menu item clicked: Reset capacity and run speed test")
		}
		// Reset user overrides and run speed test for this gateway
		userSetDownloadCap = 0
		userSetUploadCap = 0
		maxDownloadCapacity = 125000 // Reset to 1 Mbps default
		maxUploadCapacity = 125000
		saveSetting("userSetDownloadCap", "0")
		saveSetting("userSetUploadCap", "0")
		if menuLogger != nil {
			menuLogger.Println("Capacity reset - running speed test for current network")
		}
		// Run speed test to establish new capacity for this gateway
		go runAutoSpeedTest(hwnd)
		messageBoxW.Call(
			uintptr(hwnd),
			uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Capacity reset.\nRunning speed test to calibrate for this network..."))),
			uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Speed Test Started"))),
			MB_ICONINFORMATION,
		)
	} else if cmd == IDM_LINE_SPEED_TEST {
		if menuLogger != nil {
			menuLogger.Println("Menu item clicked: Manual speed test")
		}
		// Run Cloudflare speed test in background - no popups, auto-apply results
		go func() {
			speedTestRunning = true
			speedTestAnimFrame = 0
			setTimer.Call(uintptr(hwnd), timerIdSpeedTestAnim, 50, 0)
			if menuLogger != nil {
				menuLogger.Println("Speed test started (manual)")
			}
			result := runFullSpeedTest(nil)
			speedTestRunning = false
			killTimer.Call(uintptr(hwnd), timerIdSpeedTestAnim)

			if result.Error != nil || result.DownloadSpeed <= 0 {
				if menuLogger != nil {
					menuLogger.Printf("Speed test failed: %v", result.Error)
				}
				return // Silently fail
			}

			if menuLogger != nil {
				menuLogger.Printf("Speed test completed - Download: %s, Upload: %s",
					formatSpeed(result.DownloadSpeed), formatSpeed(result.UploadSpeed))
			}

			// Auto-apply results
			maxDownloadCapacity = result.DownloadSpeed
			maxUploadCapacity = result.UploadSpeed
			if menuLogger != nil {
				menuLogger.Println("Speed test results applied to capacity settings")
			}
			saveSetting("maxDownloadCapacity", fmt.Sprintf("%f", maxDownloadCapacity))
			saveSetting("maxUploadCapacity", fmt.Sprintf("%f", maxUploadCapacity))
		}()
	} else if cmd == IDM_SHOW_LOG {
		if menuLogger != nil {
			menuLogger.Println("Menu item clicked: Show log viewer")
		}
		showLogViewer()
	} else if cmd == IDM_TERMINAL_MODE {
		if menuLogger != nil {
			menuLogger.Println("Menu item clicked: Launch Terminal Mode")
		}
		launchTerminalMode()
	} else if cmd == IDM_RESET {
		if menuLogger != nil {
			menuLogger.Println("Menu item clicked: Reset to default")
		}
		// Confirm before reset
		ret, _, _ := messageBoxW.Call(
			uintptr(hwnd),
			uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("All history and settings will be deleted.\nThe app will quit.\n\nContinue?"))),
			uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Reset to Default"))),
			MB_YESNO|MB_ICONWARNING,
		)
		if ret == IDYES {
			if menuLogger != nil {
				menuLogger.Println("User confirmed reset - deleting all data")
			}
			// Close db and delete file for clean start
			if db != nil {
				db.Close()
				db = nil
			}
			os.Remove(getDBPath())
			// Remove startup registry entry
			setStartupEnabled(false)
			shellNotifyIconW.Call(NIM_DELETE, uintptr(unsafe.Pointer(&nid)))
			postQuitMessage.Call(0)
		}
	} else if cmd == IDM_QUIT {
		if menuLogger != nil {
			menuLogger.Println("Menu item clicked: Quit application")
		}
		saveConfig()
		if db != nil {
			db.Close()
		}
		shellNotifyIconW.Call(NIM_DELETE, uintptr(unsafe.Pointer(&nid)))
		postQuitMessage.Call(0)
	}
}

// showPeerContextMenu shows options for a specific peer
func showPeerContextMenu(hwnd syscall.Handle, peer *PeerInfo) {
	if menuLogger != nil {
		menuLogger.Printf("Creating peer context menu for: %s (%s)", peer.Hostname, peer.IP)
	}

	var pt POINT
	getCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	menu, _, _ := createPopupMenu.Call()

	// Header: Peer Name
	appendMenuW.Call(menu, MF_STRING|0x00000001, 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(peer.Hostname)))) // Grayed
	appendMenuW.Call(menu, 0x00000800, 0, 0)                                                                          // Separator

	// Option: Info
	infoStr := fmt.Sprintf("IP: %s", peer.IP)
	appendMenuW.Call(menu, MF_STRING|0x00000001, 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(infoStr))))

	setForegroundWindow.Call(uintptr(hwnd))
	trackPopupMenu.Call(menu, TPM_RIGHTBUTTON|TPM_RETURNCMD, uintptr(pt.X), uintptr(pt.Y), 0, uintptr(hwnd), 0)
	destroyMenu.Call(menu)
}

// isInResizeZone checks if a point is in the resize zone
func isInResizeZone(x int32) bool {
	return x >= windowWidth-RESIZE_BORDER && x <= windowWidth
}

// Line capacity is now per-gateway and only changes via speed tests
// The old learning code (calculate95thPercentile, updateLineCapacity) has been removed

// needsInitialSpeedTest checks if we should run an initial speed test
func needsInitialSpeedTest() bool {
	// Don't test if user has manually set capacity
	if userSetDownloadCap > 0 || userSetUploadCap > 0 {
		return false
	}
	// Check if we've ever done a speed test
	if val := loadSetting("lastSpeedTestTime"); val != "" {
		return false // Already tested before
	}
	// Check if capacity is still at default (never learned)
	if maxDownloadCapacity <= 125000 && maxUploadCapacity <= 125000 {
		return true // Still at initial 1 Mbps default
	}
	return false
}

// needsPeriodicVerification checks if monthly verification is due
func needsPeriodicVerification() bool {
	// Don't verify if user has manually set capacity
	if userSetDownloadCap > 0 || userSetUploadCap > 0 {
		return false
	}
	if lastSpeedTestTime.IsZero() {
		if val := loadSetting("lastSpeedTestTime"); val != "" {
			if ts, err := strconv.ParseInt(val, 10, 64); err == nil {
				lastSpeedTestTime = time.Unix(ts, 0)
			}
		}
	}
	if lastSpeedTestTime.IsZero() {
		return false // Never tested, will trigger initial test instead
	}
	daysSinceTest := time.Since(lastSpeedTestTime).Hours() / 24
	return daysSinceTest >= float64(speedTestIntervalDays)
}

// runAutoSpeedTest runs an automatic speed test (initial or periodic)
func runAutoSpeedTest(hwnd syscall.Handle) {
	speedTestRunning = true
	speedTestAnimFrame = 0
	// Start fast animation timer (50ms interval)
	setTimer.Call(uintptr(hwnd), timerIdSpeedTestAnim, 50, 0)
	defer func() {
		speedTestRunning = false
		killTimer.Call(uintptr(hwnd), timerIdSpeedTestAnim)
	}()

	if menuLogger != nil {
		menuLogger.Println("Speed test started (full test - download + upload)")
	}
	// Always run full test (both directions) when user clicks to retest
	result := runStreamSpeedTest(10.0, false, nil) // 10 sec each direction

	if result.Error != nil {
		if menuLogger != nil {
			menuLogger.Printf("Automatic speed test failed: %v", result.Error)
		}
		return // Silently fail, will retry later
	}

	if menuLogger != nil {
		menuLogger.Printf("Automatic speed test completed - Download: %s, Upload: %s",
			formatSpeed(result.DownloadSpeed), formatSpeed(result.UploadSpeed))
	}

	// Update timestamp
	lastSpeedTestTime = time.Now()

	// Apply results
	if result.DownloadSpeed > 0 {
		maxDownloadCapacity = result.DownloadSpeed
		if result.UploadSpeed > 0 {
			maxUploadCapacity = result.UploadSpeed
		} else {
			// Fallback estimate if upload failed
			maxUploadCapacity = result.DownloadSpeed * 0.1
		}
	}

	// Save to current gateway
	currentGatewayMu.RLock()
	gateway := currentGateway
	currentGatewayMu.RUnlock()

	if gateway != nil {
		gatewayID := getGatewayIdentifier(gateway)
		cap := &GatewayCapacity{
			GatewayMAC:       gateway.MAC,
			GatewayIP:        gateway.IP,
			SSID:             gateway.SSID,
			DownloadCapacity: maxDownloadCapacity,
			UploadCapacity:   maxUploadCapacity,
			LastSpeedTest:    lastSpeedTestTime,
			LastSeen:         time.Now(),
		}
		saveGatewayCapacity(cap)
		if menuLogger != nil {
			menuLogger.Printf("Saved capacity for gateway %s: Down=%s, Up=%s",
				gatewayID, formatSpeed(maxDownloadCapacity), formatSpeed(maxUploadCapacity))
		}
	} else {
		// No gateway detected, save globally as fallback
		saveSetting("maxDownloadCapacity", fmt.Sprintf("%f", maxDownloadCapacity))
		saveSetting("maxUploadCapacity", fmt.Sprintf("%f", maxUploadCapacity))
		saveSetting("lastSpeedTestTime", fmt.Sprintf("%d", lastSpeedTestTime.Unix()))
		if menuLogger != nil {
			menuLogger.Printf("Saved capacity globally (no gateway): Down=%s, Up=%s",
				formatSpeed(maxDownloadCapacity), formatSpeed(maxUploadCapacity))
		}
	}
}

// showTrayNotification shows a balloon notification from the system tray
func showTrayNotification(title, message string) {
	nidCopy := nid
	nidCopy.UFlags |= NIF_INFO
	nidCopy.DwInfoFlags = NIIF_INFO

	for i := 0; i < len(title) && i < 63; i++ {
		nidCopy.SzInfoTitle[i] = uint16(title[i])
	}
	for i := 0; i < len(message) && i < 255; i++ {
		nidCopy.SzInfo[i] = uint16(message[i])
	}

	shellNotifyIconW.Call(NIM_MODIFY, uintptr(unsafe.Pointer(&nidCopy)))
}

// scheduleSpeedTestIfNeeded checks and schedules initial or periodic speed test
func scheduleSpeedTestIfNeeded(hwnd syscall.Handle) {
	if needsInitialSpeedTest() {
		if menuLogger != nil {
			menuLogger.Printf("Scheduling initial speed test (delay: %d seconds)", speedTestDelaySec)
		}
		// Schedule initial test after delay
		setTimer.Call(uintptr(hwnd), timerIdSpeedTest, uintptr(speedTestDelaySec*1000), 0)
	} else if needsPeriodicVerification() {
		if menuLogger != nil {
			menuLogger.Println("Scheduling periodic speed test verification (delay: 5 seconds)")
		}
		// Schedule periodic verification after short delay
		setTimer.Call(uintptr(hwnd), timerIdSpeedTest, 5000, 0) // 5 seconds
	}
}

// launchTerminalMode opens a new terminal window with the CLI version of FluxCap
func launchTerminalMode() {
	// Get the path to the current executable
	exePath, err := os.Executable()
	if err != nil {
		if menuLogger != nil {
			menuLogger.Printf("Error getting executable path: %v", err)
		}
		return
	}

	if menuLogger != nil {
		menuLogger.Printf("Executable path: %s", exePath)
	}

	// CLI binary should be in the same directory as fluxcap-cli.exe
	exeDir := filepath.Dir(exePath)
	cliPath := filepath.Join(exeDir, "fluxcap-cli.exe")

	if menuLogger != nil {
		menuLogger.Printf("Looking for CLI at: %s", cliPath)
	}

	// Check if CLI binary exists
	if _, err := os.Stat(cliPath); os.IsNotExist(err) {
		if menuLogger != nil {
			menuLogger.Printf("CLI binary not found at: %s", cliPath)
		}
		messageBoxW.Call(
			0,
			uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Terminal Mode binary (fluxcap-cli.exe) not found.\n\nPlease ensure it's in the same directory as FluxCap."))),
			uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Terminal Mode"))),
			MB_ICONWARNING,
		)
		return
	}

	// Try Windows Terminal first, fall back to cmd.exe
	var cmd *exec.Cmd
	var cmdDesc string

	// Check if Windows Terminal (wt.exe) is available
	wtPath := os.Getenv("LOCALAPPDATA") + "\\Microsoft\\WindowsApps\\wt.exe"
	if _, err := os.Stat(wtPath); err == nil {
		// Use Windows Terminal - run cmd /k to keep terminal open if CLI crashes
		cmd = exec.Command(wtPath, "--title", "FluxCap Terminal", "cmd.exe", "/k", cliPath)
		cmdDesc = fmt.Sprintf("wt.exe --title \"FluxCap Terminal\" cmd.exe /k \"%s\"", cliPath)
	} else {
		// Fall back to cmd.exe with /k to keep window open
		cmd = exec.Command("cmd.exe", "/c", "start", "\"FluxCap Terminal\"", "cmd.exe", "/k", cliPath)
		cmdDesc = fmt.Sprintf("cmd.exe /c start \"FluxCap Terminal\" cmd.exe /k \"%s\"", cliPath)
	}

	if menuLogger != nil {
		menuLogger.Printf("Running command: %s", cmdDesc)
	}

	// Don't hide - we want to see errors
	cmd.SysProcAttr = &syscall.SysProcAttr{}

	if err := cmd.Start(); err != nil {
		if menuLogger != nil {
			menuLogger.Printf("Error launching terminal mode: %v", err)
		}
		messageBoxW.Call(
			0,
			uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Failed to launch Terminal Mode.\n\nError: "+err.Error()))),
			uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Terminal Mode"))),
			MB_ICONWARNING,
		)
		return
	}

	if menuLogger != nil {
		menuLogger.Println("Terminal Mode launched successfully")
	}
}
