package main

import "github.com/charmbracelet/lipgloss"

// Catppuccin Mocha color palette
var (
	// Base colors - Catppuccin Mocha base
	ColorBackground = lipgloss.Color("#1e1e2e") // Base
	ColorForeground = lipgloss.Color("#cdd6f4") // Text
	ColorSurface    = lipgloss.Color("#313244") // Surface0
	ColorOverlay    = lipgloss.Color("#6c7086") // Overlay0

	// Brand colors from Catppuccin Mocha - Green, Blue, Teal
	ColorDownload    = lipgloss.Color("#a6e3a1") // Green for download
	ColorUpload      = lipgloss.Color("#89b4fa") // Blue for upload
	ColorDownloadDim = lipgloss.Color("#40a02b") // Dim green (darker variant)
	ColorUploadDim   = lipgloss.Color("#1e66f5") // Dim blue (darker variant)
	ColorTeal        = lipgloss.Color("#94e2d5") // Teal accent

	// UI colors
	ColorBorder    = lipgloss.Color("#45475a") // Surface1
	ColorDim       = lipgloss.Color("#6c7086") // Overlay0
	ColorHighlight = lipgloss.Color("#94e2d5") // Teal accent
	ColorWarning   = lipgloss.Color("#f38ba8") // Red for warnings
	ColorSuccess   = lipgloss.Color("#a6e3a1") // Green for success
	ColorYellow    = lipgloss.Color("#f9e2af") // Yellow
	ColorPink      = lipgloss.Color("#f5c2e7") // Pink

	// Graph bar characters (for sparklines)
	SparklineChars = []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}
)

// Style definitions
var (
	// Base app style
	AppStyle = lipgloss.NewStyle().
			Background(ColorBackground).
			Foreground(ColorForeground)

	// Header style
	HeaderStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorHighlight).
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(ColorBorder).
			BorderBottom(true).
			Padding(0, 1).
			MarginBottom(1)

	// Title style
	TitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorHighlight)

	// Speed display styles
	DownloadStyle = lipgloss.NewStyle().
			Foreground(ColorDownload).
			Bold(true)

	UploadStyle = lipgloss.NewStyle().
			Foreground(ColorUpload).
			Bold(true)

	DownloadLabelStyle = lipgloss.NewStyle().
				Foreground(ColorDownloadDim)

	UploadLabelStyle = lipgloss.NewStyle().
				Foreground(ColorUploadDim)

	// Speed value (large numbers)
	SpeedValueStyle = lipgloss.NewStyle().
			Bold(true).
			Width(8).
			Align(lipgloss.Right)

	SpeedUnitStyle = lipgloss.NewStyle().
			Foreground(ColorDim).
			Width(6)

	// Graph container style
	GraphBoxStyle = lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(ColorBorder).
			Padding(0, 1)

	GraphDownloadStyle = lipgloss.NewStyle().
				Foreground(ColorDownload)

	GraphUploadStyle = lipgloss.NewStyle().
				Foreground(ColorUpload)

	// Box styles for sections
	BoxStyle = lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(ColorBorder).
			Padding(0, 1).
			MarginTop(1)

	// Status bar style
	StatusBarStyle = lipgloss.NewStyle().
			Foreground(ColorDim).
			Background(ColorSurface).
			Padding(0, 1)

	// Help text style
	HelpStyle = lipgloss.NewStyle().
			Foreground(ColorDim)

	// Active/selected item
	SelectedStyle = lipgloss.NewStyle().
			Background(ColorSurface).
			Foreground(ColorHighlight)

	// Capacity bar styles
	CapacityBarEmpty = lipgloss.NewStyle().
				Foreground(ColorBorder)

	CapacityBarFilled = lipgloss.NewStyle().
				Foreground(ColorDownload)

	CapacityBarHigh = lipgloss.NewStyle().
			Foreground(ColorWarning)

	// Tab styles
	ActiveTabStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorHighlight).
			Background(ColorSurface).
			Padding(0, 2)

	InactiveTabStyle = lipgloss.NewStyle().
				Foreground(ColorDim).
				Padding(0, 2)

	// Peer list styles
	PeerNameStyle = lipgloss.NewStyle().
			Foreground(ColorForeground)

	PeerIPStyle = lipgloss.NewStyle().
			Foreground(ColorDim)

	PeerSpeedStyle = lipgloss.NewStyle().
			Foreground(ColorDownload)

	// Speed test progress
	ProgressStyle = lipgloss.NewStyle().
			Foreground(ColorHighlight)

	// Table styles
	TableHeaderStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(ColorHighlight).
				BorderStyle(lipgloss.NormalBorder()).
				BorderForeground(ColorBorder).
				BorderBottom(true).
				Padding(0, 1)

	TableRowStyle = lipgloss.NewStyle().
			Padding(0, 1)

	TableRowAltStyle = lipgloss.NewStyle().
				Background(ColorSurface).
				Padding(0, 1)

	TableCellStyle = lipgloss.NewStyle().
			Align(lipgloss.Left)

	// Panel styles for multi-pane layout
	PanelStyle = lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(ColorBorder).
			Padding(1, 2)

	PanelTitleStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(ColorHighlight).
				MarginBottom(1)
)

