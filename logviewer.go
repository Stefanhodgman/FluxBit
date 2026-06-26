package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Log buffer for the log viewer
var (
	logBuffer         []string
	logBufferMu       sync.Mutex
	logBufferMax      = 500 // Max lines to keep
	logViewerHwnd     syscall.Handle
	logEditHwnd       uintptr
	logClearBtnHwnd   uintptr
	logAutoScrollCb   uintptr
	logCopyBtnHwnd    uintptr
	logSelectAllHwnd  uintptr
	logDeselectAllHwnd uintptr
	autoScrollEnabled = true       // Auto-scroll is enabled by default
	sharedLogWriter   *LogWriter   // Global shared log writer
	darkBgBrush       uintptr      // Brush for dark background
	darkTextColor     uintptr      // Color for light text
	logviewLogger     *LogWriter   // Logger for log viewer operations
	bufferLogger      *LogWriter   // Logger for buffer operations
	filterCheckboxes  []uintptr    // Handles for filter checkboxes
	logFilterMu       sync.RWMutex // Mutex for filter state
	richEditDll       *syscall.DLL // RichEdit library
)

// Clipboard functions
var (
	openClipboard    = user32.NewProc("OpenClipboard")
	closeClipboard   = user32.NewProc("CloseClipboard")
	emptyClipboard   = user32.NewProc("EmptyClipboard")
	setClipboardData = user32.NewProc("SetClipboardData")
	globalAlloc      = kernel32.NewProc("GlobalAlloc")
	globalLock       = kernel32.NewProc("GlobalLock")
	globalUnlock     = kernel32.NewProc("GlobalUnlock")
)

const (
	CF_UNICODETEXT = 13
	GMEM_MOVEABLE  = 0x0002
)

// Category colors (BGR format for Windows)
var categoryColors = map[string]uint32{
	"NETWORK":   0x00FF9900, // Orange
	"PEERS":     0x0000CC00, // Green
	"ARP":       0x0000CCCC, // Yellow
	"SPEEDTEST": 0x00FF00FF, // Magenta
	"UI":        0x00FFCC00, // Cyan
	"MAIN":      0x00AAAAAA, // Gray
	"PEER":      0x0066FF66, // Light Green
	"MULTICAST": 0x009999FF, // Light Red
	"CAPTURE":   0x00CC9900, // Teal
	"BANDWIDTH": 0x00FF6699, // Pink
	"INTERFACE": 0x0099CCFF, // Light Orange
	"DISCOVERY": 0x0000FF99, // Spring Green
	"WINDOW":    0x00CCCC00, // Light Cyan
	"DRAW":      0x00CC66FF, // Light Magenta
	"TRAY":      0x006699CC, // Brown
	"STARTUP":   0x0066FFCC, // Aquamarine
	"TIMER":     0x00AAAAFF, // Light Coral
	"MENU":      0x00FFAA66, // Sky Blue
	"INPUT":     0x0099FF99, // Pale Green
	"THEME":     0x00FF99CC, // Light Purple
	"CONFIG":    0x00CCFFCC, // Honeydew
	"LOGVIEW":   0x00888888, // Dark Gray
	"BUFFER":    0x00888888, // Dark Gray
	"DATABASE":  0x0066CCFF, // Light Orange
	"STATS":     0x00CCFF99, // Light Lime
}

// Log category filter states (all enabled by default)
var logFilters = map[string]bool{
	"MAIN":      true,
	"UI":        true,
	"NETWORK":   true,
	"PEERS":     true,
	"LOGVIEW":   true,
	"BUFFER":    true,
	"SPEEDTEST": true,
	"CAPTURE":   true,
	"BANDWIDTH": true,
	"INTERFACE": true,
	"DISCOVERY": true,
	"PEER":      true,
	"MULTICAST": true,
	"ARP":       true,
	"MENU":      true,
	"WINDOW":    true,
	"DRAW":      true,
	"INPUT":     true,
	"THEME":     true,
	"STARTUP":   true,
	"TIMER":     true,
	"TRAY":      true,
	"DATABASE":  true,
	"CONFIG":    true,
	"STATS":     true,
}

// Ordered list of filter categories for UI display
var logFilterCategories = []string{
	// Row 1 - Core
	"NETWORK", "PEERS", "ARP", "SPEEDTEST", "UI", "MAIN", "PEER",
	// Row 2 - Subsystems
	"MULTICAST", "CAPTURE", "BANDWIDTH", "INTERFACE", "DISCOVERY", "WINDOW", "DRAW",
	// Row 3 - Misc
	"TRAY", "STARTUP", "TIMER", "MENU", "INPUT", "THEME", "CONFIG",
}

