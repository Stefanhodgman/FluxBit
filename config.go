package main

import (
	"fmt"
)

// Configuration loading and saving functions
// These functions reference the following global variables from main.go:
// - windowX, windowY, windowWidth (int32): window position and size
// - graphWidth (int32): graph area width
// - currentGraphStyle (int): current graph visualization style
// - timeZoomFactor (float64): time zoom level for graphs
// - currentTheme (int): current UI theme
// - dockState (int): window docking state
// - lastDockEdge (int): last edge the window was docked to
// - normalWindowX, normalWindowY, normalWindowWidth (int32): normal window state
// - collapsedX, collapsedY (int32): collapsed window position
// - db (*sql.DB): database connection for storing settings


func loadConfig() {
	if val := loadSetting("windowX"); val != "" {
		fmt.Sscanf(val, "%d", &windowX)
	}
	if val := loadSetting("windowY"); val != "" {
		fmt.Sscanf(val, "%d", &windowY)
	}
	if val := loadSetting("windowWidth"); val != "" {
		fmt.Sscanf(val, "%d", &windowWidth)
	}
	// Ensure windowWidth has a valid minimum
	if windowWidth < 200 {
		windowWidth = 940 // Reset to default
	}
	if val := loadSetting("graphWidth"); val != "" {
		fmt.Sscanf(val, "%d", &graphWidth)
	}
	if val := loadSetting("graphStyle"); val != "" {
		fmt.Sscanf(val, "%d", &currentGraphStyle)
	}
	if val := loadSetting("timeZoom"); val != "" {
		fmt.Sscanf(val, "%f", &timeZoomFactor)
	}
	if val := loadSetting("theme"); val != "" {
		fmt.Sscanf(val, "%d", &currentTheme)
	}
	if val := loadSetting("dockState"); val != "" {
		fmt.Sscanf(val, "%d", &dockState)
	}
	if val := loadSetting("dockEdge"); val != "" {
		fmt.Sscanf(val, "%d", &lastDockEdge)
	}
	if val := loadSetting("normalX"); val != "" {
		fmt.Sscanf(val, "%d", &normalWindowX)
	}
	if val := loadSetting("normalY"); val != "" {
		fmt.Sscanf(val, "%d", &normalWindowY)
	}
	if val := loadSetting("normalWidth"); val != "" {
		fmt.Sscanf(val, "%d", &normalWindowWidth)
	}
	if val := loadSetting("collapsedX"); val != "" {
		fmt.Sscanf(val, "%d", &collapsedX)
	}
	if val := loadSetting("collapsedY"); val != "" {
		fmt.Sscanf(val, "%d", &collapsedY)
	}
	if val := loadSetting("alwaysOnTop"); val != "" {
		alwaysOnTop = val == "true"
	}
	if val := loadSetting("colorMode"); val != "" {
		useMutedColors = val == "muted"
	}
}

func saveConfig() {
	saveSetting("windowX", fmt.Sprintf("%d", windowX))
	saveSetting("windowY", fmt.Sprintf("%d", windowY))
	saveSetting("windowWidth", fmt.Sprintf("%d", windowWidth))
	saveSetting("graphWidth", fmt.Sprintf("%d", graphWidth))
	saveSetting("graphStyle", fmt.Sprintf("%d", currentGraphStyle))
	saveSetting("timeZoom", fmt.Sprintf("%.2f", timeZoomFactor))
	saveSetting("theme", fmt.Sprintf("%d", currentTheme))
	saveSetting("dockState", fmt.Sprintf("%d", dockState))
	saveSetting("dockEdge", fmt.Sprintf("%d", lastDockEdge))
	saveSetting("normalX", fmt.Sprintf("%d", normalWindowX))
	saveSetting("normalY", fmt.Sprintf("%d", normalWindowY))
	saveSetting("normalWidth", fmt.Sprintf("%d", normalWindowWidth))
	saveSetting("collapsedX", fmt.Sprintf("%d", collapsedX))
	saveSetting("collapsedY", fmt.Sprintf("%d", collapsedY))
	saveSetting("alwaysOnTop", fmt.Sprintf("%t", alwaysOnTop))
	if useMutedColors {
		saveSetting("colorMode", "muted")
	} else {
		saveSetting("colorMode", "bright")
	}
}
