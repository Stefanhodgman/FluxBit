package main

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

// formatTimeAgo returns a human-readable "time ago" string
func formatTimeAgo(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	d := time.Since(t)
	if d < time.Minute {
		return "just now"
	} else if d < time.Hour {
		mins := int(d.Minutes())
		if mins == 1 {
			return "1 min ago"
		}
		return fmt.Sprintf("%d mins ago", mins)
	} else if d < 24*time.Hour {
		hours := int(d.Hours())
		if hours == 1 {
			return "1 hour ago"
		}
		return fmt.Sprintf("%d hours ago", hours)
	}
	days := int(d.Hours() / 24)
	if days == 1 {
		return "1 day ago"
	}
	return fmt.Sprintf("%d days ago", days)
}

// formatCapacityShort formats capacity in Mbps (short form)
func formatCapacityShort(bytesPerSec float64) string {
	mbps := bytesPerSec * 8 / 1000000
	if mbps < 1 {
		return fmt.Sprintf("%.1f", mbps)
	} else if mbps < 100 {
		return fmt.Sprintf("%.0f", mbps)
	}
	return fmt.Sprintf("%.0f", mbps)
}

// drawSuperExpandedView draws the super expanded dashboard layout
func drawSuperExpandedView(hdc uintptr, width, height int32) {
	colors := getThemeColors()

	// Fill background
	bgRect := RECT{0, 0, width, height}
	hBgBrush, _, _ := createSolidBrush.Call(colors.bgColor)
	fillRect.Call(hdc, uintptr(unsafe.Pointer(&bgRect)), hBgBrush)
	deleteObject.Call(hBgBrush)

	// Layout constants
	padding := int32(8)
	headerH := int32(32)

	// Draw header
	drawSuperHeader(hdc, width, headerH, colors)

	// Content area
	contentY := headerH + padding
	contentH := height - headerH - padding*2
	contentW := width - padding*2

	// Three-column layout for wider windows, two-column for narrower
	if width >= 1100 {
		drawThreeColumnLayout(hdc, padding, contentY, contentW, contentH, colors)
	} else if width >= 800 {
		drawTwoColumnLayout(hdc, padding, contentY, contentW, contentH, colors)
	} else {
		// Single column - just show graph
		drawSuperGraph(hdc, padding, contentY, contentW, contentH, colors)
	}
}

// drawThreeColumnLayout - Graph | Speed+Stats | Peers+Network
func drawThreeColumnLayout(hdc uintptr, x, y, w, h int32, colors ThemeColors) {
	gap := int32(8)

	// Column widths: 50% | 25% | 25%
	col1W := w * 50 / 100
	col2W := w * 25 / 100
	col3W := w - col1W - col2W - gap*2

	col1X := x
	col2X := x + col1W + gap
	col3X := col2X + col2W + gap

	// Column 1: Graph (full height)
	drawSuperGraph(hdc, col1X, y, col1W, h, colors)

	// Column 2: Speed panel (top 55%) + Stats panel (bottom 45%)
	speedH := h * 55 / 100
	statsH := h - speedH - gap
	drawSuperSpeedPanel(hdc, col2X, y, col2W, speedH, colors)
	drawSuperStatsPanel(hdc, col2X, y+speedH+gap, col2W, statsH, colors)

	// Column 3: Network info (top 35%) + Peers (bottom 65%)
	networkH := h * 35 / 100
	peersH := h - networkH - gap
	drawSuperNetworkPanel(hdc, col3X, y, col3W, networkH, colors)
	drawSuperPeersPanel(hdc, col3X, y+networkH+gap, col3W, peersH, colors)
}

