package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// IPCPeer matches the peer data sent by the GUI
type IPCPeer struct {
	Hostname      string  `json:"hostname"`
	FriendlyName  string  `json:"friendlyName,omitempty"`
	IP            string  `json:"ip"`
	DownloadSpeed float64 `json:"downloadSpeed"`
	UploadSpeed   float64 `json:"uploadSpeed"`
	IsFluxBit     bool    `json:"isFluxBit"`
}

// IPCStats matches the data sent by the GUI
type IPCStats struct {
	DownloadSpeed   float64   `json:"downloadSpeed"`
	UploadSpeed     float64   `json:"uploadSpeed"`
	MaxDownload     float64   `json:"maxDownload"`
	MaxUpload       float64   `json:"maxUpload"`
	DownloadHistory []float64 `json:"downloadHistory"`
	UploadHistory   []float64 `json:"uploadHistory"`
	NetworkMode     string    `json:"networkMode"`
	Interface       string    `json:"interface"`
	TotalDownloaded uint64    `json:"totalDownloaded"`
	TotalUploaded   uint64    `json:"totalUploaded"`
	Peers           []IPCPeer `json:"peers"`
}

var (
	lastInBytes   uint64
	lastOutBytes  uint64
	lastCheckTime time.Time
	netMutex      sync.Mutex

	// Capacity defaults
	maxDownloadCapacity float64 = 12500000 // 100 Mbps default
	maxUploadCapacity   float64 = 1250000  // 10 Mbps default

	// IPC client for Windows
	ipcConn       net.Conn
	ipcConnMutex  sync.Mutex
	ipcConnected  bool
	lastIPCStats  IPCStats
	ipcStatsMutex sync.RWMutex
)

const ipcAddress = "127.0.0.1:19847"

// getNetworkStats returns current network statistics
func getNetworkStats() NetworkStats {
	stats := NetworkStats{
		NetworkMode:     "Internet",
		DownloadHistory: make([]float64, 60),
		UploadHistory:   make([]float64, 60),
		MaxDownload:     maxDownloadCapacity,
		MaxUpload:       maxUploadCapacity,
	}

	switch runtime.GOOS {
	case "linux", "android":
		stats = getLinuxNetworkStats(stats)
	case "darwin":
		stats = getDarwinNetworkStats(stats)
	case "windows":
		stats = getWindowsIPCStats(stats)
	default:
		// Fallback - no network stats
		stats.NetworkInterface = "unknown"
	}

	return stats
}

// connectToIPC connects to the FluxBit GUI IPC server
func connectToIPC() error {
	ipcConnMutex.Lock()
	defer ipcConnMutex.Unlock()

	if ipcConnected && ipcConn != nil {
		return nil
	}

	conn, err := net.DialTimeout("tcp", ipcAddress, 2*time.Second)
	if err != nil {
		return err
	}

	ipcConn = conn
	ipcConnected = true

	// Start reading stats in background
	go readIPCStats()

	return nil
}

// readIPCStats reads stats from the IPC connection
func readIPCStats() {
	reader := bufio.NewReader(ipcConn)

	for {
		ipcConnMutex.Lock()
		if !ipcConnected || ipcConn == nil {
			ipcConnMutex.Unlock()
			return
		}
		conn := ipcConn
		ipcConnMutex.Unlock()

		conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		line, err := reader.ReadBytes('\n')
		if err != nil {
			// Connection lost - try to reconnect
			ipcConnMutex.Lock()
			ipcConnected = false
			if ipcConn != nil {
				ipcConn.Close()
				ipcConn = nil
			}
			ipcConnMutex.Unlock()
			return
		}

		var stats IPCStats
		if err := json.Unmarshal(line, &stats); err == nil {
			ipcStatsMutex.Lock()
			lastIPCStats = stats
			ipcStatsMutex.Unlock()
		}
	}
}

