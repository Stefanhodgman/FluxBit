package main

import (
	"bufio"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Global state for speed test server
var (
	speedTestListener   net.Listener
	lanSpeedTestRunning bool = false
)

// initSpeedTestServer starts the TCP server for incoming speed tests
func initSpeedTestServer() {
	go func() {
		var err error
		speedTestListener, err = net.Listen("tcp", fmt.Sprintf(":%d", SPEED_TEST_PORT))
		if err != nil {
			// Fail silently, maybe port is in use
			return
		}
		defer speedTestListener.Close()

		for {
			conn, err := speedTestListener.Accept()
			if err != nil {
				continue
			}
			go handleSpeedTestConnection(conn)
		}
	}()
}

// handleSpeedTestConnection handles an incoming speed test request
func handleSpeedTestConnection(conn net.Conn) {
	defer conn.Close()

	reader := bufio.NewReader(conn)

	// Read Header: PAYLOAD:|SIZE| or DOWNLOAD:|SIZE|
	headerStr, err := reader.ReadString('\n')
	if err != nil {
		return
	}
	headerStr = strings.TrimSpace(headerStr)

	parts := strings.Split(headerStr, "|")
	if len(parts) < 2 {
		return
	}

	sizeBytes, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return
	}

	if parts[0] == "PAYLOAD:" {
		// Upload test: receive data from client
		conn.Write([]byte("READY\n"))

		buffer := make([]byte, 32*1024) // 32KB buffer
		var received int64
		startTime := time.Now()

		for received < sizeBytes {
			n, err := conn.Read(buffer)
			if err != nil {
				if err == io.EOF {
					break
				}
				return
			}
			received += int64(n)
		}

		duration := time.Since(startTime)
		response := fmt.Sprintf("RECEIVED:|%d|%d|\n", received, duration.Milliseconds())
		conn.Write([]byte(response))

	} else if parts[0] == "DOWNLOAD:" {
		// Download test: send data to client
		conn.Write([]byte("READY\n"))

		// Wait for START signal
		startSignal, err := reader.ReadString('\n')
		if err != nil || strings.TrimSpace(startSignal) != "START" {
			return
		}

		// Send random data
		chunkSize := 64 * 1024 // 64KB
		chunk := make([]byte, chunkSize)
		rand.Read(chunk)

		var sent int64
		for sent < sizeBytes {
			remaining := sizeBytes - sent
			toSend := int64(chunkSize)
			if remaining < toSend {
				toSend = remaining
			}

			n, err := conn.Write(chunk[:toSend])
			if err != nil {
				return
			}
			sent += int64(n)
		}

		// Send completion marker
		conn.Write([]byte("DONE\n"))
	}
}

// runSpeedTestClient initiates a speed test to a target peer
func runSpeedTestClient(hwnd syscall.Handle, targetIP string, payloadMB int) {
	go func() {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", targetIP, SPEED_TEST_PORT), 5*time.Second)
		if err != nil {
			showError(hwnd, "Connection Failed", fmt.Sprintf("Could not connect to peer: %v", err))
			return
		}
		defer conn.Close()

		totalBytes := int64(payloadMB * 1024 * 1024)

		// 1. Send Header
		header := fmt.Sprintf("PAYLOAD:|%d|\n", totalBytes)
		conn.Write([]byte(header))

		// 2. Wait for READY
		reader := bufio.NewReader(conn)
		ready, err := reader.ReadString('\n')
		if err != nil || strings.TrimSpace(ready) != "READY" {
			showError(hwnd, "Protocol Error", "Peer did not accept the test request.")
			return
		}

		// 3. Send Data
		// Create a chunk of random data to reuse (avoid generating 100MB of random data which is slow)
		chunkSize := 64 * 1024 // 64KB
		chunk := make([]byte, chunkSize)
		rand.Read(chunk)

		var sent int64
		for sent < totalBytes {
			remaining := totalBytes - sent
			toSend := int64(chunkSize)
			if remaining < toSend {
				toSend = remaining
			}

			n, err := conn.Write(chunk[:toSend])
			if err != nil {
				showError(hwnd, "Transfer Error", fmt.Sprintf("Error sending data: %v", err))
				return
			}
			sent += int64(n)
		}

		// 4. Read Result
		resultStr, err := reader.ReadString('\n')
		if err != nil {
			showError(hwnd, "Result Error", "Did not receive result from peer.")
			return
		}

		// Parse result: RECEIVED:|BYTES|TIME_MS|
		resultParts := strings.Split(strings.TrimSpace(resultStr), "|")
		if len(resultParts) >= 3 && resultParts[0] == "RECEIVED:" {
			receivedBytes, _ := strconv.ParseInt(resultParts[1], 10, 64)
			timeMs, _ := strconv.ParseInt(resultParts[2], 10, 64)

			durationSeconds := float64(timeMs) / 1000.0
			speedBps := float64(receivedBytes) / durationSeconds
			speedMbps := speedBps * 8 / (1024 * 1024)

			msg := fmt.Sprintf("Speed Test Result:\n\n"+
				"Sent: %d MB\n"+
				"Time: %.2f s\n"+
				"Speed: %.2f Mbps",
				receivedBytes/(1024*1024), durationSeconds, speedMbps)

			showMessage(hwnd, "Test Complete", msg)
		}
	}()
}