// LogWriter is a custom io.Writer that writes to stdout and the log buffer
type LogWriter struct {
	prefix string
}

// NewLogWriter creates a new LogWriter with the given prefix
func NewLogWriter(prefix string) *LogWriter {
	return &LogWriter{prefix: prefix}
}

// GetSharedLogWriter returns the global shared log writer, creating it if needed
func GetSharedLogWriter() *LogWriter {
	if sharedLogWriter == nil {
		sharedLogWriter = NewLogWriter("")
		// Initialize logger variables
		logviewLogger = NewLogWriter("[LOGVIEW]")
		bufferLogger = NewLogWriter("[BUFFER]")
		// Add initialization message for debugging
		logBufferMu.Lock()
		logBuffer = append(logBuffer, "=== Log Viewer Initialized ===")
		logBufferMu.Unlock()
	}
	return sharedLogWriter
}

// Write implements io.Writer - writes to stdout and log buffer with improved formatting
func (lw *LogWriter) Write(p []byte) (n int, err error) {
	// Write to stdout (but don't let stdout errors prevent log buffer updates)
	_, _ = os.Stdout.Write(p)

	// Process and format the log message (strip trailing newline for cleaner display)
	message := strings.TrimRight(string(p), "\r\n")
	if message == "" {
		return len(p), nil
	}

	// Format the log entry for better readability and consistency
	formattedMessage := formatLogEntry(message)

	logBufferMu.Lock()
	logBuffer = append(logBuffer, formattedMessage)
	if len(logBuffer) > logBufferMax {
		// Trim old entries silently (don't log - causes infinite recursion)
		logBuffer = logBuffer[len(logBuffer)-logBufferMax:]
	}
	logBufferMu.Unlock()

	// Update log viewer if open
	if logEditHwnd != 0 {
		updateLogViewer(formattedMessage)
	}

	// Always report success for the log buffer write
	return len(p), nil
}

// CreateMultiWriter creates an io.Writer that writes to multiple destinations
func CreateMultiWriter(writers ...io.Writer) io.Writer {
	return io.MultiWriter(writers...)
}

// formatLogEntry formats a log entry for better readability
// Adds timestamps if missing, ensures consistent spacing, and handles long lines
func formatLogEntry(message string) string {
	if message == "" {
		return ""
	}

	// Maximum line length before truncation (prevents UI issues with very long lines)
	const maxLineLength = 200

	// Check if message already has a timestamp (format: YYYY/MM/DD HH:MM:SS or HH:MM:SS)
	hasTimestamp := false
	if len(message) > 19 {
		// Check for standard log format with date (YYYY/MM/DD HH:MM:SS)
		if message[4] == '/' && message[7] == '/' && message[10] == ' ' &&
			message[13] == ':' && message[16] == ':' {
			hasTimestamp = true
		}
	}
	if !hasTimestamp && len(message) > 8 {
		// Check for time-only format (HH:MM:SS)
		if message[2] == ':' && message[5] == ':' {
			hasTimestamp = true
		}
	}

	// Extract prefix if present (e.g., [MAIN], [UI], [NETWORK], [PEERS])
	var prefix string
	var content string
	if strings.HasPrefix(message, "[") {
		endIdx := strings.Index(message, "]")
		if endIdx > 0 && endIdx < 20 {
			prefix = message[:endIdx+1]
			content = strings.TrimSpace(message[endIdx+1:])
		} else {
			content = message
		}
	} else {
		content = message
	}

	// Pad prefix to ensure consistent alignment (creates clean columns)
	if prefix != "" {
		// All prefixes padded to 12-character width for alignment
		switch prefix {
		// Main categories
		case "[MAIN]":
			prefix = "[MAIN]      "
		case "[UI]":
			prefix = "[UI]        "
		case "[NETWORK]":
			prefix = "[NETWORK]   "
		case "[PEERS]":
			prefix = "[PEERS]     "
		// Log viewer
		case "[LOGVIEW]":
			prefix = "[LOGVIEW]   "
		case "[BUFFER]":
			prefix = "[BUFFER]    "
		// Network granular
		case "[SPEEDTEST]":
			prefix = "[SPEEDTEST] "
		case "[CAPTURE]":
			prefix = "[CAPTURE]   "
		case "[BANDWIDTH]":
			prefix = "[BANDWIDTH] "
		case "[INTERFACE]":
			prefix = "[INTERFACE] "
		// Peers granular
		case "[DISCOVERY]":
			prefix = "[DISCOVERY] "
		case "[PEER]":
			prefix = "[PEER]      "
		case "[MULTICAST]":
			prefix = "[MULTICAST] "
		case "[ARP]":
			prefix = "[ARP]       "
		// UI granular
		case "[MENU]":
			prefix = "[MENU]      "
		case "[WINDOW]":
			prefix = "[WINDOW]    "
		case "[DRAW]":
			prefix = "[DRAW]      "
		case "[INPUT]":
			prefix = "[INPUT]     "
		case "[THEME]":
			prefix = "[THEME]     "
		// Main granular
		case "[STARTUP]":
			prefix = "[STARTUP]   "
		case "[TIMER]":
			prefix = "[TIMER]     "
		case "[TRAY]":
			prefix = "[TRAY]      "
		case "[DATABASE]":
			prefix = "[DATABASE]  "
		case "[CONFIG]":
			prefix = "[CONFIG]    "
		case "[STATS]":
			prefix = "[STATS]     "
		default:
			// Pad any other prefix to 12 chars for consistency
			if len(prefix) < 12 {
				prefix = prefix + strings.Repeat(" ", 12-len(prefix))
			}
		}
	}

	// Add timestamp if not already present
	var timestamp string
	if !hasTimestamp {
		timestamp = time.Now().Format("15:04:05") + " "
	}

	// Reconstruct the formatted message
	var formatted string
	if prefix != "" {
		formatted = prefix + " " + timestamp + content
	} else {
		formatted = timestamp + content
	}

	// Truncate long lines gracefully with ellipsis to prevent UI issues
	if len(formatted) > maxLineLength {
		formatted = formatted[:maxLineLength-3] + "..."
	}

	return formatted
}