// drawTwoColumnLayout - Graph | Info panels stacked
func drawTwoColumnLayout(hdc uintptr, x, y, w, h int32, colors ThemeColors) {
	gap := int32(8)

	// 60% graph, 40% panels
	col1W := w * 60 / 100
	col2W := w - col1W - gap

	// Column 1: Graph
	drawSuperGraph(hdc, x, y, col1W, h, colors)

	// Column 2: Stacked panels
	col2X := x + col1W + gap
	panelH := (h - gap*3) / 4

	drawSuperSpeedPanel(hdc, col2X, y, col2W, panelH, colors)
	drawSuperStatsPanel(hdc, col2X, y+panelH+gap, col2W, panelH, colors)
	drawSuperNetworkPanel(hdc, col2X, y+panelH*2+gap*2, col2W, panelH, colors)
	drawSuperPeersPanel(hdc, col2X, y+panelH*3+gap*3, col2W, panelH, colors)
}

// drawSuperHeader draws the header bar
func drawSuperHeader(hdc uintptr, width, height int32, colors ThemeColors) {
	// Header background
	headerRect := RECT{0, 0, width, height}
	hHeaderBrush, _, _ := createSolidBrush.Call(colors.graphBgColor)
	fillRect.Call(hdc, uintptr(unsafe.Pointer(&headerRect)), hHeaderBrush)
	deleteObject.Call(hHeaderBrush)

	// Bottom border
	hPen, _, _ := createPen.Call(PS_SOLID, 1, colors.textDim)
	oldPen, _, _ := selectObject.Call(hdc, hPen)
	moveToEx.Call(hdc, 0, uintptr(height-1), 0)
	lineTo.Call(hdc, uintptr(width), uintptr(height-1))
	selectObject.Call(hdc, oldPen)
	deleteObject.Call(hPen)

	setBkMode.Call(hdc, TRANSPARENT)

	// Title
	selectObject.Call(hdc, hFontLarge)
	setTextColor.Call(hdc, colors.textPrimary)
	titleRect := RECT{12, 0, 180, height}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("FluxBit Dashboard"))),
		17, uintptr(unsafe.Pointer(&titleRect)), DT_LEFT|DT_VCENTER|DT_SINGLELINE)

	// Status indicators in center
	selectObject.Call(hdc, hFontSmall)

	// Npcap status
	npcapX := int32(200)
	if pcapAvailable {
		setTextColor.Call(hdc, 0x00AA00) // Green
		npcapLabel := "● Npcap Active"
		npcapRect := RECT{npcapX, 0, npcapX + 100, height}
		drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(npcapLabel))),
			uintptr(len(npcapLabel)), uintptr(unsafe.Pointer(&npcapRect)), DT_LEFT|DT_VCENTER|DT_SINGLELINE)
	} else {
		setTextColor.Call(hdc, colors.textDim)
		npcapLabel := "○ Npcap Off"
		npcapRect := RECT{npcapX, 0, npcapX + 100, height}
		drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(npcapLabel))),
			uintptr(len(npcapLabel)), uintptr(unsafe.Pointer(&npcapRect)), DT_LEFT|DT_VCENTER|DT_SINGLELINE)
	}

	// Time range in center
	setTextColor.Call(hdc, colors.textDim)
	var rangeLabel string
	switch {
	case timeZoomFactor >= 10080:
		rangeLabel = "7 days"
	case timeZoomFactor >= 1440:
		rangeLabel = "24 hours"
	case timeZoomFactor >= 60:
		rangeLabel = "1 hour"
	default:
		rangeLabel = "1 minute"
	}
	rangeStr := fmt.Sprintf("View: %s • Scroll to zoom", rangeLabel)
	rangeRect := RECT{width/2 - 100, 0, width/2 + 100, height}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(rangeStr))),
		uintptr(len(rangeStr)), uintptr(unsafe.Pointer(&rangeRect)), DT_CENTER|DT_VCENTER|DT_SINGLELINE)

	// Collapse button
	btnW := int32(70)
	btnH := int32(22)
	btnX := width - btnW - 10
	btnY := (height - btnH) / 2
	drawButton(hdc, btnX, btnY, btnW, btnH, "Collapse", colors)
}