func showError(hwnd syscall.Handle, title, msg string) {
	messageBoxW.Call(
		uintptr(hwnd),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(msg))),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(title))),
		MB_ICONWARNING,
	)
}

func showMessage(hwnd syscall.Handle, title, msg string) {
	messageBoxW.Call(
		uintptr(hwnd),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(msg))),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(title))),
		0, // MB_OK
	)
}

// LANSpeedTestResult holds results from LAN speed test
type LANSpeedTestResult struct {
	DownloadSpeed float64 // bytes per second
	UploadSpeed   float64 // bytes per second
	PeerIP        string
	PeerName      string
	Error         error
}

// runLANSpeedTest tests LAN speed against an available FluxCap peer
func runLANSpeedTest(hwnd syscall.Handle) {
	if lanSpeedTestRunning {
		return
	}
	lanSpeedTestRunning = true
	defer func() { lanSpeedTestRunning = false }()

	// Find available FluxCap peers
	peer := findBestFluxCapPeer()
	if peer == nil {
		if menuLogger != nil {
			menuLogger.Println("LAN speed test: No FluxCap peers available")
		}
		return
	}

	if menuLogger != nil {
		menuLogger.Printf("LAN speed test: Testing against peer %s (%s)", peer.Hostname, peer.IP)
	}

	// Test download (peer sends to us)
	downloadSpeed := testLANDownload(peer.IP, 50) // 50 MB
	if downloadSpeed > 0 && menuLogger != nil {
		menuLogger.Printf("LAN download speed: %.2f Mbps", downloadSpeed*8/1000000)
	}

	// Test upload (we send to peer)
	uploadSpeed := testLANUpload(peer.IP, 50) // 50 MB
	if uploadSpeed > 0 && menuLogger != nil {
		menuLogger.Printf("LAN upload speed: %.2f Mbps", uploadSpeed*8/1000000)
	}

	// Save to current gateway
	currentGatewayMu.RLock()
	gateway := currentGateway
	currentGatewayMu.RUnlock()

	if gateway != nil && (downloadSpeed > 0 || uploadSpeed > 0) {
		gatewayID := getGatewayIdentifier(gateway)
		cap := loadGatewayCapacity(gatewayID)
		if cap == nil {
			cap = &GatewayCapacity{
				GatewayMAC: gateway.MAC,
				GatewayIP:  gateway.IP,
				SSID:       gateway.SSID,
			}
		}

		if downloadSpeed > 0 {
			cap.LANDownCapacity = downloadSpeed
		}
		if uploadSpeed > 0 {
			cap.LANUpCapacity = uploadSpeed
		}
		cap.LastLANTest = time.Now()
		cap.LastSeen = time.Now()
		saveGatewayCapacity(cap)

		if menuLogger != nil {
			menuLogger.Printf("LAN speed test complete for gateway %s - Down: %.2f Mbps, Up: %.2f Mbps",
				gatewayID, downloadSpeed*8/1000000, uploadSpeed*8/1000000)
		}
	}
}

// findBestFluxCapPeer finds the best available FluxCap peer for testing
func findBestFluxCapPeer() *PeerInfo {
	peersMutex.RLock()
	defer peersMutex.RUnlock()

	var bestPeer *PeerInfo
	for _, peer := range activePeers {
		if peer.IsFluxCap && !isPeerStale(peer) {
			// Prefer peers with higher reported speeds
			if bestPeer == nil || peer.DownloadSpeed > bestPeer.DownloadSpeed {
				bestPeer = peer
			}
		}
	}
	return bestPeer
}