// shouldShowLogEntry checks if a log entry should be displayed based on filter settings
func shouldShowLogEntry(message string) bool {
	// Check if any filter is disabled (user is actively filtering)
	logFilterMu.RLock()
	allEnabled := true
	for _, cat := range logFilterCategories {
		if !logFilters[cat] {
			allEnabled = false
			break
		}
	}
	logFilterMu.RUnlock()

	// Extract the category from the message (e.g., "[NETWORK]" -> "NETWORK")
	if !strings.HasPrefix(message, "[") {
		return allEnabled // Only show uncategorized entries if all filters enabled
	}

	endIdx := strings.Index(message, "]")
	if endIdx <= 1 || endIdx > 15 {
		return allEnabled // Invalid format, only show if all filters enabled
	}

	category := message[1:endIdx]

	// Check if category is in the UI filter list
	inFilterList := false
	for _, cat := range logFilterCategories {
		if cat == category {
			inFilterList = true
			break
		}
	}

	// If not in filter list, only show when all filters are enabled
	if !inFilterList {
		return allEnabled
	}

	logFilterMu.RLock()
	enabled := logFilters[category]
	logFilterMu.RUnlock()

	return enabled
}

// refreshLogViewer reloads all log entries with current filter settings
func refreshLogViewer() {
	if logEditHwnd == 0 {
		return
	}

	// Copy buffer under lock to avoid holding lock during filtering/UI ops
	logBufferMu.Lock()
	bufferCopy := make([]string, len(logBuffer))
	copy(bufferCopy, logBuffer)
	logBufferMu.Unlock()

	// Clear the control first
	emptyText := syscall.StringToUTF16Ptr("")
	sendMessageW.Call(logEditHwnd, WM_SETTEXT, 0, uintptr(unsafe.Pointer(emptyText)))

	// Filter and append each line with color
	hasEntries := false
	for _, line := range bufferCopy {
		if shouldShowLogEntry(line) {
			appendColoredLine(line)
			hasEntries = true
		}
	}
	if !hasEntries {
		appendColoredLine("[No matching log entries]")
	}

	// Scroll to bottom
	if autoScrollEnabled {
		sendMessageW.Call(logEditHwnd, EM_SETSEL, uintptr(0xFFFFFFFF), uintptr(0xFFFFFFFF))
		sendMessageW.Call(logEditHwnd, EM_SCROLLCARET, 0, 0)
	}
}

// Windows constants for log viewer edit control
const (
	ES_MULTILINE     = 0x0004
	ES_AUTOVSCROLL   = 0x0040
	ES_READONLY      = 0x0800
	WM_SETTEXT       = 0x000C
	WM_CTLCOLOREDIT  = 0x0133
	EM_SETSEL        = 0x00B1
	EM_REPLACESEL    = 0x00C2
	EM_SCROLLCARET   = 0x00B7
	EM_LINESCROLL    = 0x00B6
	EM_GETLINECOUNT  = 0x00BA
	BM_GETCHECK      = 0x00F0
	BM_SETCHECK      = 0x00F1
	BST_CHECKED      = 0x0001
	BST_UNCHECKED    = 0x0000
	BS_AUTOCHECKBOX  = 0x0003

	// RichEdit constants
	EM_SETCHARFORMAT  = 0x0444
	EM_SETBKGNDCOLOR  = 0x0443
	EM_GETTEXTLENGTHEX = 0x045F
	SCF_SELECTION     = 0x0001
	CFM_COLOR         = 0x40000000
	CFE_AUTOCOLOR     = 0x40000000
)