// drawButton draws a simple button
func drawButton(hdc uintptr, x, y, w, h int32, text string, colors ThemeColors) {
	// Background
	btnRect := RECT{x, y, x + w, y + h}
	hBtnBrush, _, _ := createSolidBrush.Call(colors.bgColor)
	fillRect.Call(hdc, uintptr(unsafe.Pointer(&btnRect)), hBtnBrush)
	deleteObject.Call(hBtnBrush)

	// Border
	hPen, _, _ := createPen.Call(PS_SOLID, 1, colors.textDim)
	oldPen, _, _ := selectObject.Call(hdc, hPen)
	moveToEx.Call(hdc, uintptr(x), uintptr(y), 0)
	lineTo.Call(hdc, uintptr(x+w-1), uintptr(y))
	lineTo.Call(hdc, uintptr(x+w-1), uintptr(y+h-1))
	lineTo.Call(hdc, uintptr(x), uintptr(y+h-1))
	lineTo.Call(hdc, uintptr(x), uintptr(y))
	selectObject.Call(hdc, oldPen)
	deleteObject.Call(hPen)

	// Text
	selectObject.Call(hdc, hFontSmall)
	setTextColor.Call(hdc, colors.textSecondary)
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(text))),
		uintptr(len(text)), uintptr(unsafe.Pointer(&btnRect)), DT_CENTER|DT_VCENTER|DT_SINGLELINE)
}

// drawSuperGraph draws the main bandwidth graph with axes
func drawSuperGraph(hdc uintptr, x, y, w, h int32, colors ThemeColors) {
	drawPanelWithTitle(hdc, x, y, w, h, "BANDWIDTH GRAPH", colors)

	// Legend
	legendX := x + 130
	legendY := y + 5
	selectObject.Call(hdc, hFontSmall)

	setTextColor.Call(hdc, colors.downloadColor)
	downLegend := "● Download"
	downRect := RECT{legendX, legendY, legendX + 80, legendY + 14}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(downLegend))),
		uintptr(len(downLegend)), uintptr(unsafe.Pointer(&downRect)), DT_LEFT|DT_SINGLELINE)

	setTextColor.Call(hdc, colors.uploadColor)
	upLegend := "● Upload"
	upRect := RECT{legendX + 85, legendY, legendX + 160, legendY + 14}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(upLegend))),
		uintptr(len(upLegend)), uintptr(unsafe.Pointer(&upRect)), DT_LEFT|DT_SINGLELINE)

	// Graph area
	graphX := x + 45
	graphY := y + 22
	graphW := w - 55
	graphH := h - 42

	// Y-axis labels
	drawYAxisLabels(hdc, x + 5, graphY, graphH, colors)

	// Grid lines
	drawGridLines(hdc, graphX, graphY, graphW, graphH, colors)

	// Actual graph
	drawGraph(hdc, graphX, graphY, graphW, graphH)

	// X-axis time labels
	drawXAxisLabels(hdc, graphX, graphY+graphH+2, graphW, colors)
}

// drawYAxisLabels draws Y-axis speed labels
func drawYAxisLabels(hdc uintptr, x, y, h int32, colors ThemeColors) {
	downCap, upCap := getEffectiveCapacity()
	maxCap := downCap
	if upCap > maxCap {
		maxCap = upCap
	}
	if maxCap <= 0 {
		maxCap = 125000000 // Default 1 Gbps
	}

	setBkMode.Call(hdc, TRANSPARENT)
	selectObject.Call(hdc, hFontSmall)
	setTextColor.Call(hdc, colors.textDim)

	// Labels at 100%, 50%, 0%
	labels := []struct {
		pct   float64
		label string
	}{
		{1.0, formatCapacityShort(maxCap)},
		{0.5, formatCapacityShort(maxCap * 0.5)},
		{0.0, "0"},
	}

	for _, l := range labels {
		labelY := y + int32(float64(h)*(1.0-l.pct))
		rect := RECT{x, labelY - 6, x + 38, labelY + 6}
		drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(l.label))),
			uintptr(len(l.label)), uintptr(unsafe.Pointer(&rect)), DT_RIGHT|DT_VCENTER|DT_SINGLELINE)
	}

	// Unit label
	unitRect := RECT{x, y - 14, x + 38, y}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Mbps"))),
		4, uintptr(unsafe.Pointer(&unitRect)), DT_RIGHT|DT_SINGLELINE)
}