// testLANDownload tests download speed from a peer
func testLANDownload(targetIP string, sizeMB int) float64 {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", targetIP, SPEED_TEST_PORT), 5*time.Second)
	if err != nil {
		return 0
	}
	defer conn.Close()

	totalBytes := int64(sizeMB * 1024 * 1024)

	// Request download
	header := fmt.Sprintf("DOWNLOAD:|%d|\n", totalBytes)
	conn.Write([]byte(header))

	// Wait for READY
	reader := bufio.NewReader(conn)
	ready, err := reader.ReadString('\n')
	if err != nil || strings.TrimSpace(ready) != "READY" {
		return 0
	}

	// Send START
	conn.Write([]byte("START\n"))

	// Receive data and measure speed
	buffer := make([]byte, 64*1024) // 64KB buffer
	var received int64
	startTime := time.Now()

	for {
		n, err := conn.Read(buffer)
		if err != nil {
			break
		}
		received += int64(n)

		// Check for DONE marker in the data
		if n > 0 && strings.Contains(string(buffer[:n]), "DONE") {
			break
		}
		if received >= totalBytes {
			break
		}
	}

	duration := time.Since(startTime)
	if duration.Seconds() < 0.1 {
		return 0
	}

	return float64(received) / duration.Seconds()
}

// testLANUpload tests upload speed to a peer
func testLANUpload(targetIP string, sizeMB int) float64 {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", targetIP, SPEED_TEST_PORT), 5*time.Second)
	if err != nil {
		return 0
	}
	defer conn.Close()

	totalBytes := int64(sizeMB * 1024 * 1024)

	// Send upload header
	header := fmt.Sprintf("PAYLOAD:|%d|\n", totalBytes)
	conn.Write([]byte(header))

	// Wait for READY
	reader := bufio.NewReader(conn)
	ready, err := reader.ReadString('\n')
	if err != nil || strings.TrimSpace(ready) != "READY" {
		return 0
	}

	// Send data
	chunkSize := 64 * 1024 // 64KB
	chunk := make([]byte, chunkSize)
	rand.Read(chunk)

	var sent int64
	startTime := time.Now()

	for sent < totalBytes {
		remaining := totalBytes - sent
		toSend := int64(chunkSize)
		if remaining < toSend {
			toSend = remaining
		}

		n, err := conn.Write(chunk[:toSend])
		if err != nil {
			break
		}
		sent += int64(n)
	}

	// Read result
	resultStr, err := reader.ReadString('\n')
	if err != nil {
		return 0
	}

	resultParts := strings.Split(strings.TrimSpace(resultStr), "|")
	if len(resultParts) >= 3 && resultParts[0] == "RECEIVED:" {
		receivedBytes, _ := strconv.ParseInt(resultParts[1], 10, 64)
		timeMs, _ := strconv.ParseInt(resultParts[2], 10, 64)

		if timeMs > 0 {
			durationSeconds := float64(timeMs) / 1000.0
			return float64(receivedBytes) / durationSeconds
		}
	}

	duration := time.Since(startTime)
	if duration.Seconds() < 0.1 {
		return 0
	}

	return float64(sent) / duration.Seconds()
}

// scheduleLANSpeedTest checks if LAN speed test should run and schedules it
func scheduleLANSpeedTest(hwnd syscall.Handle) {
	// Only run if we have FluxCap peers
	peer := findBestFluxCapPeer()
	if peer == nil {
		return
	}

	// Check gateway's last LAN test time
	currentGatewayMu.RLock()
	gateway := currentGateway
	currentGatewayMu.RUnlock()

	if gateway == nil {
		return
	}

	gatewayID := getGatewayIdentifier(gateway)
	cap := loadGatewayCapacity(gatewayID)

	// Test every 24 hours or if never tested
	needsTest := cap == nil || cap.LANDownCapacity == 0 || time.Since(cap.LastLANTest) > 24*time.Hour
	if needsTest {
		go runLANSpeedTest(hwnd)
	}
}

// getLANCapacity returns the LAN capacity for the current gateway
func getLANCapacity() (downCap, upCap float64) {
	currentGatewayMu.RLock()
	gateway := currentGateway
	currentGatewayMu.RUnlock()

	if gateway == nil {
		return 125000000, 125000000 // Default 1 Gbps
	}

	gatewayID := getGatewayIdentifier(gateway)
	cap := loadGatewayCapacity(gatewayID)
	if cap == nil || cap.LANDownCapacity == 0 {
		return 125000000, 125000000 // Default 1 Gbps
	}

	return cap.LANDownCapacity, cap.LANUpCapacity
}