// CHARFORMAT2W structure for RichEdit text formatting
type CHARFORMAT2W struct {
	cbSize          uint32
	dwMask          uint32
	dwEffects       uint32
	yHeight         int32
	yOffset         int32
	crTextColor     uint32
	bCharSet        byte
	bPitchAndFamily byte
	szFaceName      [32]uint16
	wWeight         uint16
	sSpacing        int16
	crBackColor     uint32
	lcid            uint32
	dwReserved      uint32
	sStyle          int16
	wKerning        uint16
	bUnderlineType  byte
	bAnimation      byte
	bRevAuthor      byte
	bReserved1      byte
}

// getColorForLine returns the color for a log line based on its category
func getColorForLine(line string) uint32 {
	if !strings.HasPrefix(line, "[") {
		return COLOR_TEXT_LIGHT
	}
	endIdx := strings.Index(line, "]")
	if endIdx <= 1 || endIdx > 15 {
		return COLOR_TEXT_LIGHT
	}
	category := line[1:endIdx]
	if color, ok := categoryColors[category]; ok {
		return color
	}
	return COLOR_TEXT_LIGHT
}

// appendColoredLine appends a colored line to the RichEdit control
func appendColoredLine(line string) {
	if logEditHwnd == 0 {
		return
	}

	// Move to end
	sendMessageW.Call(logEditHwnd, EM_SETSEL, uintptr(0xFFFFFFFF), uintptr(0xFFFFFFFF))

	// Set color for this line
	color := getColorForLine(line)
	cf := CHARFORMAT2W{
		cbSize:      uint32(unsafe.Sizeof(CHARFORMAT2W{})),
		dwMask:      CFM_COLOR,
		crTextColor: color,
	}
	sendMessageW.Call(logEditHwnd, EM_SETCHARFORMAT, SCF_SELECTION, uintptr(unsafe.Pointer(&cf)))

	// Append text
	textWithNewline := line + "\r\n"
	textPtr := syscall.StringToUTF16Ptr(textWithNewline)
	sendMessageW.Call(logEditHwnd, EM_REPLACESEL, 0, uintptr(unsafe.Pointer(textPtr)))
}

// loadRichEdit loads the RichEdit library
func loadRichEdit() {
	if richEditDll != nil {
		return
	}
	// Try msftedit.dll first (RichEdit 4.1), then riched20.dll (RichEdit 2.0/3.0)
	richEditDll, _ = syscall.LoadDLL("msftedit.dll")
	if richEditDll == nil {
		richEditDll, _ = syscall.LoadDLL("riched20.dll")
	}
}

// Control IDs for log viewer controls
const (
	ID_CLEAR_BTN     = 1001
	ID_AUTOSCROLL_CB = 1002
	ID_COPY_BTN      = 1003
	ID_SELECT_ALL    = 1004
	ID_DESELECT_ALL  = 1005
	ID_FILTER_BASE   = 1100 // Filter checkboxes start at 1100
)

// Dark theme colors (RGB format for Windows GDI)
const (
	COLOR_BG_DARK    = 0x001E1E1E // Dark gray background (RGB: 30, 30, 30)
	COLOR_TEXT_LIGHT = 0x00E0E0E0 // Light gray text (RGB: 224, 224, 224)
)

// AppendLog adds a log entry to the buffer and updates the viewer if open
// This function now uses formatLogEntry for consistent formatting
func AppendLog(prefix, message string) {
	// Create the raw log entry with prefix
	rawEntry := fmt.Sprintf("[%s] %s", prefix, message)

	// Format it using the same formatting logic as Write()
	formattedEntry := formatLogEntry(rawEntry)

	logBufferMu.Lock()
	logBuffer = append(logBuffer, formattedEntry)
	if len(logBuffer) > logBufferMax {
		// Trim old entries silently (don't log - causes infinite recursion)
		logBuffer = logBuffer[len(logBuffer)-logBufferMax:]
	}
	logBufferMu.Unlock()

	// Update log viewer if open
	if logEditHwnd != 0 {
		updateLogViewer(formattedEntry)
	}
}