// drawXAxisLabels draws X-axis time labels
func drawXAxisLabels(hdc uintptr, x, y, w int32, colors ThemeColors) {
	setBkMode.Call(hdc, TRANSPARENT)
	selectObject.Call(hdc, hFontSmall)
	setTextColor.Call(hdc, colors.textDim)

	// "now" on left
	nowRect := RECT{x, y, x + 30, y + 14}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("now"))),
		3, uintptr(unsafe.Pointer(&nowRect)), DT_LEFT|DT_SINGLELINE)

	// Time ago on right
	var agoLabel string
	switch {
	case timeZoomFactor >= 10080:
		agoLabel = "7d ago"
	case timeZoomFactor >= 1440:
		agoLabel = "24h ago"
	case timeZoomFactor >= 60:
		agoLabel = "1h ago"
	default:
		agoLabel = "1m ago"
	}
	agoRect := RECT{x + w - 50, y, x + w, y + 14}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(agoLabel))),
		uintptr(len(agoLabel)), uintptr(unsafe.Pointer(&agoRect)), DT_RIGHT|DT_SINGLELINE)
}

// drawGridLines draws graph grid
func drawGridLines(hdc uintptr, x, y, w, h int32, colors ThemeColors) {
	hPen, _, _ := createPen.Call(PS_SOLID, 1, colors.textDim)
	oldPen, _, _ := selectObject.Call(hdc, hPen)

	// Horizontal at 50%
	midY := y + h/2
	moveToEx.Call(hdc, uintptr(x), uintptr(midY), 0)
	lineTo.Call(hdc, uintptr(x+w), uintptr(midY))

	// Vertical divisions
	for i := int32(1); i <= 4; i++ {
		lineX := x + (w * i / 5)
		moveToEx.Call(hdc, uintptr(lineX), uintptr(y), 0)
		lineTo.Call(hdc, uintptr(lineX), uintptr(y+h))
	}

	selectObject.Call(hdc, oldPen)
	deleteObject.Call(hPen)
}

// drawSuperSpeedPanel draws current speeds with gauges
func drawSuperSpeedPanel(hdc uintptr, x, y, w, h int32, colors ThemeColors) {
	drawPanelWithTitle(hdc, x, y, w, h, "CURRENT SPEED", colors)

	contentY := y + 20
	contentH := h - 24
	halfH := contentH / 2

	// Download section
	drawSpeedGauge(hdc, x+8, contentY, w-16, halfH-4, "DOWNLOAD", displayDownloadSpeed,
		lanDownloadSpeed, inetDownloadSpeed, colors.downloadColor, colors)

	// Upload section
	drawSpeedGauge(hdc, x+8, contentY+halfH, w-16, halfH-4, "UPLOAD", displayUploadSpeed,
		lanUploadSpeed, inetUploadSpeed, colors.uploadColor, colors)
}

