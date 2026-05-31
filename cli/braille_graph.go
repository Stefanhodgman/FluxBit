package main

import "github.com/charmbracelet/lipgloss"

// Braille dot positions in a 2x4 matrix:
// 1 4
// 2 5
// 3 6
// 7 8
// Unicode: 0x2800 + (dot1*1 + dot2*2 + dot3*4 + dot4*8 + dot5*16 + dot6*32 + dot7*64 + dot8*128)

// getBrailleChar creates a braille character from dot pattern
func getBrailleChar(dots [8]bool) rune {
	value := 0x2800
	if dots[0] {
		value += 1
	}
	if dots[1] {
		value += 2
	}
	if dots[2] {
		value += 4
	}
	if dots[3] {
		value += 8
	}
	if dots[4] {
		value += 16
	}
	if dots[5] {
		value += 32
	}
	if dots[6] {
		value += 64
	}
	if dots[7] {
		value += 128
	}
	return rune(value)
}

// RenderBrailleGraph renders a high-resolution graph using braille characters
// Each character cell is 2x4 dots, providing 8x resolution over block characters
func RenderBrailleGraph(downData, upData []float64, width, height int) string {
	// Handle edge cases
	if len(downData) == 0 && len(upData) == 0 {
		// Return empty graph
		rows := make([]string, height)
		for i := 0; i < height; i++ {
			rows[i] = lipgloss.NewStyle().Foreground(ColorDim).Render(string(rune(0x2800)))
			for j := 1; j < width; j++ {
				rows[i] += lipgloss.NewStyle().Foreground(ColorDim).Render(string(rune(0x2800)))
			}
		}
		return joinRows(rows)
	}

	// Sample data to fit width (each character is 2 columns wide)
	downSampled := sampleData(downData, width*2)
	upSampled := sampleData(upData, width*2)

	// Handle single point case
	if len(downSampled) == 1 {
		downSampled = append(downSampled, downSampled[0])
	}
	if len(upSampled) == 1 {
		upSampled = append(upSampled, upSampled[0])
	}

	maxVal := findMax(append(downSampled, upSampled...))

	// Create grid for tracking which dots to light up
	// Each row has 4 vertical dots per character
	rows := make([]string, height)

	downStyle := lipgloss.NewStyle().Foreground(ColorDownload)
	upStyle := lipgloss.NewStyle().Foreground(ColorUpload)

	// Process each character cell
	for row := 0; row < height; row++ {
		line := ""
		for col := 0; col < width; col++ {
			// Each braille character covers 2 horizontal positions and 4 vertical positions
			leftIdx := col * 2
			rightIdx := col*2 + 1
			if rightIdx >= len(downSampled) {
				rightIdx = len(downSampled) - 1
			}

			// Calculate vertical positions for this character (0-3, top to bottom)
			// Row represents which character row we're in
			// Each character has 4 vertical levels (0=top, 3=bottom)
			baseY := row * 4

			var dots [8]bool
			hasDown := false
			hasUp := false

			// Process left column (dots 0,1,2,6)
			for dotY := 0; dotY < 4; dotY++ {
				yPos := baseY + dotY
				yLevel := float64(height*4-yPos-1) / float64(height*4-1)

				downNorm := downSampled[leftIdx] / maxVal
				upNorm := upSampled[leftIdx] / maxVal

				// Map dot positions: 0=top-left, 1=mid-top-left, 2=mid-bottom-left, 6=bottom-left
				dotIdx := dotY
				if dotY == 3 {
					dotIdx = 6
				}

				if downNorm >= yLevel {
					dots[dotIdx] = true
					hasDown = true
				} else if upNorm >= yLevel {
					dots[dotIdx] = true
					hasUp = true
				}
			}

			// Process right column (dots 3,4,5,7)
			if rightIdx < len(downSampled) {
				for dotY := 0; dotY < 4; dotY++ {
					yPos := baseY + dotY
					yLevel := float64(height*4-yPos-1) / float64(height*4-1)

					downNorm := downSampled[rightIdx] / maxVal
					upNorm := upSampled[rightIdx] / maxVal

					// Map dot positions: 3=top-right, 4=mid-top-right, 5=mid-bottom-right, 7=bottom-right
					dotIdx := dotY + 3
					if dotY == 3 {
						dotIdx = 7
					}

					if downNorm >= yLevel {
						dots[dotIdx] = true
						hasDown = true
					} else if upNorm >= yLevel {
						dots[dotIdx] = true
						hasUp = true
					}
				}
			}

			// Render character with appropriate color
			char := getBrailleChar(dots)
			if hasDown && !hasUp {
				line += downStyle.Render(string(char))
			} else if hasUp && !hasDown {
				line += upStyle.Render(string(char))
			} else if hasDown && hasUp {
				// Both present - use teal to indicate overlap
				line += lipgloss.NewStyle().Foreground(ColorTeal).Render(string(char))
			} else {
				// Empty cell
				line += lipgloss.NewStyle().Foreground(ColorDim).Render(string(rune(0x2800)))
			}
		}
		rows[row] = line
	}

	return joinRows(rows)
}