// updateLogViewer appends new colored text to the RichEdit control
func updateLogViewer(text string) {
	if logEditHwnd == 0 {
		return
	}

	// Check if this entry should be shown based on filter settings
	if !shouldShowLogEntry(text) {
		return
	}

	// Append colored line
	appendColoredLine(text)

	// Auto-scroll to the caret position if auto-scroll is enabled
	if autoScrollEnabled {
		sendMessageW.Call(logEditHwnd, EM_SCROLLCARET, 0, 0)
	}
}

// clearLogViewer clears the log buffer and display
func clearLogViewer() {
	logBufferMu.Lock()
	entryCount := len(logBuffer)
	logBuffer = nil
	logBufferMu.Unlock()

	if logEditHwnd != 0 {
		emptyText := syscall.StringToUTF16Ptr("")
		sendMessageW.Call(logEditHwnd, WM_SETTEXT, 0, uintptr(unsafe.Pointer(emptyText)))
	}

	// Log the clear operation
	if logviewLogger != nil {
		fmt.Fprintf(logviewLogger, "Clear button clicked: cleared %d log entries\n", entryCount)
	}
}

// copyLogsToClipboard copies the current filtered log content to clipboard
func copyLogsToClipboard() {
	// Get filtered log content
	logBufferMu.Lock()
	bufferCopy := make([]string, len(logBuffer))
	copy(bufferCopy, logBuffer)
	logBufferMu.Unlock()

	var lines []string
	for _, line := range bufferCopy {
		if shouldShowLogEntry(line) {
			lines = append(lines, line)
		}
	}

	if len(lines) == 0 {
		return
	}

	text := strings.Join(lines, "\r\n")
	textUTF16 := syscall.StringToUTF16(text)

	// Allocate global memory
	size := len(textUTF16) * 2
	hMem, _, _ := globalAlloc.Call(GMEM_MOVEABLE, uintptr(size))
	if hMem == 0 {
		return
	}

	// Lock and copy
	ptr, _, _ := globalLock.Call(hMem)
	if ptr == 0 {
		return
	}

	for i, c := range textUTF16 {
		*(*uint16)(unsafe.Pointer(ptr + uintptr(i*2))) = c
	}
	globalUnlock.Call(hMem)

	// Set clipboard
	openClipboard.Call(uintptr(logViewerHwnd))
	emptyClipboard.Call()
	setClipboardData.Call(CF_UNICODETEXT, hMem)
	closeClipboard.Call()
}

// selectAllFilters enables all filter checkboxes
func selectAllFilters() {
	logFilterMu.Lock()
	for _, cat := range logFilterCategories {
		logFilters[cat] = true
	}
	logFilterMu.Unlock()

	// Update checkboxes
	for _, cbHwnd := range filterCheckboxes {
		sendMessageW.Call(cbHwnd, BM_SETCHECK, BST_CHECKED, 0)
	}

	refreshLogViewer()
}

// deselectAllFilters disables all filter checkboxes
func deselectAllFilters() {
	logFilterMu.Lock()
	for _, cat := range logFilterCategories {
		logFilters[cat] = false
	}
	logFilterMu.Unlock()

	// Update checkboxes
	for _, cbHwnd := range filterCheckboxes {
		sendMessageW.Call(cbHwnd, BM_SETCHECK, BST_UNCHECKED, 0)
	}

	refreshLogViewer()
}