// drawSpeedGauge draws a speed display with breakdown
func drawSpeedGauge(hdc uintptr, x, y, w, h int32, label string, total, lan, inet float64, color uintptr, colors ThemeColors) {
	setBkMode.Call(hdc, TRANSPARENT)

	// Label
	selectObject.Call(hdc, hFontSmall)
	setTextColor.Call(hdc, color)
	labelRect := RECT{x, y, x + 80, y + 14}
	fullLabel := "↓ " + label
	if label == "UPLOAD" {
		fullLabel = "↑ " + label
	}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(fullLabel))),
		uintptr(len(fullLabel)), uintptr(unsafe.Pointer(&labelRect)), DT_LEFT|DT_SINGLELINE)

	// Main speed value
	selectObject.Call(hdc, hFontXLarge)
	speedStr := formatSpeed(total)
	speedRect := RECT{x, y + 14, x + w, y + 36}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(speedStr))),
		uintptr(len(speedStr)), uintptr(unsafe.Pointer(&speedRect)), DT_LEFT|DT_SINGLELINE)

	// Progress bar
	downCap, upCap := getEffectiveCapacity()
	cap := downCap
	if label == "UPLOAD" {
		cap = upCap
	}
	barY := y + 38
	barH := int32(4)
	drawProgressBar(hdc, x, barY, w, barH, total, cap, color, colors)

	// LAN/Internet breakdown (if Npcap)
	if pcapAvailable && h > 55 {
		breakdownY := barY + barH + 4
		selectObject.Call(hdc, hFontSmall)
		setTextColor.Call(hdc, colors.textDim)

		lanStr := fmt.Sprintf("LAN: %s", formatSpeed(lan))
		lanRect := RECT{x, breakdownY, x + w/2, breakdownY + 12}
		drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(lanStr))),
			uintptr(len(lanStr)), uintptr(unsafe.Pointer(&lanRect)), DT_LEFT|DT_SINGLELINE)

		inetStr := fmt.Sprintf("Net: %s", formatSpeed(inet))
		inetRect := RECT{x + w/2, breakdownY, x + w, breakdownY + 12}
		drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(inetStr))),
			uintptr(len(inetStr)), uintptr(unsafe.Pointer(&inetRect)), DT_LEFT|DT_SINGLELINE)
	}
}

// drawProgressBar draws a horizontal progress bar
func drawProgressBar(hdc uintptr, x, y, w, h int32, current, capacity float64, color uintptr, colors ThemeColors) {
	// Track
	trackRect := RECT{x, y, x + w, y + h}
	hTrackBrush, _, _ := createSolidBrush.Call(colors.bgColor)
	fillRect.Call(hdc, uintptr(unsafe.Pointer(&trackRect)), hTrackBrush)
	deleteObject.Call(hTrackBrush)

	if capacity <= 0 {
		return
	}

	// Fill
	pct := current / capacity
	if pct > 1.0 {
		pct = 1.0
	}
	fillW := int32(float64(w) * pct)
	if fillW > 0 {
		fillRectData := RECT{x, y, x + fillW, y + h}
		hFillBrush, _, _ := createSolidBrush.Call(color)
		fillRect.Call(hdc, uintptr(unsafe.Pointer(&fillRectData)), hFillBrush)
		deleteObject.Call(hFillBrush)
	}
}