// Helper function to create a gradient effect
func GradientBar(ratio float64, width int, filledColor, emptyColor lipgloss.Color) string {
	filled := int(ratio * float64(width))
	if filled > width {
		filled = width
	}

	bar := ""
	for i := 0; i < filled; i++ {
		bar += lipgloss.NewStyle().Foreground(filledColor).Render("█")
	}
	for i := filled; i < width; i++ {
		bar += lipgloss.NewStyle().Foreground(emptyColor).Render("░")
	}
	return bar
}

// Create a sparkline from data
func Sparkline(data []float64, width int, color lipgloss.Color) string {
	if len(data) == 0 {
		return ""
	}

	// Find max for scaling
	max := 0.0
	for _, v := range data {
		if v > max {
			max = v
		}
	}
	if max == 0 {
		max = 1
	}

	// Sample data to fit width
	result := ""
	step := float64(len(data)) / float64(width)
	if step < 1 {
		step = 1
	}

	style := lipgloss.NewStyle().Foreground(color)

	for i := 0; i < width && int(float64(i)*step) < len(data); i++ {
		idx := int(float64(i) * step)
		if idx >= len(data) {
			idx = len(data) - 1
		}

		// Normalize to 0-7 range for sparkline chars
		normalized := int((data[idx] / max) * 7)
		if normalized > 7 {
			normalized = 7
		}
		if normalized < 0 {
			normalized = 0
		}

		result += style.Render(string(SparklineChars[normalized]))
	}

	return result
}

// Create a dual sparkline (download on top, upload on bottom)
func DualSparkline(downData, upData []float64, width int) string {
	downLine := Sparkline(downData, width, ColorDownload)
	upLine := Sparkline(upData, width, ColorUpload)
	return downLine + "\n" + upLine
}

// findMax finds the maximum value in the data
func findMax(data []float64) float64 {
	max := 0.0
	for _, v := range data {
		if v > max {
			max = v
		}
	}
	if max == 0 {
		max = 1
	}
	return max
}

// sampleData samples data to fit width
func sampleData(data []float64, width int) []float64 {
	if len(data) == 0 {
		return make([]float64, width)
	}
	result := make([]float64, width)
	step := float64(len(data)) / float64(width)
	if step < 1 {
		step = 1
	}
	for i := 0; i < width; i++ {
		idx := int(float64(i) * step)
		if idx >= len(data) {
			idx = len(data) - 1
		}
		result[i] = data[idx]
	}
	return result
}

// RenderLineGraph renders a line-style graph using Unicode characters
func RenderLineGraph(downData, upData []float64, width, height int) string {
	downSampled := sampleData(downData, width)
	upSampled := sampleData(upData, width)
	maxVal := findMax(append(downSampled, upSampled...))

	// Build each row from top to bottom
	rows := make([]string, height*2)
	downStyle := lipgloss.NewStyle().Foreground(ColorDownload)
	upStyle := lipgloss.NewStyle().Foreground(ColorUpload)

	// Download graph (top half)
	for row := 0; row < height; row++ {
		line := ""
		threshold := float64(height-row-1) / float64(height-1)
		for col := 0; col < width; col++ {
			normalized := downSampled[col] / maxVal
			if normalized >= threshold {
				line += downStyle.Render("─")
			} else {
				line += " "
			}
		}
		rows[row] = line
	}

	// Upload graph (bottom half)
	for row := 0; row < height; row++ {
		line := ""
		threshold := float64(height-row-1) / float64(height-1)
		for col := 0; col < width; col++ {
			normalized := upSampled[col] / maxVal
			if normalized >= threshold {
				line += upStyle.Render("─")
			} else {
				line += " "
			}
		}
		rows[height+row] = line
	}

	result := ""
	for i, row := range rows {
		result += row
		if i < len(rows)-1 {
			result += "\n"
		}
	}
	return result
}