// RenderBrailleAreaGraph renders an area-filled braille graph with smooth curves
func RenderBrailleAreaGraph(downData, upData []float64, width, height int) string {
	// Handle edge cases
	if len(downData) == 0 && len(upData) == 0 {
		rows := make([]string, height)
		for i := 0; i < height; i++ {
			rows[i] = lipgloss.NewStyle().Foreground(ColorDim).Render(string(rune(0x2800)))
			for j := 1; j < width; j++ {
				rows[i] += lipgloss.NewStyle().Foreground(ColorDim).Render(string(rune(0x2800)))
			}
		}
		return joinRows(rows)
	}

	downSampled := sampleData(downData, width*2)
	upSampled := sampleData(upData, width*2)

	if len(downSampled) == 1 {
		downSampled = append(downSampled, downSampled[0])
	}
	if len(upSampled) == 1 {
		upSampled = append(upSampled, upSampled[0])
	}

	maxVal := findMax(append(downSampled, upSampled...))

	rows := make([]string, height)
	downStyle := lipgloss.NewStyle().Foreground(ColorDownload)
	upStyle := lipgloss.NewStyle().Foreground(ColorUpload)

	for row := 0; row < height; row++ {
		line := ""
		for col := 0; col < width; col++ {
			leftIdx := col * 2
			rightIdx := col*2 + 1
			if rightIdx >= len(downSampled) {
				rightIdx = len(downSampled) - 1
			}

			baseY := row * 4
			var dots [8]bool
			hasDown := false
			hasUp := false

			// Left column - fill from bottom up
			for dotY := 0; dotY < 4; dotY++ {
				yPos := baseY + dotY
				yLevel := float64(height*4-yPos-1) / float64(height*4-1)

				downNorm := downSampled[leftIdx] / maxVal
				upNorm := upSampled[leftIdx] / maxVal

				dotIdx := dotY
				if dotY == 3 {
					dotIdx = 6
				}

				// Fill all dots below the line
				if yLevel <= downNorm {
					dots[dotIdx] = true
					hasDown = true
				} else if yLevel <= upNorm {
					dots[dotIdx] = true
					hasUp = true
				}
			}

			// Right column - fill from bottom up
			if rightIdx < len(downSampled) {
				for dotY := 0; dotY < 4; dotY++ {
					yPos := baseY + dotY
					yLevel := float64(height*4-yPos-1) / float64(height*4-1)

					downNorm := downSampled[rightIdx] / maxVal
					upNorm := upSampled[rightIdx] / maxVal

					dotIdx := dotY + 3
					if dotY == 3 {
						dotIdx = 7
					}

					if yLevel <= downNorm {
						dots[dotIdx] = true
						hasDown = true
					} else if yLevel <= upNorm {
						dots[dotIdx] = true
						hasUp = true
					}
				}
			}

			char := getBrailleChar(dots)
			if hasDown && !hasUp {
				line += downStyle.Render(string(char))
			} else if hasUp && !hasDown {
				line += upStyle.Render(string(char))
			} else if hasDown && hasUp {
				line += lipgloss.NewStyle().Foreground(ColorTeal).Render(string(char))
			} else {
				line += lipgloss.NewStyle().Foreground(ColorDim).Render(string(rune(0x2800)))
			}
		}
		rows[row] = line
	}

	return joinRows(rows)
}

// joinRows joins rows with newlines
func joinRows(rows []string) string {
	result := ""
	for i, row := range rows {
		result += row
		if i < len(rows)-1 {
			result += "\n"
		}
	}
	return result
}
