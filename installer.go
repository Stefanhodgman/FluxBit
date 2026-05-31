package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// downloadNpcapInstaller downloads the Npcap installer with progress tracking
func downloadNpcapInstaller() (string, error) {
	url := "https://npcap.com/dist/npcap-1.79.exe" // Use specific version for stability, or scrape latest

	// Create temp file
	tempDir := os.TempDir()
	destPath := filepath.Join(tempDir, "npcap-installer.exe")

	out, err := os.Create(destPath)
	if err != nil {
		return "", err
	}
	defer out.Close()

	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("bad status: %s", resp.Status)
	}

	// Helper to track progress
	size := resp.ContentLength

	// Start tracking
	downloadingNpcap = true
	npcapDownloadProgress = 0.0
	// Force redraw
	if mainHwnd != 0 {
		invalidateRect.Call(uintptr(mainHwnd), 0, 0)
	}

	defer func() {
		downloadingNpcap = false
		npcapDownloadProgress = 0.0
		if mainHwnd != 0 {
			invalidateRect.Call(uintptr(mainHwnd), 0, 0)
		}
	}()

	// Copy with progress
	buf := make([]byte, 32*1024)
	var downloaded int64
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			_, wErr := out.Write(buf[:n])
			if wErr != nil {
				return "", wErr
			}
			downloaded += int64(n)
			if size > 0 {
				npcapDownloadProgress = float64(downloaded) / float64(size)
			}

			// Throttle repaints to avoid UI lag (e.g., every 100KB or so, effectively instant here)
			// But for simplicity just invalidate every chunk or so?
			// 32KB chunks are small. Let's invalidate.
			if mainHwnd != 0 {
				invalidateRect.Call(uintptr(mainHwnd), 0, 0)
			}
			// Small sleep to allow generic message pump to process paints if we are flooding it
			if n > 0 {
				time.Sleep(1 * time.Millisecond)
			}
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			return "", err
		}
	}

	return destPath, nil
}

func launchNpcapInstaller(path string) error {
	// Launch installer silently if possible, or normally
	// Npcap installer supports /opt flags? Usually /S for silent but user might want options
	// Let's launch normally so user sees license agreement
	cmd := exec.Command(path)
	return cmd.Start()
}