// RenderAreaGraph renders an area-filled graph
func RenderAreaGraph(downData, upData []float64, width, height int) string {
	downSampled := sampleData(downData, width)
	upSampled := sampleData(upData, width)
	maxVal := findMax(append(downSampled, upSampled...))

	rows := make([]string, height*2)
	downStyle := lipgloss.NewStyle().Foreground(ColorDownload)
	upStyle := lipgloss.NewStyle().Foreground(ColorUpload)

	// Download graph (top half) - filled from bottom
	for row := 0; row < height; row++ {
		line := ""
		threshold := float64(height-row-1) / float64(height-1)
		for col := 0; col < width; col++ {
			normalized := downSampled[col] / maxVal
			if normalized >= threshold {
				line += downStyle.Render("█")
			} else {
				line += " "
			}
		}
		rows[row] = line
	}

	// Upload graph (bottom half)
	for row := 0; row < height; row++ {
		line := ""
		threshold := float64(height-row-1) / float64(height-1)
		for col := 0; col < width; col++ {
			normalized := upSampled[col] / maxVal
			if normalized >= threshold {
				line += upStyle.Render("█")
			} else {
				line += " "
			}
		}
		rows[height+row] = line
	}

	result := ""
	for i, row := range rows {
		result += row
		if i < len(rows)-1 {
			result += "\n"
		}
	}
	return result
}

// RenderMirrorGraph renders download up and upload down (mirrored)
func RenderMirrorGraph(downData, upData []float64, width, height int) string {
	downSampled := sampleData(downData, width)
	upSampled := sampleData(upData, width)
	maxVal := findMax(append(downSampled, upSampled...))

	rows := make([]string, height*2)
	downStyle := lipgloss.NewStyle().Foreground(ColorDownload)
	upStyle := lipgloss.NewStyle().Foreground(ColorUpload)

	// Download graph (top half) - grows down from top
	for row := 0; row < height; row++ {
		line := ""
		threshold := float64(row) / float64(height-1)
		for col := 0; col < width; col++ {
			normalized := downSampled[col] / maxVal
			if normalized >= threshold {
				line += downStyle.Render("▀")
			} else {
				line += " "
			}
		}
		rows[row] = line
	}

	// Upload graph (bottom half) - grows up from bottom
	for row := 0; row < height; row++ {
		line := ""
		threshold := float64(height-row-1) / float64(height-1)
		for col := 0; col < width; col++ {
			normalized := upSampled[col] / maxVal
			if normalized >= threshold {
				line += upStyle.Render("▄")
			} else {
				line += " "
			}
		}
		rows[height+row] = line
	}

	result := ""
	for i, row := range rows {
		result += row
		if i < len(rows)-1 {
			result += "\n"
		}
	}
	return result
}

// RenderStackedGraph renders download and upload stacked
func RenderStackedGraph(downData, upData []float64, width, height int) string {
	downSampled := sampleData(downData, width)
	upSampled := sampleData(upData, width)

	// For stacked, max is sum of both
	maxVal := 0.0
	for i := 0; i < len(downSampled); i++ {
		sum := downSampled[i] + upSampled[i]
		if sum > maxVal {
			maxVal = sum
		}
	}
	if maxVal == 0 {
		maxVal = 1
	}

	rows := make([]string, height)
	downStyle := lipgloss.NewStyle().Foreground(ColorDownload)
	upStyle := lipgloss.NewStyle().Foreground(ColorUpload)

	for row := 0; row < height; row++ {
		line := ""
		threshold := float64(height-row-1) / float64(height-1)
		for col := 0; col < width; col++ {
			downNorm := downSampled[col] / maxVal
			upNorm := upSampled[col] / maxVal
			totalNorm := downNorm + upNorm

			if totalNorm >= threshold && downNorm >= threshold {
				line += downStyle.Render("█")
			} else if totalNorm >= threshold {
				line += upStyle.Render("█")
			} else {
				line += " "
			}
		}
		rows[row] = line
	}

	result := ""
	for i, row := range rows {
		result += row
		if i < len(rows)-1 {
			result += "\n"
		}
	}
	return result
}