// drawSuperStatsPanel draws statistics
func drawSuperStatsPanel(hdc uintptr, x, y, w, h int32, colors ThemeColors) {
	drawPanelWithTitle(hdc, x, y, w, h, "STATISTICS", colors)

	contentY := y + 20
	lineH := int32(16)
	colW := (w - 16) / 2

	setBkMode.Call(hdc, TRANSPARENT)
	selectObject.Call(hdc, hFontSmall)

	// Row 1: Peak speeds
	setTextColor.Call(hdc, colors.textDim)
	peak1Rect := RECT{x + 8, contentY, x + 8 + colW, contentY + lineH}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Peak ↓"))),
		6, uintptr(unsafe.Pointer(&peak1Rect)), DT_LEFT|DT_SINGLELINE)

	peak2Rect := RECT{x + 8 + colW, contentY, x + w - 8, contentY + lineH}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Peak ↑"))),
		6, uintptr(unsafe.Pointer(&peak2Rect)), DT_LEFT|DT_SINGLELINE)

	// Row 2: Peak values
	contentY += lineH
	setTextColor.Call(hdc, colors.downloadColor)
	peakDownVal := formatSpeed(peakDown1Hour)
	peakDown1Rect := RECT{x + 8, contentY, x + 8 + colW, contentY + lineH}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(peakDownVal))),
		uintptr(len(peakDownVal)), uintptr(unsafe.Pointer(&peakDown1Rect)), DT_LEFT|DT_SINGLELINE)

	setTextColor.Call(hdc, colors.uploadColor)
	peakUpVal := formatSpeed(peakUp1Hour)
	peakUp1Rect := RECT{x + 8 + colW, contentY, x + w - 8, contentY + lineH}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(peakUpVal))),
		uintptr(len(peakUpVal)), uintptr(unsafe.Pointer(&peakUp1Rect)), DT_LEFT|DT_SINGLELINE)

	// Row 3: Average labels
	contentY += lineH + 4
	setTextColor.Call(hdc, colors.textDim)
	avg1Rect := RECT{x + 8, contentY, x + 8 + colW, contentY + lineH}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Avg ↓"))),
		5, uintptr(unsafe.Pointer(&avg1Rect)), DT_LEFT|DT_SINGLELINE)

	avg2Rect := RECT{x + 8 + colW, contentY, x + w - 8, contentY + lineH}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Avg ↑"))),
		5, uintptr(unsafe.Pointer(&avg2Rect)), DT_LEFT|DT_SINGLELINE)

	// Row 4: Average values
	contentY += lineH
	var avgDown, avgUp float64
	if accumCount1Hour > 0 {
		avgDown = accumDown1Hour / float64(accumCount1Hour)
		avgUp = accumUp1Hour / float64(accumCount1Hour)
	}

	setTextColor.Call(hdc, colors.downloadColor)
	avgDownVal := formatSpeed(avgDown)
	avgDown1Rect := RECT{x + 8, contentY, x + 8 + colW, contentY + lineH}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(avgDownVal))),
		uintptr(len(avgDownVal)), uintptr(unsafe.Pointer(&avgDown1Rect)), DT_LEFT|DT_SINGLELINE)

	setTextColor.Call(hdc, colors.uploadColor)
	avgUpVal := formatSpeed(avgUp)
	avgUp1Rect := RECT{x + 8 + colW, contentY, x + w - 8, contentY + lineH}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(avgUpVal))),
		uintptr(len(avgUpVal)), uintptr(unsafe.Pointer(&avgUp1Rect)), DT_LEFT|DT_SINGLELINE)

	// Row 5: Capacity info
	if h > 100 {
		contentY += lineH + 8
		setTextColor.Call(hdc, colors.textDim)
		downCap, upCap := getEffectiveCapacity()
		capStr := fmt.Sprintf("Capacity: %s / %s Mbps", formatCapacityShort(downCap), formatCapacityShort(upCap))
		capRect := RECT{x + 8, contentY, x + w - 8, contentY + lineH}
		drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(capStr))),
			uintptr(len(capStr)), uintptr(unsafe.Pointer(&capRect)), DT_LEFT|DT_SINGLELINE)

		// Last speed test
		contentY += lineH
		var testStr string
		if !lastSpeedTestTime.IsZero() {
			testStr = fmt.Sprintf("Tested: %s", lastSpeedTestTime.Format("Jan 2, 15:04"))
		} else {
			testStr = "Speed test: Never run"
		}
		testRect := RECT{x + 8, contentY, x + w - 8, contentY + lineH}
		drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(testStr))),
			uintptr(len(testStr)), uintptr(unsafe.Pointer(&testRect)), DT_LEFT|DT_SINGLELINE)
	}
}