// showLogViewer creates and shows the log viewer window
func showLogViewer() {
	if logViewerHwnd != 0 {
		// Already open, just bring to front
		showWindow.Call(uintptr(logViewerHwnd), SW_SHOW)
		setForegroundWindow.Call(uintptr(logViewerHwnd))
		if logviewLogger != nil {
			fmt.Fprintf(logviewLogger, "Log viewer window brought to front (already open)\n")
		}
		return
	}

	// Register window class for log viewer
	className := syscall.StringToUTF16Ptr("FluxCapLogViewer")

	// Create dark background brush and set text color
	if darkBgBrush == 0 {
		darkBgBrush, _, _ = createSolidBrush.Call(COLOR_BG_DARK)
		darkTextColor = COLOR_TEXT_LIGHT
	}

	wc := WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(WNDCLASSEXW{})),
		Style:         0,
		LpfnWndProc:   syscall.NewCallback(logViewerWndProc),
		LpszClassName: className,
		HCursor:       syscall.Handle(hArrowCursor),
		HbrBackground: syscall.Handle(darkBgBrush),
	}
	registerClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	// Get screen size for positioning
	screenW, _, _ := getSystemMetrics.Call(SM_CXSCREEN)
	screenH, _, _ := getSystemMetrics.Call(SM_CYSCREEN)

	// Create window (620x520, bottom-right corner) - larger for three rows of filters
	logW := int32(620)
	logH := int32(520)
	logX := int32(screenW) - logW - 50
	logY := int32(screenH) - logH - 100

	// Set extended style based on alwaysOnTop setting
	exStyle := uintptr(WS_EX_TOOLWINDOW)
	if alwaysOnTop {
		exStyle |= WS_EX_TOPMOST
	}

	hwndPtr, _, _ := createWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("FluxCap - Activity Log"))),
		WS_POPUP|WS_CAPTION|WS_SYSMENU|WS_THICKFRAME|WS_VISIBLE,
		uintptr(logX), uintptr(logY),
		uintptr(logW), uintptr(logH),
		0, 0, 0, 0,
	)
	logViewerHwnd = syscall.Handle(hwndPtr)

	btnClass := syscall.StringToUTF16Ptr("BUTTON")

	// Create filter checkboxes at the top (three rows, 7 per row)
	filterCheckboxes = nil
	cbWidth := int32(80)
	cbHeight := int32(18)
	cbPerRow := 7
	for i, category := range logFilterCategories {
		row := i / cbPerRow
		col := i % cbPerRow
		xPos := int32(8) + int32(col)*(cbWidth+4)
		yPos := int32(8) + int32(row)*(cbHeight+2)

		cbHwnd, _, _ := createWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(btnClass)),
			uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(category))),
			WS_CHILD|WS_VISIBLE|BS_AUTOCHECKBOX,
			uintptr(xPos), uintptr(yPos),
			uintptr(cbWidth), uintptr(cbHeight),
			uintptr(logViewerHwnd),
			uintptr(ID_FILTER_BASE+i), 0, 0,
		)
		filterCheckboxes = append(filterCheckboxes, cbHwnd)

		// Set checked based on current filter state
		logFilterMu.RLock()
		if logFilters[category] {
			sendMessageW.Call(cbHwnd, BM_SETCHECK, BST_CHECKED, 0)
		}
		logFilterMu.RUnlock()
	}

	// Load RichEdit library and create RichEdit control
	loadRichEdit()
	filterRowsHeight := int32(70) // 3 rows of filters + padding

	// Try RICHEDIT50W first (msftedit.dll), fallback to RichEdit20W (riched20.dll)
	richEditClass := syscall.StringToUTF16Ptr("RICHEDIT50W")
	editHwnd, _, _ := createWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(richEditClass)),
		0,
		WS_CHILD|WS_VISIBLE|WS_VSCROLL|ES_MULTILINE|ES_AUTOVSCROLL|ES_READONLY,
		8, uintptr(filterRowsHeight),
		uintptr(logW-16), uintptr(logH-filterRowsHeight-40),
		uintptr(logViewerHwnd),
		0, 0, 0,
	)
	if editHwnd == 0 {
		// Fallback to RichEdit20W
		richEditClass = syscall.StringToUTF16Ptr("RichEdit20W")
		editHwnd, _, _ = createWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(richEditClass)),
			0,
			WS_CHILD|WS_VISIBLE|WS_VSCROLL|ES_MULTILINE|ES_AUTOVSCROLL|ES_READONLY,
			8, uintptr(filterRowsHeight),
			uintptr(logW-16), uintptr(logH-filterRowsHeight-40),
			uintptr(logViewerHwnd),
			0, 0, 0,
		)
	}
	logEditHwnd = editHwnd

	// Set dark background color for RichEdit
	sendMessageW.Call(logEditHwnd, EM_SETBKGNDCOLOR, 0, COLOR_BG_DARK)

	// Create auto-scroll checkbox
	checkboxHwnd, _, _ := createWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(btnClass)),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Auto-scroll"))),
		WS_CHILD|WS_VISIBLE|BS_AUTOCHECKBOX,
		8, uintptr(logH-32),
		100, 20,
		uintptr(logViewerHwnd),
		ID_AUTOSCROLL_CB, 0, 0,
	)
	logAutoScrollCb = checkboxHwnd

	// Set checkbox as checked by default
	sendMessageW.Call(logAutoScrollCb, BM_SETCHECK, BST_CHECKED, 0)

	// Create Clear button
	clearBtnHwnd, _, _ := createWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(btnClass)),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Clear"))),
		WS_CHILD|WS_VISIBLE|WS_TABSTOP,
		115, uintptr(logH-32),
		50, 20,
		uintptr(logViewerHwnd),
		ID_CLEAR_BTN, 0, 0,
	)
	logClearBtnHwnd = clearBtnHwnd

	// Create Copy button
	copyBtnHwnd, _, _ := createWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(btnClass)),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Copy"))),
		WS_CHILD|WS_VISIBLE|WS_TABSTOP,
		170, uintptr(logH-32),
		50, 20,
		uintptr(logViewerHwnd),
		ID_COPY_BTN, 0, 0,
	)
	logCopyBtnHwnd = copyBtnHwnd

	// Create Select All button
	selectAllHwnd, _, _ := createWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(btnClass)),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("All"))),
		WS_CHILD|WS_VISIBLE|WS_TABSTOP,
		230, uintptr(logH-32),
		40, 20,
		uintptr(logViewerHwnd),
		ID_SELECT_ALL, 0, 0,
	)
	logSelectAllHwnd = selectAllHwnd

	// Create Deselect All button
	deselectAllHwnd, _, _ := createWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(btnClass)),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("None"))),
		WS_CHILD|WS_VISIBLE|WS_TABSTOP,
		275, uintptr(logH-32),
		45, 20,
		uintptr(logViewerHwnd),
		ID_DESELECT_ALL, 0, 0,
	)
	logDeselectAllHwnd = deselectAllHwnd

	// Set monospace font for edit control - try Cascadia Code first, fallback to Consolas
	hFont, _, _ := createFontW.Call(
		uintptr(16), 0, 0, 0, 400, 0, 0, 0, 0, 0, 0, 5, 0, // Quality=5 for better rendering
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Cascadia Code"))),
	)
	if hFont == 0 {
		hFont, _, _ = createFontW.Call(
			uintptr(16), 0, 0, 0, 400, 0, 0, 0, 0, 0, 0, 5, 0,
			uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Consolas"))),
		)
	}
	sendMessageW.Call(logEditHwnd, WM_SETFONT, hFont, 1)

	// Set font for controls
	hControlFont, _, _ := createFontW.Call(
		uintptr(14), 0, 0, 0, 400, 0, 0, 0, 0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Segoe UI"))),
	)
	sendMessageW.Call(logAutoScrollCb, WM_SETFONT, hControlFont, 1)
	sendMessageW.Call(logClearBtnHwnd, WM_SETFONT, hControlFont, 1)
	sendMessageW.Call(logCopyBtnHwnd, WM_SETFONT, hControlFont, 1)
	sendMessageW.Call(logSelectAllHwnd, WM_SETFONT, hControlFont, 1)
	sendMessageW.Call(logDeselectAllHwnd, WM_SETFONT, hControlFont, 1)

	// Set font for filter checkboxes
	for _, cbHwnd := range filterCheckboxes {
		sendMessageW.Call(cbHwnd, WM_SETFONT, hControlFont, 1)
	}

	// Populate with existing log entries (filtered, colored)
	// Copy buffer under lock to avoid holding lock during filtering
	logBufferMu.Lock()
	bufferCopy := make([]string, len(logBuffer))
	copy(bufferCopy, logBuffer)
	logBufferMu.Unlock()

	// Filter and append each line with color
	hasEntries := false
	for _, line := range bufferCopy {
		if shouldShowLogEntry(line) {
			appendColoredLine(line)
			hasEntries = true
		}
	}
	if !hasEntries {
		appendColoredLine("[No matching log entries]")
	}

	// Scroll to bottom
	if autoScrollEnabled {
		sendMessageW.Call(logEditHwnd, EM_SETSEL, uintptr(0xFFFFFFFF), uintptr(0xFFFFFFFF))
		sendMessageW.Call(logEditHwnd, EM_SCROLLCARET, 0, 0)
	}

	// Log the window opening
	if logviewLogger != nil {
		logBufferMu.Lock()
		bufferSize := len(logBuffer)
		logBufferMu.Unlock()
		fmt.Fprintf(logviewLogger, "Log viewer window opened (loaded %d entries)\n", bufferSize)
	}
}