// getWindowsIPCStats gets stats from the GUI via IPC
func getWindowsIPCStats(stats NetworkStats) NetworkStats {
	// Try to connect if not connected
	if !ipcConnected {
		if err := connectToIPC(); err != nil {
			stats.NetworkInterface = "Not connected to FluxBit GUI"
			stats.NetworkMode = "Disconnected"
			return stats
		}
	}

	// Get latest stats from IPC
	ipcStatsMutex.RLock()
	ipcStats := lastIPCStats
	ipcStatsMutex.RUnlock()

	stats.DownloadSpeed = ipcStats.DownloadSpeed
	stats.UploadSpeed = ipcStats.UploadSpeed
	stats.MaxDownload = ipcStats.MaxDownload
	stats.MaxUpload = ipcStats.MaxUpload
	stats.NetworkInterface = ipcStats.Interface
	stats.NetworkMode = ipcStats.NetworkMode
	stats.TotalDownloaded = ipcStats.TotalDownloaded
	stats.TotalUploaded = ipcStats.TotalUploaded

	// Copy history if available
	if len(ipcStats.DownloadHistory) > 0 {
		stats.DownloadHistory = ipcStats.DownloadHistory
	}
	if len(ipcStats.UploadHistory) > 0 {
		stats.UploadHistory = ipcStats.UploadHistory
	}

	// Copy peers
	stats.Peers = ipcStats.Peers

	// Update capacity from IPC
	if ipcStats.MaxDownload > 0 {
		maxDownloadCapacity = ipcStats.MaxDownload
	}
	if ipcStats.MaxUpload > 0 {
		maxUploadCapacity = ipcStats.MaxUpload
	}

	return stats
}

// getLinuxNetworkStats reads from /proc/net/dev on Linux
func getLinuxNetworkStats(stats NetworkStats) NetworkStats {
	netMutex.Lock()
	defer netMutex.Unlock()

	file, err := os.Open("/proc/net/dev")
	if err != nil {
		return stats
	}
	defer file.Close()

	var totalIn, totalOut uint64
	var primaryIface string

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		// Skip header lines
		if strings.Contains(line, "|") || strings.TrimSpace(line) == "" {
			continue
		}

		// Parse interface line
		parts := strings.Split(line, ":")
		if len(parts) != 2 {
			continue
		}

		iface := strings.TrimSpace(parts[0])
		// Skip loopback
		if iface == "lo" {
			continue
		}

		fields := strings.Fields(parts[1])
		if len(fields) < 10 {
			continue
		}

		bytesIn, _ := strconv.ParseUint(fields[0], 10, 64)
		bytesOut, _ := strconv.ParseUint(fields[8], 10, 64)

		// Prefer non-virtual interfaces
		if primaryIface == "" || (!strings.HasPrefix(iface, "veth") && !strings.HasPrefix(iface, "docker")) {
			if bytesIn > 0 || bytesOut > 0 {
				primaryIface = iface
			}
		}

		totalIn += bytesIn
		totalOut += bytesOut
	}

	now := time.Now()
	elapsed := now.Sub(lastCheckTime).Seconds()

	if elapsed > 0 && lastCheckTime.Unix() > 0 {
		if totalIn >= lastInBytes {
			stats.DownloadSpeed = float64(totalIn-lastInBytes) / elapsed
		}
		if totalOut >= lastOutBytes {
			stats.UploadSpeed = float64(totalOut-lastOutBytes) / elapsed
		}
	}

	lastInBytes = totalIn
	lastOutBytes = totalOut
	lastCheckTime = now
	stats.NetworkInterface = primaryIface
	stats.TotalDownloaded = totalIn
	stats.TotalUploaded = totalOut

	return stats
}

// getDarwinNetworkStats for macOS (uses netstat)
func getDarwinNetworkStats(stats NetworkStats) NetworkStats {
	// Simplified - would need to parse netstat -ib output
	stats.NetworkInterface = "en0"
	return stats
}

// updateStats returns a command to update network stats
func updateStats() tea.Cmd {
	return func() tea.Msg {
		stats := getNetworkStats()
		return statsUpdateMsg(stats)
	}
}

// Speed test functionality
func startSpeedTest() tea.Cmd {
	return func() tea.Msg {
		result := runSpeedTest()
		return speedTestUpdateMsg(result)
	}
}

func runSpeedTest() SpeedTestState {
	state := SpeedTestState{
		Running: true,
		Phase:   "download",
	}

	// Try Cloudflare speed test
	downloadSpeed := testDownloadSpeed()
	state.DownloadResult = downloadSpeed
	state.Progress = 0.5
	state.Phase = "upload"

	uploadSpeed := testUploadSpeed()
	state.UploadResult = uploadSpeed
	state.Progress = 1.0
	state.Phase = "complete"
	state.Running = false

	// Update global capacity if speed test succeeded
	if downloadSpeed > 0 {
		maxDownloadCapacity = downloadSpeed
	}
	if uploadSpeed > 0 {
		maxUploadCapacity = uploadSpeed
	}

	return state
}