// drawSuperNetworkPanel draws network info
func drawSuperNetworkPanel(hdc uintptr, x, y, w, h int32, colors ThemeColors) {
	drawPanelWithTitle(hdc, x, y, w, h, "NETWORK", colors)

	contentY := y + 20
	lineH := int32(15)

	setBkMode.Call(hdc, TRANSPARENT)
	selectObject.Call(hdc, hFontSmall)
	setTextColor.Call(hdc, colors.textDim)

	// Gateway
	currentGatewayMu.RLock()
	gw := currentGateway
	currentGatewayMu.RUnlock()

	if gw != nil {
		gwStr := fmt.Sprintf("Gateway: %s", gw.IP)
		gwRect := RECT{x + 8, contentY, x + w - 8, contentY + lineH}
		drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(gwStr))),
			uintptr(len(gwStr)), uintptr(unsafe.Pointer(&gwRect)), DT_LEFT|DT_SINGLELINE)
		contentY += lineH

		// SSID
		if gw.SSID != "" {
			ssidStr := fmt.Sprintf("WiFi: %s", gw.SSID)
			ssidRect := RECT{x + 8, contentY, x + w - 8, contentY + lineH}
			drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(ssidStr))),
				uintptr(len(ssidStr)), uintptr(unsafe.Pointer(&ssidRect)), DT_LEFT|DT_SINGLELINE)
			contentY += lineH
		}

		// MAC
		if gw.MAC != "" {
			macStr := fmt.Sprintf("MAC: %s", gw.MAC)
			macRect := RECT{x + 8, contentY, x + w - 8, contentY + lineH}
			drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(macStr))),
				uintptr(len(macStr)), uintptr(unsafe.Pointer(&macRect)), DT_LEFT|DT_SINGLELINE)
			contentY += lineH
		}
	} else {
		noGwRect := RECT{x + 8, contentY, x + w - 8, contentY + lineH}
		drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Gateway: Detecting..."))),
			20, uintptr(unsafe.Pointer(&noGwRect)), DT_LEFT|DT_SINGLELINE)
		contentY += lineH
	}

	// LAN capacity if available
	lanDown, lanUp := getLANCapacity()
	if lanDown > 0 {
		lanStr := fmt.Sprintf("LAN: %s / %s Mbps", formatCapacityShort(lanDown), formatCapacityShort(lanUp))
		lanRect := RECT{x + 8, contentY, x + w - 8, contentY + lineH}
		drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(lanStr))),
			uintptr(len(lanStr)), uintptr(unsafe.Pointer(&lanRect)), DT_LEFT|DT_SINGLELINE)
		contentY += lineH
	}

	// Interface mode
	modeStr := fmt.Sprintf("Mode: %s", interfaceConfig.Mode)
	modeRect := RECT{x + 8, contentY, x + w - 8, contentY + lineH}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(modeStr))),
		uintptr(len(modeStr)), uintptr(unsafe.Pointer(&modeRect)), DT_LEFT|DT_SINGLELINE)
}