// RenderBarsGraph renders vertical bars for each data point
func RenderBarsGraph(downData, upData []float64, width, height int) string {
	downSampled := sampleData(downData, width/2)
	upSampled := sampleData(upData, width/2)
	maxVal := findMax(append(downSampled, upSampled...))

	rows := make([]string, height)
	downStyle := lipgloss.NewStyle().Foreground(ColorDownload)
	upStyle := lipgloss.NewStyle().Foreground(ColorUpload)

	for row := 0; row < height; row++ {
		line := ""
		threshold := float64(height-row-1) / float64(height-1)
		for col := 0; col < len(downSampled); col++ {
			// Download bar
			downNorm := downSampled[col] / maxVal
			if downNorm >= threshold {
				line += downStyle.Render("█")
			} else {
				line += " "
			}
			// Upload bar
			upNorm := upSampled[col] / maxVal
			if upNorm >= threshold {
				line += upStyle.Render("█")
			} else {
				line += " "
			}
		}
		rows[row] = line
	}

	result := ""
	for i, row := range rows {
		result += row
		if i < len(rows)-1 {
			result += "\n"
		}
	}
	return result
}

// RenderDotsGraph renders dots at data points
func RenderDotsGraph(downData, upData []float64, width, height int) string {
	downSampled := sampleData(downData, width)
	upSampled := sampleData(upData, width)
	maxVal := findMax(append(downSampled, upSampled...))

	rows := make([]string, height*2)
	downStyle := lipgloss.NewStyle().Foreground(ColorDownload)
	upStyle := lipgloss.NewStyle().Foreground(ColorUpload)

	// Download dots (top half)
	for row := 0; row < height; row++ {
		line := ""
		rowLevel := float64(height-row-1) / float64(height-1)
		for col := 0; col < width; col++ {
			normalized := downSampled[col] / maxVal
			// Show dot if value is at this level (within tolerance)
			diff := normalized - rowLevel
			if diff >= 0 && diff < 1.0/float64(height) {
				line += downStyle.Render("●")
			} else {
				line += " "
			}
		}
		rows[row] = line
	}

	// Upload dots (bottom half)
	for row := 0; row < height; row++ {
		line := ""
		rowLevel := float64(height-row-1) / float64(height-1)
		for col := 0; col < width; col++ {
			normalized := upSampled[col] / maxVal
			diff := normalized - rowLevel
			if diff >= 0 && diff < 1.0/float64(height) {
				line += upStyle.Render("●")
			} else {
				line += " "
			}
		}
		rows[height+row] = line
	}

	result := ""
	for i, row := range rows {
		result += row
		if i < len(rows)-1 {
			result += "\n"
		}
	}
	return result
}

// RenderStepGraph renders a step/staircase graph
func RenderStepGraph(downData, upData []float64, width, height int) string {
	downSampled := sampleData(downData, width)
	upSampled := sampleData(upData, width)
	maxVal := findMax(append(downSampled, upSampled...))

	rows := make([]string, height*2)
	downStyle := lipgloss.NewStyle().Foreground(ColorDownload)
	upStyle := lipgloss.NewStyle().Foreground(ColorUpload)

	// Download step graph (top half)
	for row := 0; row < height; row++ {
		line := ""
		threshold := float64(height-row-1) / float64(height-1)
		for col := 0; col < width; col++ {
			normalized := downSampled[col] / maxVal
			if normalized >= threshold {
				// Check if we're at the top of the step
				nextNorm := 0.0
				if col < width-1 {
					nextNorm = downSampled[col+1] / maxVal
				}
				if nextNorm < threshold {
					line += downStyle.Render("┐")
				} else {
					line += downStyle.Render("─")
				}
			} else {
				// Check if previous was higher
				prevNorm := 0.0
				if col > 0 {
					prevNorm = downSampled[col-1] / maxVal
				}
				if prevNorm >= threshold {
					line += downStyle.Render("│")
				} else {
					line += " "
				}
			}
		}
		rows[row] = line
	}

	// Upload step graph (bottom half)
	for row := 0; row < height; row++ {
		line := ""
		threshold := float64(height-row-1) / float64(height-1)
		for col := 0; col < width; col++ {
			normalized := upSampled[col] / maxVal
			if normalized >= threshold {
				nextNorm := 0.0
				if col < width-1 {
					nextNorm = upSampled[col+1] / maxVal
				}
				if nextNorm < threshold {
					line += upStyle.Render("┐")
				} else {
					line += upStyle.Render("─")
				}
			} else {
				prevNorm := 0.0
				if col > 0 {
					prevNorm = upSampled[col-1] / maxVal
				}
				if prevNorm >= threshold {
					line += upStyle.Render("│")
				} else {
					line += " "
				}
			}
		}
		rows[height+row] = line
	}

	result := ""
	for i, row := range rows {
		result += row
		if i < len(rows)-1 {
			result += "\n"
		}
	}
	return result
}