func testDownloadSpeed() float64 {
	// Use Cloudflare speed test endpoint
	client := &http.Client{
		Timeout: 15 * time.Second,
	}

	// Download 10MB of data
	url := "https://speed.cloudflare.com/__down?bytes=10000000"
	start := time.Now()

	resp, err := client.Get(url)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()

	n, _ := io.Copy(io.Discard, resp.Body)
	elapsed := time.Since(start).Seconds()

	if elapsed > 0 {
		return float64(n) / elapsed
	}
	return 0
}

func testUploadSpeed() float64 {
	client := &http.Client{
		Timeout: 15 * time.Second,
	}

	// Upload 4MB of data
	data := make([]byte, 4*1024*1024)
	start := time.Now()

	resp, err := client.Post("https://speed.cloudflare.com/__up", "application/octet-stream", bytes.NewReader(data))
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	elapsed := time.Since(start).Seconds()

	if elapsed > 0 {
		return float64(len(data)) / elapsed
	}
	return 0
}

// RunFullSpeedTest runs a more thorough speed test with parallel connections
func RunFullSpeedTest(progressCb func(phase string, progress float64)) (download, upload float64) {
	numConnections := 8
	testDuration := 10.0

	if progressCb != nil {
		progressCb("download", 0)
	}

	// Download test
	client := &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        numConnections * 2,
			MaxIdleConnsPerHost: numConnections * 2,
			DisableCompression:  true,
		},
	}

	var totalBytes atomic.Int64
	var wg sync.WaitGroup
	done := make(chan struct{})

	// Launch parallel downloads
	for i := 0; i < numConnections; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, 1024*1024)

			for {
				select {
				case <-done:
					return
				default:
				}

				resp, err := client.Get("https://speed.cloudflare.com/__down?bytes=25000000")
				if err != nil {
					continue
				}

				for {
					select {
					case <-done:
						resp.Body.Close()
						return
					default:
					}
					n, err := resp.Body.Read(buf)
					if n > 0 {
						totalBytes.Add(int64(n))
					}
					if err != nil {
						break
					}
				}
				resp.Body.Close()
			}
		}()
	}

	// Wait for test duration
	time.Sleep(time.Duration(testDuration) * time.Second)
	close(done)
	wg.Wait()

	download = float64(totalBytes.Load()) / testDuration

	if progressCb != nil {
		progressCb("upload", 0.5)
	}

	// Upload test
	totalBytes.Store(0)
	done = make(chan struct{})
	uploadData := make([]byte, 4*1024*1024)

	for i := 0; i < numConnections; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			for {
				select {
				case <-done:
					return
				default:
				}

				resp, err := client.Post("https://speed.cloudflare.com/__up",
					"application/octet-stream",
					bytes.NewReader(uploadData))
				if err != nil {
					continue
				}
				io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				totalBytes.Add(int64(len(uploadData)))
			}
		}()
	}

	time.Sleep(time.Duration(testDuration) * time.Second)
	close(done)
	wg.Wait()

	upload = float64(totalBytes.Load()) / testDuration

	if progressCb != nil {
		progressCb("complete", 1.0)
	}

	// Update capacity
	if download > 0 {
		maxDownloadCapacity = download
	}
	if upload > 0 {
		maxUploadCapacity = upload
	}

	return download, upload
}

// GetNetworkInterfaces lists available network interfaces
func GetNetworkInterfaces() []string {
	var interfaces []string

	if runtime.GOOS == "linux" || runtime.GOOS == "android" {
		file, err := os.Open("/proc/net/dev")
		if err != nil {
			return interfaces
		}
		defer file.Close()

		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.Contains(line, ":") && !strings.Contains(line, "|") {
				parts := strings.Split(line, ":")
				iface := strings.TrimSpace(parts[0])
				if iface != "lo" {
					interfaces = append(interfaces, iface)
				}
			}
		}
	}

	return interfaces
}

// FormatBytes formats bytes to human-readable string
func FormatBytes(bytes uint64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := uint64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}