// logViewerWndProc handles messages for the log viewer window
func logViewerWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case WM_COMMAND:
		// Handle button clicks
		cmdID := int(wParam & 0xFFFF)
		if cmdID == ID_CLEAR_BTN {
			clearLogViewer()
			return 0
		} else if cmdID == ID_COPY_BTN {
			copyLogsToClipboard()
			return 0
		} else if cmdID == ID_SELECT_ALL {
			selectAllFilters()
			return 0
		} else if cmdID == ID_DESELECT_ALL {
			deselectAllFilters()
			return 0
		} else if cmdID == ID_AUTOSCROLL_CB {
			// Toggle auto-scroll state
			checkState, _, _ := sendMessageW.Call(logAutoScrollCb, BM_GETCHECK, 0, 0)
			autoScrollEnabled = (checkState == BST_CHECKED)
			return 0
		} else if cmdID >= ID_FILTER_BASE && cmdID < ID_FILTER_BASE+len(logFilterCategories) {
			// Handle filter checkbox toggle
			filterIdx := cmdID - ID_FILTER_BASE
			if filterIdx >= 0 && filterIdx < len(filterCheckboxes) {
				category := logFilterCategories[filterIdx]
				checkState, _, _ := sendMessageW.Call(filterCheckboxes[filterIdx], BM_GETCHECK, 0, 0)
				enabled := (checkState == BST_CHECKED)

				logFilterMu.Lock()
				logFilters[category] = enabled
				logFilterMu.Unlock()

				// Refresh the log viewer with updated filter
				refreshLogViewer()
			}
			return 0
		}

	case WM_SIZE:
		// Resize controls to fill window
		width := int32(lParam & 0xFFFF)
		height := int32((lParam >> 16) & 0xFFFF)
		filterRowsHeight := int32(70) // 3 rows of filters + padding

		// Resize edit control (below filters, above bottom controls)
		if logEditHwnd != 0 {
			setWindowPos.Call(logEditHwnd, 0, 8, uintptr(filterRowsHeight),
				uintptr(width-16), uintptr(height-filterRowsHeight-40), 0)
		}

		// Reposition bottom controls
		if logAutoScrollCb != 0 {
			setWindowPos.Call(logAutoScrollCb, 0, 8, uintptr(height-32), 100, 20, 0)
		}
		if logClearBtnHwnd != 0 {
			setWindowPos.Call(logClearBtnHwnd, 0, 115, uintptr(height-32), 50, 20, 0)
		}
		if logCopyBtnHwnd != 0 {
			setWindowPos.Call(logCopyBtnHwnd, 0, 170, uintptr(height-32), 50, 20, 0)
		}
		if logSelectAllHwnd != 0 {
			setWindowPos.Call(logSelectAllHwnd, 0, 230, uintptr(height-32), 40, 20, 0)
		}
		if logDeselectAllHwnd != 0 {
			setWindowPos.Call(logDeselectAllHwnd, 0, 275, uintptr(height-32), 45, 20, 0)
		}
		return 0

	case WM_GETMINMAXINFO:
		// Set minimum window size
		if lParam != 0 {
			mmi := (*MINMAXINFO)(unsafe.Pointer(lParam))
			mmi.PtMinTrackSize.X = 620 // Minimum width for filter checkboxes
			mmi.PtMinTrackSize.Y = 350 // Minimum height
		}
		return 0

	case WM_CTLCOLOREDIT:
		// Set dark theme colors for edit control
		hdc := wParam
		// Set text color to light gray
		setTextColor.Call(hdc, COLOR_TEXT_LIGHT)
		// Set background mode to opaque and color to dark gray
		setBkMode.Call(hdc, 2) // OPAQUE = 2
		setBkColor.Call(hdc, COLOR_BG_DARK)
		// Return brush for background
		return darkBgBrush

	case WM_CLOSE:
		// Hide instead of destroy
		showWindow.Call(uintptr(hwnd), SW_HIDE)
		// Log the window close
		if logviewLogger != nil {
			fmt.Fprintf(logviewLogger, "Log viewer window closed (hidden)\n")
		}
		return 0

	case WM_DESTROY:
		logViewerHwnd = 0
		logEditHwnd = 0
		logClearBtnHwnd = 0
		logAutoScrollCb = 0
		// Log the window destruction
		if logviewLogger != nil {
			fmt.Fprintf(logviewLogger, "Log viewer window destroyed\n")
		}
		return 0
	}

	ret, _, _ := defWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return ret
}

// hideLogViewer hides the log viewer window
func hideLogViewer() {
	if logViewerHwnd != 0 {
		showWindow.Call(uintptr(logViewerHwnd), SW_HIDE)
	}
}

// updateLogViewerTopmost updates the log viewer's always-on-top state
func updateLogViewerTopmost() {
	if logViewerHwnd == 0 {
		return
	}
	var zOrder uintptr
	if alwaysOnTop {
		zOrder = HWND_TOPMOST
	} else {
		zOrder = HWND_NOTOPMOST
	}
	setWindowPos.Call(uintptr(logViewerHwnd), zOrder, 0, 0, 0, 0, 0x0001|0x0002) // SWP_NOMOVE | SWP_NOSIZE
}

// isLogViewerVisible returns true if the log viewer is visible
func isLogViewerVisible() bool {
	if logViewerHwnd == 0 {
		return false
	}
	ret, _, _ := isWindowVisible.Call(uintptr(logViewerHwnd))
	return ret != 0
}
