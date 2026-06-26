package main

import (
	"database/sql"
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

// This file contains all graph drawing and GDI-related functions extracted from main.go
// These functions reference global variables defined in main.go:
// - cachedBrushes/Pens: hBgBrush, hGraphBgBrush, hGripBrush, hFontXLarge, hFontLarge, hFontMedium, hFontSmall, hFontSmallVert
//   hGreenPen, hOrangePen, hUpFrontBrush, hUpTopBrush, hUpSideBrush, hUpDotBrush, hDownFrontBrush, hDownTopBrush, hDownSideBrush, hDownDotBrush
//   hBmpMemCached, hdcMemCached
// - History arrays: downloadHistory1Min, uploadHistory1Min, downloadHistory1Hour, uploadHistory1Hour, downloadHistory1Day, uploadHistory1Day
// - History indices: historyIndex1Min, historyIndex1Hour, historyIndex1Day
// - Accumulators: accumCount1Hour, accumCount1Day
// - Settings: currentTheme, currentTimeRange, currentGraphStyle, timeZoomFactor
// - Database: db
// - Dock state: dockState, windowX, windowY, windowWidth, normalWindowX, normalWindowY, normalWindowWidth, collapsedX, collapsedY, lastDockEdge
// - actualTimeSpan: stores actual time span from last query

func getThemeColors() ThemeColors {
	// FluxCap brand colors (BGR format)
	// Bright colors - green and blue from icon
	brightGreen := uintptr(0x00C000)
	brightBlue := uintptr(0xFF8800)
	// Muted colors - softer versions
	mutedGreenLight := uintptr(0x609060)
	mutedBlueLight := uintptr(0x7090a0)
	mutedGreenDark := uintptr(0x70a080)
	mutedBlueDark := uintptr(0x8090b0)

	if currentTheme == THEME_LIGHT {
		var downColor, upColor uintptr
		if useMutedColors {
			downColor = mutedGreenLight
			upColor = mutedBlueLight
		} else {
			downColor = brightGreen
			upColor = brightBlue
		}
		return ThemeColors{
			bgColor:          0xf0f0f0,
			graphBgColor:     0xe0e0e0,
			gripColor:        0x999999,
			textPrimary:      0x202020,
			textSecondary:    0x606060,
			textDim:          0x808080,
			textActive:       0x303030,
			downloadColor:    downColor,
			uploadColor:      upColor,
			downloadBarColor: downColor,
			uploadBarColor:   upColor,
		}
	}
	// Dark theme (default)
	var downColor, upColor uintptr
	if useMutedColors {
		downColor = mutedGreenDark
		upColor = mutedBlueDark
	} else {
		downColor = brightGreen
		upColor = brightBlue
	}
	return ThemeColors{
		bgColor:          0x1a1a1a,
		graphBgColor:     0x252525,
		gripColor:        0x666666,
		textPrimary:      0xffffff,
		textSecondary:    0x888888,
		textDim:          0x888888,
		textActive:       0xcccccc,
		downloadColor:    downColor,
		uploadColor:      upColor,
		downloadBarColor: downColor,
		uploadBarColor:   upColor,
	}
}

func initGDICache() {
	colors := getThemeColors()

	// Background brushes
	hBgBrush, _, _ = createSolidBrush.Call(colors.bgColor)
	hGraphBgBrush, _, _ = createSolidBrush.Call(colors.graphBgColor)
	hGripBrush, _, _ = createSolidBrush.Call(colors.gripColor)

	// Font hierarchy: XLarge (16px bold), Large (13px), Medium (11px), Small (12px)
	hFontXLarge, _, _ = createFontW.Call(
		uintptr(16), 0, 0, 0, 700, 0, 0, 0, 0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Segoe UI"))),
	)
	hFontLarge, _, _ = createFontW.Call(
		uintptr(13), 0, 0, 0, 400, 0, 0, 0, 0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Segoe UI"))),
	)
	hFontMedium, _, _ = createFontW.Call(
		uintptr(11), 0, 0, 0, 400, 0, 0, 0, 0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Segoe UI"))),
	)
	hFontSmall, _, _ = createFontW.Call(
		uintptr(12), 0, 0, 0, 400, 0, 0, 0, 0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Segoe UI"))),
	)
	// Rotated font for vertical text
	hFontSmallVert, _, _ = createFontW.Call(
		uintptr(12), 0, 900, 900, 400, 0, 0, 0, 0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Segoe UI"))),
	)
	// Tiny rotated font for capacity labels
	hFontTinyVert, _, _ = createFontW.Call(
		uintptr(9), 0, 900, 900, 400, 0, 0, 0, 0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Segoe UI"))),
	)

	// Icon font (Segoe UI Symbol) - for Unicode symbols in toolbar buttons
	hFontIcons, _, _ = createFontW.Call(
		uintptr(12), 0, 0, 0, 400, 0, 0, 0, 0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Segoe UI Symbol"))),
	)

	// Pens for line graph
	hGreenPen, _, _ = createPen.Call(PS_SOLID, 1, colors.downloadColor)
	hOrangePen, _, _ = createPen.Call(PS_SOLID, 1, colors.uploadColor)

	// 3D bar brushes depend on theme (BGR format)
	if currentTheme == THEME_LIGHT {
		// Light theme - upload (blue in BGR)
		hUpFrontBrush, _, _ = createSolidBrush.Call(0xcc8844) // Blue front
		hUpTopBrush, _, _ = createSolidBrush.Call(0xeeaa66)   // Lighter blue top
		hUpSideBrush, _, _ = createSolidBrush.Call(0xbb7733)  // Slightly darker blue side
		hUpDotBrush, _, _ = createSolidBrush.Call(0xcc8844)

		// Light theme - download (green in BGR)
		hDownFrontBrush, _, _ = createSolidBrush.Call(0x00cc00) // Green front
		hDownTopBrush, _, _ = createSolidBrush.Call(0x00cc00)   // Lighter green top
		hDownSideBrush, _, _ = createSolidBrush.Call(0x00cc00)  // Slightly darker green side
		hDownDotBrush, _, _ = createSolidBrush.Call(0x00cc00)
	} else {
		// Dark theme - upload (orange)
		hUpFrontBrush, _, _ = createSolidBrush.Call(0xffb464)
		hUpTopBrush, _, _ = createSolidBrush.Call(0xffd898)
		hUpSideBrush, _, _ = createSolidBrush.Call(0x996020)
		hUpDotBrush, _, _ = createSolidBrush.Call(0xffb464)

		// Dark theme - download (green)
		hDownFrontBrush, _, _ = createSolidBrush.Call(0x00cc00)
		hDownTopBrush, _, _ = createSolidBrush.Call(0x00cc00)
		hDownSideBrush, _, _ = createSolidBrush.Call(0x00cc00)
		hDownDotBrush, _, _ = createSolidBrush.Call(0x00cc00)
	}
}

func reinitGDICache() {
	if themeLogger != nil {
		themeLogger.Println("Reinitializing GDI cache for theme change")
	}

	// Clean up old brushes/pens (not fonts, they don't change)
	if hBgBrush != 0 {
		deleteObject.Call(hBgBrush)
	}
	if hGraphBgBrush != 0 {
		deleteObject.Call(hGraphBgBrush)
	}
	if hGripBrush != 0 {
		deleteObject.Call(hGripBrush)
	}
	if hGreenPen != 0 {
		deleteObject.Call(hGreenPen)
	}
	if hOrangePen != 0 {
		deleteObject.Call(hOrangePen)
	}
	if hUpFrontBrush != 0 {
		deleteObject.Call(hUpFrontBrush)
	}
	if hUpTopBrush != 0 {
		deleteObject.Call(hUpTopBrush)
	}
	if hUpSideBrush != 0 {
		deleteObject.Call(hUpSideBrush)
	}
	if hUpDotBrush != 0 {
		deleteObject.Call(hUpDotBrush)
	}
	if hDownFrontBrush != 0 {
		deleteObject.Call(hDownFrontBrush)
	}
	if hDownTopBrush != 0 {
		deleteObject.Call(hDownTopBrush)
	}
	if hDownSideBrush != 0 {
		deleteObject.Call(hDownSideBrush)
	}
	if hDownDotBrush != 0 {
		deleteObject.Call(hDownDotBrush)
	}

	// Recreate with new theme colors
	colors := getThemeColors()
	hBgBrush, _, _ = createSolidBrush.Call(colors.bgColor)
	hGraphBgBrush, _, _ = createSolidBrush.Call(colors.graphBgColor)
	hGripBrush, _, _ = createSolidBrush.Call(colors.gripColor)
	hGreenPen, _, _ = createPen.Call(PS_SOLID, 1, colors.downloadColor)
	hOrangePen, _, _ = createPen.Call(PS_SOLID, 1, colors.uploadColor)

	if currentTheme == THEME_LIGHT {
		hUpFrontBrush, _, _ = createSolidBrush.Call(0xcc8844)
		hUpTopBrush, _, _ = createSolidBrush.Call(0xeeaa66)
		hUpSideBrush, _, _ = createSolidBrush.Call(0xbb7733)
		hUpDotBrush, _, _ = createSolidBrush.Call(0xcc8844)
		hDownFrontBrush, _, _ = createSolidBrush.Call(0x00cc00)
		hDownTopBrush, _, _ = createSolidBrush.Call(0x00cc00)
		hDownSideBrush, _, _ = createSolidBrush.Call(0x00cc00)
		hDownDotBrush, _, _ = createSolidBrush.Call(0x00cc00)
	} else {
		hUpFrontBrush, _, _ = createSolidBrush.Call(0xffb464)
		hUpTopBrush, _, _ = createSolidBrush.Call(0xffd898)
		hUpSideBrush, _, _ = createSolidBrush.Call(0x996020)
		hUpDotBrush, _, _ = createSolidBrush.Call(0xffb464)
		hDownFrontBrush, _, _ = createSolidBrush.Call(0x00cc00)
		hDownTopBrush, _, _ = createSolidBrush.Call(0x00cc00)
		hDownSideBrush, _, _ = createSolidBrush.Call(0x00cc00)
		hDownDotBrush, _, _ = createSolidBrush.Call(0x00cc00)
	}
}

func cleanupGDICache() {
	if hBgBrush != 0 {
		deleteObject.Call(hBgBrush)
	}
	if hGraphBgBrush != 0 {
		deleteObject.Call(hGraphBgBrush)
	}
	if hGripBrush != 0 {
		deleteObject.Call(hGripBrush)
	}
	if hFontLarge != 0 {
		deleteObject.Call(hFontLarge)
	}
	if hFontSmall != 0 {
		deleteObject.Call(hFontSmall)
	}
	if hFontIcons != 0 {
		deleteObject.Call(hFontIcons)
	}
	if hGreenPen != 0 {
		deleteObject.Call(hGreenPen)
	}
	if hOrangePen != 0 {
		deleteObject.Call(hOrangePen)
	}
	// 3D bar brushes
	if hUpFrontBrush != 0 {
		deleteObject.Call(hUpFrontBrush)
	}
	if hUpTopBrush != 0 {
		deleteObject.Call(hUpTopBrush)
	}
	if hUpSideBrush != 0 {
		deleteObject.Call(hUpSideBrush)
	}
	if hUpDotBrush != 0 {
		deleteObject.Call(hUpDotBrush)
	}
	if hDownFrontBrush != 0 {
		deleteObject.Call(hDownFrontBrush)
	}
	if hDownTopBrush != 0 {
		deleteObject.Call(hDownTopBrush)
	}
	if hDownSideBrush != 0 {
		deleteObject.Call(hDownSideBrush)
	}
	if hDownDotBrush != 0 {
		deleteObject.Call(hDownDotBrush)
	}
	// Double buffer
	if hBmpMemCached != 0 {
		deleteObject.Call(hBmpMemCached)
	}
	if hdcMemCached != 0 {
		deleteDC.Call(hdcMemCached)
	}
}

func getHistoryArrays() (*[GRAPH_SAMPLES]float64, *[GRAPH_SAMPLES]float64, int) {
	// Auto-select history array based on zoom level
	// timeZoomFactor: 1.0 = 1 min, 60.0 = 1 hour, 1440.0 = 24 hours
	if timeZoomFactor > 60.0 {
		// More than 1 hour - use day history (5 min samples)
		return &downloadHistory1Day, &uploadHistory1Day, historyIndex1Day
	} else if timeZoomFactor > 2.0 {
		// More than 2 minutes - use hour history (1 min samples)
		return &downloadHistory1Hour, &uploadHistory1Hour, historyIndex1Hour
	}
	// Default: 1-minute history (1 sec samples)
	return &downloadHistory1Min, &uploadHistory1Min, historyIndex1Min
}

func getMaxSpeed() float64 {
	downHist, upHist, _ := getHistoryArrays()
	max := 1024.0
	for i := 0; i < GRAPH_SAMPLES; i++ {
		if downHist[i] > max {
			max = downHist[i]
		}
		if upHist[i] > max {
			max = upHist[i]
		}
	}
	return max
}

func getPeakSpeed() float64 {
	// Use current time range for peak display
	downHist, upHist, _ := getHistoryArrays()
	max := 0.0
	for i := 0; i < GRAPH_SAMPLES; i++ {
		if downHist[i] > max {
			max = downHist[i]
		}
		if upHist[i] > max {
			max = upHist[i]
		}
	}
	return max
}

func getTimeRangeLabel() string {
	switch currentTimeRange {
	case TIME_1HOUR:
		return "1h"
	case TIME_1DAY:
		return "1d"
	default:
		return "1m"
	}
}

// getSamplesForWidth queries database to get samples that fit the current width
// Returns download history, upload history, and count of valid samples
func getSamplesForWidth(width int32) ([]float64, []float64, int) {
	if db == nil {
		// Fall back to in-memory arrays
		downHist, upHist, histIdx := getHistoryArrays()
		down := make([]float64, GRAPH_SAMPLES)
		up := make([]float64, GRAPH_SAMPLES)
		// Reorder so oldest is first, newest is last
		for i := 0; i < GRAPH_SAMPLES; i++ {
			idx := (histIdx + i) % GRAPH_SAMPLES
			down[i] = downHist[idx]
			up[i] = upHist[idx]
		}
		// Set actualTimeSpan based on time range
		switch currentTimeRange {
		case TIME_1HOUR:
			actualTimeSpan = GRAPH_SAMPLES * 60 // 60 samples * 60 seconds = 1 hour
		case TIME_1DAY:
			actualTimeSpan = GRAPH_SAMPLES * 1440 // 60 samples * 1440 seconds = 1 day
		default:
			actualTimeSpan = GRAPH_SAMPLES // 60 samples * 1 second = 1 minute
		}
		return down, up, GRAPH_SAMPLES
	}

	// Calculate how many samples we can display based on width and zoom
	// For 3D bars: 5px per sample (4px cube + 1px gap)
	numSamples := int(float64(width) / 5.0 * timeZoomFactor)
	if numSamples < 10 {
		numSamples = 10
	}

	now := time.Now().Unix()
	var rows *sql.Rows
	var err error
	var timeSpan int64

	switch currentTimeRange {
	case TIME_1HOUR:
		// Base: 1 hour (3600s). Wider = more time shown
		// At 60 samples = 1 hour, at 120 samples = 2 hours, etc.
		timeSpan = int64(numSamples) * 60 // Each sample = 1 minute worth
		if timeSpan > 86400 {             // Cap at 24 hours
			timeSpan = 86400
		}
		bucketSize := int(timeSpan) / numSamples
		if bucketSize < 1 {
			bucketSize = 1
		}
		rows, err = db.Query(`
			SELECT (timestamp / ?) * ? as bucket, MAX(download), MAX(upload)
			FROM samples
			WHERE timestamp > ?
			GROUP BY bucket
			ORDER BY bucket ASC`, bucketSize, bucketSize, now-timeSpan)
	case TIME_1DAY:
		// Base: 1 day (86400s). Wider = more time shown
		// At 60 samples = 1 day, at 120 samples = 2 days, etc.
		timeSpan = int64(numSamples) * 1440 // Each sample = 24 minutes worth
		if timeSpan > 259200 {              // Cap at 3 days
			timeSpan = 259200
		}
		bucketSize := int(timeSpan) / numSamples
		if bucketSize < 1 {
			bucketSize = 1
		}
		rows, err = db.Query(`
			SELECT (timestamp / ?) * ? as bucket, MAX(download), MAX(upload)
			FROM samples
			WHERE timestamp > ?
			GROUP BY bucket
			ORDER BY bucket ASC`, bucketSize, bucketSize, now-timeSpan)
	default:
		// 1 minute view - get numSamples seconds of data
		timeSpan = int64(numSamples)
		if timeSpan > 3600 { // Cap at 1 hour for 1m view
			timeSpan = 3600
		}
		rows, err = db.Query(`
			SELECT timestamp, download, upload
			FROM samples
			WHERE timestamp > ?
			ORDER BY timestamp ASC`, now-timeSpan)
	}

	if err != nil {
		// Fall back to in-memory
		downHist, upHist, histIdx := getHistoryArrays()
		down := make([]float64, GRAPH_SAMPLES)
		up := make([]float64, GRAPH_SAMPLES)
		for i := 0; i < GRAPH_SAMPLES; i++ {
			idx := (histIdx + i) % GRAPH_SAMPLES
			down[i] = downHist[idx]
			up[i] = upHist[idx]
		}
		// Set actualTimeSpan based on time range
		switch currentTimeRange {
		case TIME_1HOUR:
			actualTimeSpan = GRAPH_SAMPLES * 60 // 60 samples * 60 seconds = 1 hour
		case TIME_1DAY:
			actualTimeSpan = GRAPH_SAMPLES * 1440 // 60 samples * 1440 seconds = 1 day
		default:
			actualTimeSpan = GRAPH_SAMPLES // 60 samples * 1 second = 1 minute
		}
		return down, up, GRAPH_SAMPLES
	}
	defer rows.Close()

	down := make([]float64, 0, numSamples)
	up := make([]float64, 0, numSamples)
	var firstTs int64

	for rows.Next() {
		var ts int64
		var d, u float64
		if rows.Scan(&ts, &d, &u) == nil {
			if firstTs == 0 {
				firstTs = ts
			}
			down = append(down, d)
			up = append(up, u)
		}
	}

	if len(down) == 0 {
		// No data, fall back to in-memory
		downHist, upHist, histIdx := getHistoryArrays()
		downSlice := make([]float64, GRAPH_SAMPLES)
		upSlice := make([]float64, GRAPH_SAMPLES)
		for i := 0; i < GRAPH_SAMPLES; i++ {
			idx := (histIdx + i) % GRAPH_SAMPLES
			downSlice[i] = downHist[idx]
			upSlice[i] = upHist[idx]
		}
		// Set actualTimeSpan based on time range (each sample represents different duration)
		switch currentTimeRange {
		case TIME_1HOUR:
			actualTimeSpan = GRAPH_SAMPLES * 60 // 60 samples * 60 seconds = 1 hour
		case TIME_1DAY:
			actualTimeSpan = GRAPH_SAMPLES * 1440 // 60 samples * 1440 seconds = 1 day
		default:
			actualTimeSpan = GRAPH_SAMPLES // 60 samples * 1 second = 1 minute
		}
		return downSlice, upSlice, GRAPH_SAMPLES
	}

	// Time span = now minus the oldest data point's timestamp
	// This ensures labels match what the bars represent
	actualTimeSpan = int(now - firstTs)
	if actualTimeSpan < 1 {
		actualTimeSpan = 1
	}

	return down, up, len(down)
}

func getMaxSpeedFromSlice(down, up []float64) float64 {
	max := 1024.0
	for _, v := range down {
		if v > max {
			max = v
		}
	}
	for _, v := range up {
		if v > max {
			max = v
		}
	}
	return max
}

func drawGraphLine(hdc uintptr, x, y, width, height int32) {
	down, up, count := getSamplesForWidth(width)
	maxSpeed := getMaxSpeedFromSlice(down, up)

	if count < 2 {
		return
	}

	// Draw download line (green) - use cached pen
	// Draw from right (oldest) to left (newest)
	oldPen, _, _ := selectObject.Call(hdc, hGreenPen)

	for i := 0; i < count-1; i++ {
		x1 := x + width - int32(i)*width/int32(count-1)
		x2 := x + width - int32(i+1)*width/int32(count-1)

		h1 := int32(down[i] / maxSpeed * float64(height-2))
		h2 := int32(down[i+1] / maxSpeed * float64(height-2))

		y1 := y + height - 1 - h1
		y2 := y + height - 1 - h2

		moveToEx.Call(hdc, uintptr(x1), uintptr(y1), 0)
		lineTo.Call(hdc, uintptr(x2), uintptr(y2))
	}

	// Draw upload line (orange) - use cached pen
	selectObject.Call(hdc, hOrangePen)

	for i := 0; i < count-1; i++ {
		x1 := x + width - int32(i)*width/int32(count-1)
		x2 := x + width - int32(i+1)*width/int32(count-1)

		h1 := int32(up[i] / maxSpeed * float64(height-2))
		h2 := int32(up[i+1] / maxSpeed * float64(height-2))

		y1 := y + height - 1 - h1
		y2 := y + height - 1 - h2

		moveToEx.Call(hdc, uintptr(x1), uintptr(y1), 0)
		lineTo.Call(hdc, uintptr(x2), uintptr(y2))
	}

	selectObject.Call(hdc, oldPen)
}

// drawGraphArea draws a filled area graph
func drawGraphArea(hdc uintptr, x, y, width, height int32) {
	down, up, count := getSamplesForWidth(width)
	maxSpeed := getMaxSpeedFromSlice(down, up)
	if count < 2 {
		return
	}

	// Draw download area (green, semi-transparent effect via lines)
	// Draw from right (oldest) to left (newest)
	for i := 0; i < count; i++ {
		px := x + width - int32(i)*width/int32(count-1)
		h := int32(down[i] / maxSpeed * float64(height-2))
		if h > 0 {
			for dy := int32(0); dy < h; dy += 2 {
				py := y + height - 1 - dy
				moveToEx.Call(hdc, uintptr(px), uintptr(py), 0)
				selectObject.Call(hdc, hGreenPen)
				lineTo.Call(hdc, uintptr(px+1), uintptr(py))
			}
		}
	}

	// Draw upload area (orange)
	for i := 0; i < count; i++ {
		px := x + width - int32(i)*width/int32(count-1)
		h := int32(up[i] / maxSpeed * float64(height-2))
		if h > 0 {
			for dy := int32(1); dy < h; dy += 2 {
				py := y + height - 1 - dy
				moveToEx.Call(hdc, uintptr(px), uintptr(py), 0)
				selectObject.Call(hdc, hOrangePen)
				lineTo.Call(hdc, uintptr(px+1), uintptr(py))
			}
		}
	}

	// Draw lines on top
	drawGraphLine(hdc, x, y, width, height)
}

// drawGraphMirror draws download above center, upload below center
func drawGraphMirror(hdc uintptr, x, y, width, height int32) {
	down, up, count := getSamplesForWidth(width)
	maxSpeed := getMaxSpeedFromSlice(down, up)
	if count < 2 {
		return
	}

	centerY := y + height/2
	halfHeight := height / 2

	// Draw download line (green) - above center
	// Draw from right (oldest) to left (newest)
	oldPen, _, _ := selectObject.Call(hdc, hGreenPen)
	for i := 0; i < count-1; i++ {
		x1 := x + width - int32(i)*width/int32(count-1)
		x2 := x + width - int32(i+1)*width/int32(count-1)
		h1 := int32(down[i] / maxSpeed * float64(halfHeight-1))
		h2 := int32(down[i+1] / maxSpeed * float64(halfHeight-1))
		y1 := centerY - h1
		y2 := centerY - h2
		moveToEx.Call(hdc, uintptr(x1), uintptr(y1), 0)
		lineTo.Call(hdc, uintptr(x2), uintptr(y2))
	}

	// Draw upload line (orange) - below center
	selectObject.Call(hdc, hOrangePen)
	for i := 0; i < count-1; i++ {
		x1 := x + width - int32(i)*width/int32(count-1)
		x2 := x + width - int32(i+1)*width/int32(count-1)
		h1 := int32(up[i] / maxSpeed * float64(halfHeight-1))
		h2 := int32(up[i+1] / maxSpeed * float64(halfHeight-1))
		y1 := centerY + h1
		y2 := centerY + h2
		moveToEx.Call(hdc, uintptr(x1), uintptr(y1), 0)
		lineTo.Call(hdc, uintptr(x2), uintptr(y2))
	}

	// Draw center line
	colors := getThemeColors()
	centerPen, _, _ := createPen.Call(PS_SOLID, 1, colors.textDim)
	selectObject.Call(hdc, centerPen)
	moveToEx.Call(hdc, uintptr(x), uintptr(centerY), 0)
	lineTo.Call(hdc, uintptr(x+width), uintptr(centerY))
	deleteObject.Call(centerPen)

	selectObject.Call(hdc, oldPen)
}

// drawGraphStacked draws stacked bars (download + upload combined)
func drawGraphStacked(hdc uintptr, x, y, width, height int32) {
	down, up, count := getSamplesForWidth(width)
	if count < 1 {
		return
	}

	// Find max combined speed
	var maxSpeed float64
	for i := 0; i < count; i++ {
		total := down[i] + up[i]
		if total > maxSpeed {
			maxSpeed = total
		}
	}
	if maxSpeed < 1024 {
		maxSpeed = 1024
	}

	barWidth := width / int32(count)
	if barWidth < 2 {
		barWidth = 2
	}

	// Draw from right (oldest) to left (newest)
	for i := 0; i < count; i++ {
		bx := x + width - int32(i)*width/int32(count) - barWidth

		// Download portion (bottom, green)
		downH := int32(down[i] / maxSpeed * float64(height-2))
		if downH > 0 {
			downRect := RECT{bx, y + height - downH, bx + barWidth - 1, y + height}
			fillRect.Call(hdc, uintptr(unsafe.Pointer(&downRect)), hDownFrontBrush)
		}

		// Upload portion (top, orange)
		upH := int32(up[i] / maxSpeed * float64(height-2))
		if upH > 0 {
			upRect := RECT{bx, y + height - downH - upH, bx + barWidth - 1, y + height - downH}
			fillRect.Call(hdc, uintptr(unsafe.Pointer(&upRect)), hUpFrontBrush)
		}
	}
}

// drawGraphBars draws simple 2D gradient bars side by side
func drawGraphBars(hdc uintptr, x, y, width, height int32) {
	down, up, count := getSamplesForWidth(width)
	maxSpeed := getMaxSpeedFromSlice(down, up)
	if count < 1 {
		return
	}

	barWidth := width / int32(count) / 2
	if barWidth < 1 {
		barWidth = 1
	}

	// Draw from right (oldest) to left (newest)
	for i := 0; i < count; i++ {
		bx := x + width - int32(i)*width/int32(count) - barWidth*2

		// Download bar (green)
		downH := int32(down[i] / maxSpeed * float64(height-2))
		if downH > 0 {
			downRect := RECT{bx, y + height - downH, bx + barWidth, y + height}
			fillRect.Call(hdc, uintptr(unsafe.Pointer(&downRect)), hDownFrontBrush)
		}

		// Upload bar (orange) - next to download
		upH := int32(up[i] / maxSpeed * float64(height-2))
		if upH > 0 {
			upRect := RECT{bx + barWidth, y + height - upH, bx + barWidth*2, y + height}
			fillRect.Call(hdc, uintptr(unsafe.Pointer(&upRect)), hUpFrontBrush)
		}
	}
}

// drawGraphDots draws scatter plot dots
func drawGraphDots(hdc uintptr, x, y, width, height int32) {
	down, up, count := getSamplesForWidth(width)
	maxSpeed := getMaxSpeedFromSlice(down, up)
	if count < 1 {
		return
	}

	dotSize := int32(3)

	// Draw from right (oldest) to left (newest)
	for i := 0; i < count; i++ {
		px := x + width - int32(i)*width/int32(count-1)

		// Download dot (green)
		downH := int32(down[i] / maxSpeed * float64(height-2))
		if downH > 0 {
			py := y + height - 1 - downH
			dotRect := RECT{px - dotSize/2, py - dotSize/2, px + dotSize/2 + 1, py + dotSize/2 + 1}
			fillRect.Call(hdc, uintptr(unsafe.Pointer(&dotRect)), hDownFrontBrush)
		}

		// Upload dot (orange)
		upH := int32(up[i] / maxSpeed * float64(height-2))
		if upH > 0 {
			py := y + height - 1 - upH
			dotRect := RECT{px - dotSize/2, py - dotSize/2, px + dotSize/2 + 1, py + dotSize/2 + 1}
			fillRect.Call(hdc, uintptr(unsafe.Pointer(&dotRect)), hUpFrontBrush)
		}
	}
}

// drawGraphStep draws step graph (sharp 90° transitions)
func drawGraphStep(hdc uintptr, x, y, width, height int32) {
	down, up, count := getSamplesForWidth(width)
	maxSpeed := getMaxSpeedFromSlice(down, up)
	if count < 2 {
		return
	}

	// Draw download steps (green)
	// Draw from right (oldest) to left (newest)
	oldPen, _, _ := selectObject.Call(hdc, hGreenPen)
	for i := 0; i < count-1; i++ {
		x1 := x + width - int32(i)*width/int32(count-1)
		x2 := x + width - int32(i+1)*width/int32(count-1)
		h1 := int32(down[i] / maxSpeed * float64(height-2))
		h2 := int32(down[i+1] / maxSpeed * float64(height-2))
		y1 := y + height - 1 - h1
		y2 := y + height - 1 - h2

		// Horizontal then vertical (step pattern)
		moveToEx.Call(hdc, uintptr(x1), uintptr(y1), 0)
		lineTo.Call(hdc, uintptr(x2), uintptr(y1)) // horizontal
		lineTo.Call(hdc, uintptr(x2), uintptr(y2)) // vertical
	}

	// Draw upload steps (orange)
	selectObject.Call(hdc, hOrangePen)
	for i := 0; i < count-1; i++ {
		x1 := x + width - int32(i)*width/int32(count-1)
		x2 := x + width - int32(i+1)*width/int32(count-1)
		h1 := int32(up[i] / maxSpeed * float64(height-2))
		h2 := int32(up[i+1] / maxSpeed * float64(height-2))
		y1 := y + height - 1 - h1
		y2 := y + height - 1 - h2

		moveToEx.Call(hdc, uintptr(x1), uintptr(y1), 0)
		lineTo.Call(hdc, uintptr(x2), uintptr(y1))
		lineTo.Call(hdc, uintptr(x2), uintptr(y2))
	}

	selectObject.Call(hdc, oldPen)
}

func drawGraph(hdc uintptr, x, y, width, height int32) {
	if width <= 0 || height <= 0 {
		return
	}

	// Always draw the graph - even with zero/minimal data, show a flat line
	// This provides better UX than showing "Collecting..." messages

	switch currentGraphStyle {
	case GRAPH_AREA:
		drawGraphArea(hdc, x, y, width, height)
	case GRAPH_MIRROR:
		drawGraphMirror(hdc, x, y, width, height)
	case GRAPH_STACKED:
		drawGraphStacked(hdc, x, y, width, height)
	case GRAPH_BARS:
		drawGraphBars(hdc, x, y, width, height)
	case GRAPH_DOTS:
		drawGraphDots(hdc, x, y, width, height)
	case GRAPH_STEP:
		drawGraphStep(hdc, x, y, width, height)
	default:
		drawGraphLine(hdc, x, y, width, height)
	}
}

func getGraphStyleIcon() string {
	switch currentGraphStyle {
	case GRAPH_AREA:
		return "▲" // area
	case GRAPH_MIRROR:
		return "◆" // mirror
	case GRAPH_STACKED:
		return "▣" // stacked
	case GRAPH_BARS:
		return "▌" // bars
	case GRAPH_DOTS:
		return "●" // dots
	case GRAPH_STEP:
		return "▬" // step
	default:
		return "∿" // line
	}
}

func drawMiniGraph(hdc uintptr, x, y, width, height int32, isDownload bool, brush uintptr) {
	// Use 1-minute history for mini graph (always show recent activity)
	histIdx := historyIndex1Min

	numBars := int32(10)
	if width < numBars {
		numBars = width
	}
	barWidth := width / numBars
	if barWidth < 1 {
		barWidth = 1
	}

	// Find max for scaling
	var maxVal float64 = 1024 // minimum 1KB for scale
	for i := 0; i < int(numBars); i++ {
		idx := (histIdx - int(numBars) + i + GRAPH_SAMPLES) % GRAPH_SAMPLES
		if idx < 0 {
			idx += GRAPH_SAMPLES
		}
		if isDownload {
			if downloadHistory1Min[idx] > maxVal {
				maxVal = downloadHistory1Min[idx]
			}
		} else {
			if uploadHistory1Min[idx] > maxVal {
				maxVal = uploadHistory1Min[idx]
			}
		}
	}

	// Draw bars
	for i := int32(0); i < numBars; i++ {
		idx := (histIdx - int(numBars) + int(i) + GRAPH_SAMPLES) % GRAPH_SAMPLES
		if idx < 0 {
			idx += GRAPH_SAMPLES
		}
		var val float64
		if isDownload {
			val = downloadHistory1Min[idx]
		} else {
			val = uploadHistory1Min[idx]
		}

		barH := int32((val / maxVal) * float64(height))
		if barH < 1 && val > 0 {
			barH = 1
		}

		barX := x + i*barWidth
		barY := y + height - barH
		barRect := RECT{barX, barY, barX + barWidth, y + height}
		fillRect.Call(hdc, uintptr(unsafe.Pointer(&barRect)), brush)
	}
}

func drawTimeLabels(hdc uintptr, graphX, graphWidth int32) {
	// Use actual time span from data, not theoretical
	totalSeconds := int(actualTimeSpan)
	if totalSeconds < 1 {
		totalSeconds = 60 // Default to 1 minute if no data
	}

	// Calculate number of labels based on width (one label per ~60-80 pixels)
	numLabels := int(graphWidth / 70)
	if numLabels < 2 {
		numLabels = 2
	}
	if numLabels > 10 {
		numLabels = 10
	}

	labelY := int32(5 + GRAPH_HEIGHT + 2)

	for i := 0; i <= numLabels; i++ {
		// Position from left (now) to right (oldest)
		fraction := float64(i) / float64(numLabels)
		x := graphX + int32(fraction*float64(graphWidth))

		// Time value: left = 0 (now), right = -totalSeconds
		timeAgo := int(float64(totalSeconds) * fraction)

		var label string
		if i == 0 {
			label = "now"
		} else {
			label = formatTimeValue(timeAgo)
		}

		// Center the label on the position
		labelWidth := int32(len(label) * 6)
		labelX := x - labelWidth/2
		if i == 0 {
			labelX = graphX // Left-align first label
		} else if i == numLabels {
			labelX = x - labelWidth // Right-align last label
		}

		labelRect := RECT{labelX, labelY, labelX + 40, labelY + 12}
		drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(label))),
			uintptr(len(label)), uintptr(unsafe.Pointer(&labelRect)), DT_LEFT|DT_VCENTER|DT_SINGLELINE)
	}
}

func formatTimeValue(seconds int) string {
	if seconds >= 86400 {
		days := seconds / 86400
		return fmt.Sprintf("-%dd", days)
	} else if seconds >= 3600 {
		hours := seconds / 3600
		return fmt.Sprintf("-%dh", hours)
	} else if seconds >= 60 {
		mins := seconds / 60
		return fmt.Sprintf("-%dm", mins)
	}
	return fmt.Sprintf("-%ds", seconds)
}