// drawSuperPeersPanel draws peers list
func drawSuperPeersPanel(hdc uintptr, x, y, w, h int32, colors ThemeColors) {
	peers := getPeersList()
	title := fmt.Sprintf("DEVICES (%d)", len(peers))
	drawPanelWithTitle(hdc, x, y, w, h, title, colors)

	contentY := y + 20
	lineH := int32(28) // Two-line entries
	maxPeers := int((h - 24) / lineH)

	setBkMode.Call(hdc, TRANSPARENT)

	if len(peers) == 0 {
		selectObject.Call(hdc, hFontSmall)
		setTextColor.Call(hdc, colors.textDim)
		noRect := RECT{x + 8, contentY, x + w - 8, contentY + 16}
		drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("No devices found"))),
			16, uintptr(unsafe.Pointer(&noRect)), DT_LEFT|DT_SINGLELINE)
		return
	}

	for i, peer := range peers {
		if i >= maxPeers {
			setTextColor.Call(hdc, colors.textDim)
			moreY := contentY + int32(maxPeers)*lineH
			moreStr := fmt.Sprintf("+%d more...", len(peers)-maxPeers)
			moreRect := RECT{x + 8, moreY, x + w - 8, moreY + 14}
			drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(moreStr))),
				uintptr(len(moreStr)), uintptr(unsafe.Pointer(&moreRect)), DT_LEFT|DT_SINGLELINE)
			break
		}

		entryY := contentY + int32(i)*lineH
		selectObject.Call(hdc, hFontSmall)

		// Line 1: indicator + name + speed
		if peer.IsFluxBit {
			setTextColor.Call(hdc, 0xAAAA00) // Teal
		} else {
			setTextColor.Call(hdc, colors.textDim)
		}

		indicator := "○"
		if peer.IsFluxBit {
			indicator = "●"
		}
		indRect := RECT{x + 8, entryY, x + 18, entryY + 14}
		drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(indicator))),
			1, uintptr(unsafe.Pointer(&indRect)), DT_LEFT|DT_SINGLELINE)

		// Name
		setTextColor.Call(hdc, colors.textPrimary)
		name := peer.Hostname
		if peer.FriendlyName != "" {
			name = peer.FriendlyName
		}
		if len(name) > 16 {
			name = name[:13] + "..."
		}
		nameRect := RECT{x + 20, entryY, x + w/2, entryY + 14}
		drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(name))),
			uintptr(len(name)), uintptr(unsafe.Pointer(&nameRect)), DT_LEFT|DT_SINGLELINE)

		// Speed (FluxBit peers)
		if peer.IsFluxBit {
			speedStr := fmt.Sprintf("%.1f/%.1f", peer.DownloadSpeed/1e6*8, peer.UploadSpeed/1e6*8)
			setTextColor.Call(hdc, colors.textSecondary)
			speedRect := RECT{x + w/2, entryY, x + w - 8, entryY + 14}
			drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(speedStr))),
				uintptr(len(speedStr)), uintptr(unsafe.Pointer(&speedRect)), DT_RIGHT|DT_SINGLELINE)
		}

		// Line 2: IP + last seen
		line2Y := entryY + 13
		setTextColor.Call(hdc, colors.textDim)

		ipRect := RECT{x + 20, line2Y, x + w/2, line2Y + 13}
		drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(peer.IP))),
			uintptr(len(peer.IP)), uintptr(unsafe.Pointer(&ipRect)), DT_LEFT|DT_SINGLELINE)

		if !peer.LastSeen.IsZero() {
			ago := formatTimeAgo(peer.LastSeen)
			agoRect := RECT{x + w/2, line2Y, x + w - 8, line2Y + 13}
			drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(ago))),
				uintptr(len(ago)), uintptr(unsafe.Pointer(&agoRect)), DT_RIGHT|DT_SINGLELINE)
		}
	}
}

// drawPanelWithTitle draws a panel with header
func drawPanelWithTitle(hdc uintptr, x, y, w, h int32, title string, colors ThemeColors) {
	// Background
	panelRect := RECT{x, y, x + w, y + h}
	hPanelBrush, _, _ := createSolidBrush.Call(colors.graphBgColor)
	fillRect.Call(hdc, uintptr(unsafe.Pointer(&panelRect)), hPanelBrush)
	deleteObject.Call(hPanelBrush)

	// Border
	hPen, _, _ := createPen.Call(PS_SOLID, 1, colors.textDim)
	oldPen, _, _ := selectObject.Call(hdc, hPen)
	moveToEx.Call(hdc, uintptr(x), uintptr(y), 0)
	lineTo.Call(hdc, uintptr(x+w-1), uintptr(y))
	lineTo.Call(hdc, uintptr(x+w-1), uintptr(y+h-1))
	lineTo.Call(hdc, uintptr(x), uintptr(y+h-1))
	lineTo.Call(hdc, uintptr(x), uintptr(y))
	selectObject.Call(hdc, oldPen)
	deleteObject.Call(hPen)

	// Title
	setBkMode.Call(hdc, TRANSPARENT)
	selectObject.Call(hdc, hFontSmall)
	setTextColor.Call(hdc, colors.textSecondary)
	titleRect := RECT{x + 8, y + 4, x + w - 8, y + 18}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(title))),
		uintptr(len(title)), uintptr(unsafe.Pointer(&titleRect)), DT_LEFT|DT_SINGLELINE)
}
