package main

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcap"
)

// Gateway detection structures for Windows API
type MIB_IPFORWARDROW struct {
	ForwardDest      uint32
	ForwardMask      uint32
	ForwardPolicy    uint32
	ForwardNextHop   uint32 // Gateway IP
	ForwardIfIndex   uint32 // Interface index
	ForwardType      uint32
	ForwardProto     uint32
	ForwardAge       uint32
	ForwardNextHopAS uint32
	ForwardMetric1   uint32
	ForwardMetric2   uint32
	ForwardMetric3   uint32
	ForwardMetric4   uint32
	ForwardMetric5   uint32
}

type MIB_IPFORWARDTABLE struct {
	NumEntries uint32
	Table      [1]MIB_IPFORWARDROW
}

// Gateway info structure
type GatewayInfo struct {
	IP   string // Gateway IP address
	MAC  string // Gateway MAC address (from ARP)
	SSID string // WiFi SSID if applicable
}

// Gateway capacity stored per network
type GatewayCapacity struct {
	GatewayMAC       string    // Primary key - MAC is stable across DHCP
	GatewayIP        string    // Current IP (informational)
	SSID             string    // WiFi network name
	DownloadCapacity float64   // Internet download (bytes per second)
	UploadCapacity   float64   // Internet upload (bytes per second)
	LANDownCapacity  float64   // LAN download (bytes per second)
	LANUpCapacity    float64   // LAN upload (bytes per second)
	LastSpeedTest    time.Time // When last tested (internet)
	LastLANTest      time.Time // When last tested (LAN)
	LastSeen         time.Time // Last connection time
}

var (
	getIpForwardTable = iphlpapi.NewProc("GetIpForwardTable")

	// Current gateway tracking
	currentGateway     *GatewayInfo
	currentGatewayMu   sync.RWMutex
	gatewayLogger      *log.Logger
	lastGatewayCheckIP string // Track last known gateway IP for change detection
)

func initGatewayLogger() {
	if gatewayLogger == nil {
		gatewayLogger = log.New(GetSharedLogWriter(), "[GATEWAY] ", log.LstdFlags)
	}
}

// getDefaultGateway returns the default gateway IP from the routing table
func getDefaultGateway() (string, error) {
	initGatewayLogger()

	var size uint32 = 0
	getIpForwardTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)

	if size == 0 {
		return "", fmt.Errorf("failed to get routing table size")
	}

	buf := make([]byte, size)
	ret, _, _ := getIpForwardTable.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
		0,
	)

	if ret != 0 {
		return "", fmt.Errorf("GetIpForwardTable failed: %d", ret)
	}

	table := (*MIB_IPFORWARDTABLE)(unsafe.Pointer(&buf[0]))

	// Find default route (0.0.0.0/0.0.0.0) with lowest metric
	var gatewayIP uint32
	var lowestMetric uint32 = 0xFFFFFFFF

	rowSize := uint32(unsafe.Sizeof(MIB_IPFORWARDROW{}))
	for i := uint32(0); i < table.NumEntries; i++ {
		offset := uintptr(i) * uintptr(rowSize)
		row := (*MIB_IPFORWARDROW)(unsafe.Pointer(
			uintptr(unsafe.Pointer(&table.Table[0])) + offset,
		))

		// Default route: destination = 0.0.0.0, mask = 0.0.0.0
		if row.ForwardDest == 0 && row.ForwardMask == 0 {
			if row.ForwardMetric1 < lowestMetric {
				lowestMetric = row.ForwardMetric1
				gatewayIP = row.ForwardNextHop
			}
		}
	}

	if gatewayIP == 0 {
		return "", fmt.Errorf("no default gateway found")
	}

	// Convert IP to string (little-endian on Windows)
	ip := fmt.Sprintf("%d.%d.%d.%d",
		byte(gatewayIP&0xFF),
		byte((gatewayIP>>8)&0xFF),
		byte((gatewayIP>>16)&0xFF),
		byte((gatewayIP>>24)&0xFF),
	)

	gatewayLogger.Printf("Default gateway detected: %s (metric: %d)", ip, lowestMetric)
	return ip, nil
}

// getGatewayMAC looks up the MAC address for a given IP from the ARP table
func getGatewayMAC(gatewayIP string) (string, error) {
	initGatewayLogger()

	// Parse IP to uint32
	ip := net.ParseIP(gatewayIP)
	if ip == nil {
		return "", fmt.Errorf("invalid IP address: %s", gatewayIP)
	}
	ip4 := ip.To4()
	if ip4 == nil {
		return "", fmt.Errorf("not an IPv4 address: %s", gatewayIP)
	}
	targetIP := uint32(ip4[0]) | uint32(ip4[1])<<8 | uint32(ip4[2])<<16 | uint32(ip4[3])<<24

	// Get ARP table
	var size uint32 = 0
	getIpNetTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)

	if size == 0 {
		return "", fmt.Errorf("failed to get ARP table size")
	}

	buf := make([]byte, size)
	ret, _, _ := getIpNetTable.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
		0,
	)

	if ret != 0 {
		return "", fmt.Errorf("GetIpNetTable failed: %d", ret)
	}

	// Use peers.go structure (MIB_IPNETTABLE)
	type arpTable struct {
		NumEntries uint32
		Table      [1]struct {
			Index       uint32
			PhysAddrLen uint32
			PhysAddr    [8]byte
			Addr        uint32
			Type        uint32
		}
	}

	table := (*arpTable)(unsafe.Pointer(&buf[0]))
	rowSize := uint32(56) // Size of MIB_IPNETROW

	for i := uint32(0); i < table.NumEntries; i++ {
		offset := uintptr(i) * uintptr(rowSize)
		row := (*struct {
			Index       uint32
			PhysAddrLen uint32
			PhysAddr    [8]byte
			Addr        uint32
			Type        uint32
		})(unsafe.Pointer(uintptr(unsafe.Pointer(&table.Table[0])) + offset))

		if row.Addr == targetIP && row.PhysAddrLen >= 6 {
			mac := fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X",
				row.PhysAddr[0], row.PhysAddr[1], row.PhysAddr[2],
				row.PhysAddr[3], row.PhysAddr[4], row.PhysAddr[5])
			gatewayLogger.Printf("Gateway MAC resolved: %s -> %s", gatewayIP, mac)
			return mac, nil
		}
	}

	return "", fmt.Errorf("MAC not found for %s in ARP table", gatewayIP)
}

// getWiFiSSID returns the current WiFi network name (empty if not on WiFi)
func getWiFiSSID() string {
	initGatewayLogger()

	// Use netsh command - Windows native WiFi API is complex
	cmd := exec.Command("netsh", "wlan", "show", "interfaces")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	output, err := cmd.Output()
	if err != nil {
		// Not on WiFi or netsh not available
		return ""
	}

	// Parse output for SSID line
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		// Look for "SSID" but not "BSSID"
		if strings.HasPrefix(line, "SSID") && !strings.HasPrefix(line, "BSSID") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) >= 2 {
				ssid := strings.TrimSpace(parts[1])
				if ssid != "" {
					gatewayLogger.Printf("WiFi SSID detected: %s", ssid)
					return ssid
				}
			}
		}
	}

	return ""
}

// detectCurrentGateway detects the current gateway and returns its info
func detectCurrentGateway() (*GatewayInfo, error) {
	initGatewayLogger()

	gatewayIP, err := getDefaultGateway()
	if err != nil {
		return nil, err
	}

	// Try to get MAC from ARP table
	gatewayMAC, err := getGatewayMAC(gatewayIP)
	if err != nil {
		// MAC not in ARP table - ping gateway to populate ARP
		gatewayLogger.Printf("Gateway not in ARP table, pinging %s...", gatewayIP)
		pingCmd := exec.Command("ping", "-n", "1", "-w", "1000", gatewayIP)
		pingCmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		pingCmd.Run()

		// Retry MAC lookup
		gatewayMAC, err = getGatewayMAC(gatewayIP)
		if err != nil {
			// Use IP as fallback identifier
			gatewayLogger.Printf("Could not resolve gateway MAC, using IP as identifier")
			gatewayMAC = "IP:" + gatewayIP
		}
	}

	// Get WiFi SSID
	ssid := getWiFiSSID()

	info := &GatewayInfo{
		IP:   gatewayIP,
		MAC:  gatewayMAC,
		SSID: ssid,
	}

	gatewayLogger.Printf("Current gateway: IP=%s, MAC=%s, SSID=%s", info.IP, info.MAC, info.SSID)
	return info, nil
}

// getGatewayIdentifier returns a unique identifier for the current gateway
// Uses MAC if available, falls back to IP, includes SSID for disambiguation
func getGatewayIdentifier(info *GatewayInfo) string {
	if info == nil {
		return "unknown"
	}

	// Primary: MAC address (most stable)
	id := info.MAC

	// If same gateway IP used by different networks (rare), include SSID
	if info.SSID != "" {
		id = id + "|" + info.SSID
	}

	return id
}

// checkGatewayChanged checks if the gateway has changed since last check
func checkGatewayChanged() bool {
	initGatewayLogger()

	gatewayIP, err := getDefaultGateway()
	if err != nil {
		return false
	}

	currentGatewayMu.RLock()
	oldIP := lastGatewayCheckIP
	changed := gatewayIP != oldIP
	currentGatewayMu.RUnlock()

	if changed && oldIP != "" {
		gatewayLogger.Printf("Gateway change detected: %s -> %s", oldIP, gatewayIP)
	}

	return changed
}

// handleGatewayCheck is called periodically to detect network changes
func handleGatewayCheck(hwnd syscall.Handle) {
	initGatewayLogger()

	gatewayIP, err := getDefaultGateway()
	if err != nil {
		return // No gateway, nothing to check
	}

	currentGatewayMu.Lock()
	oldIP := lastGatewayCheckIP
	changed := gatewayIP != oldIP && oldIP != ""
	currentGatewayMu.Unlock()

	if !changed {
		return
	}

	gatewayLogger.Printf("Network change detected: %s -> %s", oldIP, gatewayIP)

	// Save current gateway's last seen time before switching
	if currentGateway != nil {
		oldGatewayID := getGatewayIdentifier(currentGateway)
		updateGatewayLastSeen(oldGatewayID)
	}

	// Detect new gateway info
	newGateway, err := detectCurrentGateway()
	if err != nil {
		gatewayLogger.Printf("Failed to detect new gateway: %v", err)
		return
	}

	// Update current gateway
	currentGatewayMu.Lock()
	currentGateway = newGateway
	lastGatewayCheckIP = newGateway.IP
	currentGatewayMu.Unlock()

	newGatewayID := getGatewayIdentifier(newGateway)
	gatewayLogger.Printf("Switched to gateway: %s (ID: %s)", newGateway.IP, newGatewayID)

	// Try to load capacity for new gateway
	if cap := loadGatewayCapacity(newGatewayID); cap != nil {
		maxDownloadCapacity = cap.DownloadCapacity
		maxUploadCapacity = cap.UploadCapacity
		lastSpeedTestTime = cap.LastSpeedTest
		gatewayLogger.Printf("Loaded capacity for gateway %s: Down=%.2f Mbps, Up=%.2f Mbps",
			newGatewayID, maxDownloadCapacity*8/1000000, maxUploadCapacity*8/1000000)

		// Update last seen
		updateGatewayLastSeen(newGatewayID)
	} else {
		// New network - reset to defaults and schedule speed test
		gatewayLogger.Printf("New network detected - scheduling speed test")
		maxDownloadCapacity = 125000 // 1 Mbps default
		maxUploadCapacity = 125000

		// Schedule speed test after a short delay (let network stabilize)
		go func() {
			time.Sleep(5 * time.Second)
			gatewayLogger.Printf("Running speed test for new network...")
			runAutoSpeedTest(hwnd)
		}()
	}
}

// Global variables referenced by these functions
// These are declared in main.go and used here

// From main.go:
// var (
//     pcapHandle     *pcap.Handle
//     pcapAvailable  bool
//     pcapChecked    bool
//     pcapMutex      sync.Mutex
//     pcapLanIn      uint64
//     pcapLanOut     uint64
//     pcapInetIn     uint64
//     pcapInetOut    uint64
//     localIPs       map[string]bool
//     networkMode    int           = NET_MODE_INTERNET
//     interfaceConfig InterfaceConfig
//     getIfTable     *syscall.LazyProc (from iphlpapi.dll)
// )

// checkNpcapInstalled checks if Npcap is installed and available
func checkNpcapInstalled(force bool) bool {
	if captureLog == nil {
		initSpeedTestLog()
	}

	if pcapChecked && !force {
		captureLog.Printf("Npcap check cached: available=%v", pcapAvailable)
		return pcapAvailable
	}

	// Reset state if forcing check
	if force {
		captureLog.Printf("Forcing Npcap check (reset state)")
		pcapAvailable = false
	}
	pcapChecked = true

	captureLog.Printf("Checking for Npcap installation...")
	devices, err := pcap.FindAllDevs()
	if err != nil || len(devices) == 0 {
		captureLog.Printf("Npcap not available: err=%v, devices=%d", err, len(devices))
		pcapAvailable = false
		return false
	}

	captureLog.Printf("Npcap is available, found %d devices", len(devices))
	pcapAvailable = true
	return true
}

// isPrivateIPStr checks if an IP string is in private ranges
func isPrivateIPStr(ip string) bool {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return false
	}
	ip4 := parsed.To4()
	if ip4 == nil {
		return false
	}

	if ip4[0] == 10 {
		return true
	}
	if ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31 {
		return true
	}
	if ip4[0] == 192 && ip4[1] == 168 {
		return true
	}
	if ip4[0] == 127 {
		return true
	}
	if ip4[0] == 169 && ip4[1] == 254 {
		return true
	}
	// Multicast (224.0.0.0 - 239.255.255.255) - local network traffic
	if ip4[0] >= 224 && ip4[0] <= 239 {
		return true
	}
	// Broadcast
	if ip4[0] == 255 {
		return true
	}
	return false
}

// initLocalIPs builds a set of local IP addresses
func initLocalIPs() {
	if interfaceLog == nil {
		initSpeedTestLog()
	}

	localIPs = make(map[string]bool)
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		interfaceLog.Printf("ERROR: Failed to get interface addresses for local IP list: %v", err)
		return
	}
	for _, addr := range addrs {
		if ipnet, ok := addr.(*net.IPNet); ok {
			localIPs[ipnet.IP.String()] = true
		}
	}
	interfaceLog.Printf("Initialized local IP list with %d addresses", len(localIPs))
}

// startPcapCapture starts packet capture on all interfaces
func startPcapCapture() error {
	if captureLog == nil {
		initSpeedTestLog()
	}

	captureLog.Printf("Starting packet capture...")

	if !checkNpcapInstalled(false) {
		err := fmt.Errorf("Npcap not installed")
		captureLog.Printf("ERROR: %v", err)
		return err
	}

	initLocalIPs()
	captureLog.Printf("Initialized local IP list: %d addresses", len(localIPs))

	devices, err := pcap.FindAllDevs()
	if err != nil {
		captureLog.Printf("ERROR: Failed to enumerate devices: %v", err)
		return err
	}
	interfaceLog.Printf("Found %d network devices", len(devices))

	// Find the main network interface - prefer 10.x and 192.168.x over 172.x (which is often virtual)
	var deviceName string

	// First pass: look for 10.x or 192.168.x (typical real LAN)
	interfaceLog.Printf("Pass 1: Looking for 10.x or 192.168.x interfaces...")
	for _, device := range devices {
		if strings.Contains(device.Name, "Loopback") {
			continue
		}
		for _, addr := range device.Addresses {
			ip := addr.IP.String()
			if strings.HasPrefix(ip, "127.") || strings.HasPrefix(ip, "169.254.") {
				continue
			}
			if strings.HasPrefix(ip, "10.") || strings.HasPrefix(ip, "192.168.") {
				deviceName = device.Name
				interfaceLog.Printf("Selected device: %s (IP: %s)", deviceName, ip)
				break
			}
		}
		if deviceName != "" {
			break
		}
	}

	// Second pass: if no 10.x/192.168.x found, try 172.16-31.x
	if deviceName == "" {
		interfaceLog.Printf("Pass 2: Looking for 172.16-31.x interfaces...")
		for _, device := range devices {
			if strings.Contains(device.Name, "Loopback") {
				continue
			}
			for _, addr := range device.Addresses {
				ip := addr.IP.String()
				if strings.HasPrefix(ip, "172.") {
					parsed := net.ParseIP(ip)
					if ip4 := parsed.To4(); ip4 != nil {
						if ip4[1] >= 16 && ip4[1] <= 31 {
							deviceName = device.Name
							interfaceLog.Printf("Selected device: %s (IP: %s)", deviceName, ip)
							break
						}
					}
				}
			}
			if deviceName != "" {
				break
			}
		}
	}

	// Final fallback: any device with addresses (not loopback)
	if deviceName == "" && len(devices) > 0 {
		interfaceLog.Printf("Pass 3: Fallback to any non-loopback interface...")
		for _, device := range devices {
			if strings.Contains(device.Name, "Loopback") {
				continue
			}
			if len(device.Addresses) > 0 {
				deviceName = device.Name
				interfaceLog.Printf("Selected device: %s (fallback)", deviceName)
				break
			}
		}
	}

	if deviceName == "" {
		err := fmt.Errorf("no suitable network device found")
		interfaceLog.Printf("ERROR: %v", err)
		return err
	}

	captureLog.Printf("Opening capture on device: %s", deviceName)
	handle, err := pcap.OpenLive(deviceName, 128, false, pcap.BlockForever)
	if err != nil {
		captureLog.Printf("ERROR: Failed to open device: %v", err)
		return err
	}

	captureLog.Printf("Setting BPF filter: 'ip or ip6'")
	err = handle.SetBPFFilter("ip or ip6")
	if err != nil {
		captureLog.Printf("ERROR: Failed to set BPF filter: %v", err)
		handle.Close()
		return err
	}

	pcapHandle = handle
	captureLog.Printf("Starting packet capture loop...")
	go pcapCaptureLoop()

	return nil
}

// pcapCaptureLoop processes captured packets
func pcapCaptureLoop() {
	if pcapHandle == nil {
		captureLog.Printf("ERROR: pcapCaptureLoop called with nil handle")
		return
	}

	captureLog.Printf("Packet capture loop started")
	packetSource := gopacket.NewPacketSource(pcapHandle, pcapHandle.LinkType())
	packetSource.NoCopy = true

	packetCount := 0
	for packet := range packetSource.Packets() {
		packetCount++

		// Log every 10000 packets to avoid spam
		if packetCount%10000 == 0 {
			captureLog.Printf("Processed %d packets", packetCount)
		}

		// Process IPv4
		if ipLayer := packet.Layer(layers.LayerTypeIPv4); ipLayer != nil {
			if ip, ok := ipLayer.(*layers.IPv4); ok {
				processPacket(ip.SrcIP.String(), ip.DstIP.String(), uint64(packet.Metadata().Length))
			}
			continue
		}

		// Process IPv6
		if ipLayer := packet.Layer(layers.LayerTypeIPv6); ipLayer != nil {
			if ip, ok := ipLayer.(*layers.IPv6); ok {
				processPacket(ip.SrcIP.String(), ip.DstIP.String(), uint64(packet.Metadata().Length))
			}
			continue
		}
	}

	captureLog.Printf("Packet capture loop ended, total packets processed: %d", packetCount)
}

// processPacket updates traffic counters based on packet direction
func processPacket(srcIP, dstIP string, length uint64) {
	isOutbound := localIPs[srcIP]
	isInbound := localIPs[dstIP]

	var remoteIP string
	if isOutbound {
		remoteIP = dstIP
	} else if isInbound {
		remoteIP = srcIP
	} else {
		return
	}

	isLAN := isPrivateIPStr(remoteIP)

	pcapMutex.Lock()
	if isLAN {
		if isOutbound {
			pcapLanOut += length
		} else {
			pcapLanIn += length
		}
	} else {
		if isOutbound {
			pcapInetOut += length
		} else {
			pcapInetIn += length
		}
	}
	pcapMutex.Unlock()
}

// stopPcapCapture stops packet capture
func stopPcapCapture() {
	if captureLog == nil {
		initSpeedTestLog()
	}

	if pcapHandle != nil {
		captureLog.Printf("Stopping packet capture...")
		pcapHandle.Close()
		pcapHandle = nil
		captureLog.Printf("Packet capture stopped successfully")
	} else {
		captureLog.Printf("No active packet capture to stop")
	}
}

// getPcapBytes returns traffic bytes based on network mode
func getPcapBytes() (in, out uint64) {
	pcapMutex.Lock()
	defer pcapMutex.Unlock()

	var result_in, result_out uint64
	switch networkMode {
	case NET_MODE_INTERNET:
		result_in, result_out = pcapInetIn, pcapInetOut
		if bandwidthLog != nil {
			bandwidthLog.Printf("Internet traffic: in=%d (%.2f MB), out=%d (%.2f MB)",
				result_in, float64(result_in)/1024/1024,
				result_out, float64(result_out)/1024/1024)
		}
	case NET_MODE_LAN:
		result_in, result_out = pcapLanIn, pcapLanOut
		if bandwidthLog != nil {
			bandwidthLog.Printf("LAN traffic: in=%d (%.2f MB), out=%d (%.2f MB)",
				result_in, float64(result_in)/1024/1024,
				result_out, float64(result_out)/1024/1024)
		}
	default:
		result_in, result_out = pcapLanIn + pcapInetIn, pcapLanOut + pcapInetOut
		if bandwidthLog != nil {
			bandwidthLog.Printf("Combined traffic: in=%d (%.2f MB), out=%d (%.2f MB) [LAN: %d/%d, Internet: %d/%d]",
				result_in, float64(result_in)/1024/1024,
				result_out, float64(result_out)/1024/1024,
				pcapLanIn, pcapLanOut, pcapInetIn, pcapInetOut)
		}
	}

	return result_in, result_out
}

// getTrafficStats returns detailed traffic stats for LAN vs Internet
func getTrafficStats() (lanIn, lanOut, inetIn, inetOut uint64) {
	pcapMutex.Lock()
	defer pcapMutex.Unlock()

	if bandwidthLog != nil {
		bandwidthLog.Printf("Traffic stats - LAN: in=%.2f MB, out=%.2f MB | Internet: in=%.2f MB, out=%.2f MB",
			float64(pcapLanIn)/1024/1024, float64(pcapLanOut)/1024/1024,
			float64(pcapInetIn)/1024/1024, float64(pcapInetOut)/1024/1024)
	}

	return pcapLanIn, pcapLanOut, pcapInetIn, pcapInetOut
}

// getNetworkBytes returns byte counts - uses pcap if available for filtering
func getNetworkBytes() (uint64, uint64) {
	if bandwidthLog == nil {
		initSpeedTestLog()
	}

	// If pcap is running, always use pcap stats for consistency
	if pcapHandle != nil {
		bandwidthLog.Printf("Using pcap capture for network statistics")
		return getPcapBytes()
	}

	bandwidthLog.Printf("Using interface stats (pcap not available)")

	// Fallback to interface-level stats
	var size uint32 = 0
	getIfTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if size == 0 {
		interfaceLog.Printf("ERROR: Failed to get interface table size")
		return 0, 0
	}

	minTableSize := uint32(unsafe.Sizeof(MIB_IFTABLE{}))
	if size < minTableSize {
		interfaceLog.Printf("ERROR: Interface table size too small: %d < %d", size, minTableSize)
		return 0, 0
	}

	buf := make([]byte, size)
	ret, _, _ := getIfTable.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
		0,
	)
	if ret != 0 {
		interfaceLog.Printf("ERROR: GetIfTable failed with code %d", ret)
		return 0, 0
	}

	table := (*MIB_IFTABLE)(unsafe.Pointer(&buf[0]))
	rowSize := uint32(unsafe.Sizeof(MIB_IFROW{}))
	headerSize := uint32(unsafe.Offsetof(MIB_IFTABLE{}.Table))
	availableSpace := size - headerSize
	maxValidEntries := availableSpace / rowSize

	numEntries := table.NumEntries
	if numEntries > maxValidEntries {
		numEntries = maxValidEntries
	}

	interfaceLog.Printf("Processing %d interface entries", numEntries)

	var totalIn, totalOut uint64
	for i := uint32(0); i < numEntries; i++ {
		offset := uintptr(i) * uintptr(rowSize)
		if headerSize+uint32(offset)+rowSize > size {
			break
		}
		row := (*MIB_IFROW)(unsafe.Pointer(
			uintptr(unsafe.Pointer(&table.Table[0])) + offset,
		))
		totalIn += uint64(row.InOctets)
		totalOut += uint64(row.OutOctets)
	}

	bandwidthLog.Printf("Interface stats: in=%d (%.2f MB), out=%d (%.2f MB)",
		totalIn, float64(totalIn)/1024/1024,
		totalOut, float64(totalOut)/1024/1024)

	return totalIn, totalOut
}

// getLocalIP returns the local IP address (prefer private IP for security)
func getLocalIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		if interfaceLog != nil {
			interfaceLog.Printf("ERROR: Failed to get interface addresses: %v", err)
		}
		return "unknown"
	}
	var privateIP, publicIP string
	for _, addr := range addrs {
		if ipnet, ok := addr.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ip4 := ipnet.IP.To4(); ip4 != nil {
				if isPrivateIP(ip4) {
					if privateIP == "" {
						privateIP = ip4.String()
					}
				} else if publicIP == "" {
					publicIP = ip4.String()
				}
			}
		}
	}
	// Prefer private IP for security
	if privateIP != "" {
		if interfaceLog != nil {
			interfaceLog.Printf("Local IP detected: %s (private)", privateIP)
		}
		return privateIP
	}
	if publicIP != "" {
		if interfaceLog != nil {
			interfaceLog.Printf("Local IP detected: %s (public)", publicIP)
		}
		return publicIP
	}
	if interfaceLog != nil {
		interfaceLog.Printf("No local IP address found")
	}
	return "unknown"
}

// isPrivateIP checks if an IP address is in a private network range
func isPrivateIP(ip net.IP) bool {
	if ip4 := ip.To4(); ip4 != nil {
		// 10.0.0.0/8
		if ip4[0] == 10 {
			return true
		}
		// 172.16.0.0/12
		if ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31 {
			return true
		}
		// 192.168.0.0/16
		if ip4[0] == 192 && ip4[1] == 168 {
			return true
		}
		// 169.254.0.0/16 link-local
		if ip4[0] == 169 && ip4[1] == 254 {
			return true
		}
	}
	return false
}

// enumerateNetworkInterfaces returns all available network interfaces
func enumerateNetworkInterfaces() ([]NetworkInterface, error) {
	if interfaceLog == nil {
		initSpeedTestLog()
	}

	interfaceLog.Printf("Enumerating network interfaces...")
	ifaces, err := net.Interfaces()
	if err != nil {
		interfaceLog.Printf("ERROR: Failed to enumerate interfaces: %v", err)
		return nil, err
	}

	interfaceLog.Printf("Found %d total interfaces (including loopback and down interfaces)", len(ifaces))

	var result []NetworkInterface
	for _, iface := range ifaces {
		// Skip loopback and down interfaces
		if iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagUp == 0 {
			interfaceLog.Printf("Skipping interface %s (loopback=%v, up=%v)",
				iface.Name, iface.Flags&net.FlagLoopback != 0, iface.Flags&net.FlagUp != 0)
			continue
		}

		addrs, err := iface.Addrs()
		if err != nil {
			interfaceLog.Printf("Failed to get addresses for interface %s: %v", iface.Name, err)
			continue
		}

		for _, addr := range addrs {
			if ipnet, ok := addr.(*net.IPNet); ok {
				if ip4 := ipnet.IP.To4(); ip4 != nil {
					ni := NetworkInterface{
						Index:     iface.Index,
						Name:      iface.Name,
						IP:        ip4.String(),
						IsPrivate: isPrivateIP(ip4),
					}
					result = append(result, ni)
					interfaceLog.Printf("Found interface: %s [%s] (private=%v)", ni.Name, ni.IP, ni.IsPrivate)
					break // One IP per interface
				}
			}
		}
	}

	interfaceLog.Printf("Enumeration complete: %d usable interfaces found", len(result))
	return result, nil
}

// selectDiscoveryInterface selects the appropriate network interface for peer discovery
func selectDiscoveryInterface() (*net.Interface, error) {
	if interfaceLog == nil {
		initSpeedTestLog()
	}

	if interfaceConfig.Mode == "disabled" {
		interfaceLog.Printf("Peer discovery disabled in configuration")
		return nil, fmt.Errorf("peer discovery disabled")
	}

	interfaceLog.Printf("Selecting discovery interface (mode: %s)", interfaceConfig.Mode)

	ifaces, err := enumerateNetworkInterfaces()
	if err != nil {
		return nil, err
	}

	// In "auto" or "private_only" mode, select first private interface
	for _, ni := range ifaces {
		if ni.IsPrivate {
			iface, err := net.InterfaceByIndex(ni.Index)
			if err == nil {
				interfaceLog.Printf("Selected private interface: %s [%s]", ni.Name, ni.IP)
				return iface, nil
			}
			interfaceLog.Printf("Failed to get interface by index %d: %v", ni.Index, err)
		}
	}

	if interfaceConfig.Mode == "private_only" {
		interfaceLog.Printf("No private network interface found (private_only mode)")
		return nil, fmt.Errorf("no private network interface found")
	}

	// "auto" mode falls back to first available
	if len(ifaces) > 0 {
		interfaceLog.Printf("Falling back to first available interface: %s [%s]", ifaces[0].Name, ifaces[0].IP)
		return net.InterfaceByIndex(ifaces[0].Index)
	}

	interfaceLog.Printf("No network interfaces available")
	return nil, fmt.Errorf("no network interfaces available")
}

// getLocalIPForInterface returns the local IP for a specific interface
func getLocalIPForInterface(iface *net.Interface) string {
	if iface == nil {
		return getLocalIP()
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return "unknown"
	}
	for _, addr := range addrs {
		if ipnet, ok := addr.(*net.IPNet); ok {
			if ip4 := ipnet.IP.To4(); ip4 != nil {
				return ip4.String()
			}
		}
	}
	return "unknown"
}

// SpeedTestResult holds the results of a speed test
type SpeedTestResult struct {
	DownloadSpeed float64 // bytes per second
	UploadSpeed   float64 // bytes per second
	BytesUsed     int64   // total bandwidth used
	ServedColo    string  // Cloudflare PoP code that served the test (from the cf-ray header), informational only
	Engine        string  // which engine produced the result ("cloudflare", "speedtest.net")
	Error         error
}

// Speedtest.net server info
type SpeedtestServer struct {
	URL     string
	Lat     float64
	Lon     float64
	Name    string
	Country string
	Host    string
}

// Granular loggers for different network operations
var speedTestLog *log.Logger    // [SPEEDTEST] - Speed test operations
var captureLog *log.Logger       // [CAPTURE] - Packet capture operations
var bandwidthLog *log.Logger     // [BANDWIDTH] - Bandwidth calculations and updates
var interfaceLog *log.Logger     // [INTERFACE] - Network interface detection and selection
var networkLog *log.Logger       // Legacy logger for backward compatibility

// MultiWriter writes to multiple io.Writers
type MultiWriter struct {
	writers []io.Writer
}

func (mw *MultiWriter) Write(p []byte) (n int, err error) {
	for _, w := range mw.writers {
		n, err = w.Write(p)
		if err != nil {
			return
		}
	}
	return len(p), nil
}

func initSpeedTestLog() {
	f, err := os.OpenFile("speedtest.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		// Fallback: use shared log writer only
		speedTestLog = log.New(GetSharedLogWriter(), "[SPEEDTEST] ", log.LstdFlags)
		captureLog = log.New(GetSharedLogWriter(), "[CAPTURE] ", log.LstdFlags)
		bandwidthLog = log.New(GetSharedLogWriter(), "[BANDWIDTH] ", log.LstdFlags)
		interfaceLog = log.New(GetSharedLogWriter(), "[INTERFACE] ", log.LstdFlags)
		networkLog = speedTestLog // Legacy compatibility
		return
	}

	// Create multi-writer for file and shared log writer (which handles stdout + log buffer)
	multiWriter := &MultiWriter{
		writers: []io.Writer{f, GetSharedLogWriter()},
	}

	// Initialize all granular loggers
	speedTestLog = log.New(multiWriter, "[SPEEDTEST] ", log.LstdFlags)
	captureLog = log.New(multiWriter, "[CAPTURE] ", log.LstdFlags)
	bandwidthLog = log.New(multiWriter, "[BANDWIDTH] ", log.LstdFlags)
	interfaceLog = log.New(multiWriter, "[INTERFACE] ", log.LstdFlags)
	networkLog = speedTestLog // Legacy compatibility
}

// runStreamSpeedTest runs the WAN speed test. Cloudflare's globally-anycast
// endpoint is the primary engine: every user is auto-routed to a nearby PoP, so
// no per-region server of ours is required. The legacy Speedtest.net discovery
// path is retained as a typed fallback for the rare case where Cloudflare
// returns no usable result.
func runStreamSpeedTest(testDuration float64, skipUpload bool, progressCallback func(status string)) SpeedTestResult {
	result := runCloudflareSpeedTest(testDuration, skipUpload, progressCallback)
	if result.DownloadSpeed > 0 {
		return result
	}

	if speedTestLog != nil {
		speedTestLog.Printf("Cloudflare test produced no usable result, falling back to Speedtest.net discovery")
	}
	if progressCallback != nil {
		progressCallback("Retrying with fallback server...")
	}
	fallback := runSpeedtestNetTest(testDuration, skipUpload, progressCallback)
	if fallback.Engine == "" {
		fallback.Engine = "speedtest.net"
	}
	return fallback
}

// runSpeedtestNetTest uses Speedtest.net servers (kept for reference but not used by default)
func runSpeedtestNetTest(testDuration float64, skipUpload bool, progressCallback func(status string)) SpeedTestResult {
	if speedTestLog == nil {
		initSpeedTestLog()
	}

	result := SpeedTestResult{}
	numConnections := 8 // Ookla uses 4-8 connections
	warmupDuration := 2.0
	sampleInterval := 100 * time.Millisecond

	speedTestLog.Printf("=== Starting Speed Test ===")
	speedTestLog.Printf("Config: connections=%d, warmup=%.1fs, testDuration=%.1fs, skipUpload=%v",
		numConnections, warmupDuration, testDuration, skipUpload)

	if progressCallback != nil {
		progressCallback("Finding best server...")
	}

	// Find best Speedtest.net server
	speedTestLog.Printf("Finding best Speedtest.net server...")
	server := findBestSpeedtestServer()
	if server.URL == "" {
		speedTestLog.Printf("No Speedtest.net server found, falling back to Cloudflare")
		if progressCallback != nil {
			progressCallback("Using fallback server...")
		}
		return runCloudflareSpeedTest(testDuration, skipUpload, progressCallback)
	}

	speedTestLog.Printf("Selected server: %s (%s) - URL: %s", server.Name, server.Country, server.URL)

	if progressCallback != nil {
		progressCallback("Testing download speed...")
	}

	transport := &http.Transport{
		MaxIdleConns:          numConnections * 2,
		MaxIdleConnsPerHost:   numConnections * 2,
		MaxConnsPerHost:       numConnections * 2,
		DisableCompression:    true,
		DisableKeepAlives:     false,
		IdleConnTimeout:       90 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second, // Higher timeout for high-latency networks
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   time.Duration(testDuration+warmupDuration+60) * time.Second, // Extra time for slow connections
	}

	// Download sizes used by Speedtest.net (randomNxN.jpg)
	downloadSizes := []int{3500, 4000, 4000, 4000} // Focus on larger files

	var totalBytes atomic.Int64
	var wg sync.WaitGroup
	done := make(chan struct{})

	var samplesMu sync.Mutex
	var speedSamples []float64
	var lastSampleBytes int64
	var lastSampleTime time.Time

	// Launch parallel downloads
	for i := 0; i < numConnections; i++ {
		wg.Add(1)
		sizeIdx := i % len(downloadSizes)
		go func(idx int) {
			defer wg.Done()
			buf := make([]byte, 1024*1024)
			size := downloadSizes[idx]

			for {
				select {
				case <-done:
					return
				default:
				}

				// Speedtest.net format: /random{size}x{size}.jpg
				url := fmt.Sprintf("%s/random%dx%d.jpg", server.URL, size, size)
				req, err := http.NewRequest("GET", url, nil)
				if err != nil {
					continue
				}
				req.Header.Set("User-Agent", "Mozilla/5.0")
				req.Header.Set("Cache-Control", "no-cache")

				resp, err := client.Do(req)
				if err != nil {
					select {
					case <-done:
						return
					case <-time.After(10 * time.Millisecond):
						continue
					}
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
		}(sizeIdx)
	}

	// Warm-up phase
	speedTestLog.Printf("Starting warm-up phase (%.1fs)...", warmupDuration)
	time.Sleep(time.Duration(warmupDuration) * time.Second)
	warmupBytes := totalBytes.Load()
	speedTestLog.Printf("Warm-up complete. Bytes during warm-up: %d (%.2f MB)", warmupBytes, float64(warmupBytes)/1024/1024)

	// Reset and start measurement
	totalBytes.Store(0)
	startTime := time.Now()
	lastSampleTime = startTime
	lastSampleBytes = 0

	speedTestLog.Printf("Starting measurement phase (%.1fs)...", testDuration)

	// Sample collector
	go func() {
		ticker := time.NewTicker(sampleInterval)
		defer ticker.Stop()
		sampleCount := 0

		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				currentBytes := totalBytes.Load()
				currentTime := time.Now()
				elapsed := currentTime.Sub(lastSampleTime).Seconds()

				if elapsed > 0 {
					bytesInInterval := currentBytes - lastSampleBytes
					speed := float64(bytesInInterval) / elapsed
					speedMbps := speed * 8 / 1000000

					samplesMu.Lock()
					speedSamples = append(speedSamples, speed)
					sampleCount++
					samplesMu.Unlock()

					if sampleCount%10 == 0 {
						speedTestLog.Printf("Sample #%d: %.2f Mbps (bytes in interval: %d)", sampleCount, speedMbps, bytesInInterval)
					}

					lastSampleBytes = currentBytes
					lastSampleTime = currentTime
				}
			}
		}
	}()

	time.Sleep(time.Duration(testDuration) * time.Second)
	measurementEnd := time.Now()
	close(done)

	wg.Wait()
	downloadDuration := measurementEnd.Sub(startTime).Seconds()
	totalDownloadBytes := totalBytes.Load()

	speedTestLog.Printf("Download measurement complete:")
	speedTestLog.Printf("  - Total bytes: %d (%.2f MB)", totalDownloadBytes, float64(totalDownloadBytes)/1024/1024)
	speedTestLog.Printf("  - Duration: %.2fs", downloadDuration)
	speedTestLog.Printf("  - Simple avg: %.2f Mbps", float64(totalDownloadBytes)*8/downloadDuration/1000000)

	samplesMu.Lock()
	speedTestLog.Printf("  - Total samples: %d", len(speedSamples))
	finalSpeed := calculatePercentileSpeed(speedSamples, downloadDuration, totalDownloadBytes)
	samplesMu.Unlock()

	speedTestLog.Printf("  - Percentile speed: %.2f Mbps", finalSpeed*8/1000000)

	result.DownloadSpeed = finalSpeed
	result.BytesUsed = totalDownloadBytes

	// Upload test
	if !skipUpload {
		speedTestLog.Printf("=== Starting Upload Test ===")

		if progressCallback != nil {
			progressCallback("Testing upload speed...")
		}

		speedTestLog.Printf("Preparing upload data (1 MB chunks)...")
		// Speedtest.net upload uses POST to /upload.php
		uploadData := make([]byte, 1024*1024) // 1MB chunks
		for i := range uploadData {
			uploadData[i] = byte(i % 256)
		}

		var uploadBytes atomic.Int64
		var uploadWg sync.WaitGroup
		uploadDone := make(chan struct{})

		var uploadSamplesMu sync.Mutex
		var uploadSpeedSamples []float64
		var lastUploadSampleBytes int64
		var lastUploadSampleTime time.Time

		speedTestLog.Printf("Starting %d upload connections to %s...", numConnections, server.URL)
		for i := 0; i < numConnections; i++ {
			uploadWg.Add(1)
			go func(connId int) {
				defer uploadWg.Done()

				for {
					select {
					case <-uploadDone:
						return
					default:
					}

					// Speedtest.net upload format
					url := server.URL + "/upload.php"
					req, err := http.NewRequest("POST", url, bytes.NewReader(uploadData))
					if err != nil {
						if networkLog != nil {
							networkLog.Printf("Upload connection %d request error: %v", connId, err)
						}
						continue
					}
					req.Header.Set("Content-Type", "application/octet-stream")
					req.Header.Set("User-Agent", "Mozilla/5.0")

					resp, err := client.Do(req)
					if err != nil {
						if speedTestLog != nil {
							speedTestLog.Printf("Upload connection %d error: %v", connId, err)
						}
						select {
						case <-uploadDone:
							return
						case <-time.After(10 * time.Millisecond):
							continue
						}
					}
					io.Copy(io.Discard, resp.Body)
					resp.Body.Close()

					uploadBytes.Add(int64(len(uploadData)))
				}
			}(i)
		}

		// Upload warm-up
		speedTestLog.Printf("Starting upload warm-up phase (%.1fs)...", warmupDuration)
		time.Sleep(time.Duration(warmupDuration) * time.Second)
		uploadWarmupBytes := uploadBytes.Load()
		speedTestLog.Printf("Upload warm-up complete. Bytes: %d (%.2f MB, %.2f Mbps)",
			uploadWarmupBytes, float64(uploadWarmupBytes)/1024/1024,
			float64(uploadWarmupBytes)*8/warmupDuration/1000000)

		uploadBytes.Store(0)
		uploadStart := time.Now()
		lastUploadSampleTime = uploadStart
		lastUploadSampleBytes = 0

		speedTestLog.Printf("Starting upload measurement phase (%.1fs)...", testDuration)

		go func() {
			ticker := time.NewTicker(sampleInterval)
			defer ticker.Stop()
			uploadSampleCount := 0

			for {
				select {
				case <-uploadDone:
					return
				case <-ticker.C:
					currentBytes := uploadBytes.Load()
					currentTime := time.Now()
					elapsed := currentTime.Sub(lastUploadSampleTime).Seconds()

					if elapsed > 0 {
						bytesInInterval := currentBytes - lastUploadSampleBytes
						speed := float64(bytesInInterval) / elapsed
						speedMbps := speed * 8 / 1000000

						uploadSamplesMu.Lock()
						uploadSpeedSamples = append(uploadSpeedSamples, speed)
						uploadSampleCount++
						uploadSamplesMu.Unlock()

						if uploadSampleCount%10 == 0 {
							speedTestLog.Printf("Upload Sample #%d: %.2f Mbps (interval bytes: %d)",
								uploadSampleCount, speedMbps, bytesInInterval)
						}

						lastUploadSampleBytes = currentBytes
						lastUploadSampleTime = currentTime
					}
				}
			}
		}()

		time.Sleep(time.Duration(testDuration) * time.Second)
		uploadMeasurementEnd := time.Now()
		close(uploadDone)

		uploadWg.Wait()
		uploadDuration := uploadMeasurementEnd.Sub(uploadStart).Seconds()
		totalUploadBytes := uploadBytes.Load()

		speedTestLog.Printf("Upload complete:")
		speedTestLog.Printf("  - Total bytes: %d (%.2f MB)", totalUploadBytes, float64(totalUploadBytes)/1024/1024)
		speedTestLog.Printf("  - Duration: %.2fs", uploadDuration)
		speedTestLog.Printf("  - Simple avg: %.2f Mbps", float64(totalUploadBytes)*8/uploadDuration/1000000)

		uploadSamplesMu.Lock()
		speedTestLog.Printf("  - Samples collected: %d", len(uploadSpeedSamples))
		uploadFinalSpeed := calculatePercentileSpeed(uploadSpeedSamples, uploadDuration, totalUploadBytes)
		uploadSamplesMu.Unlock()

		speedTestLog.Printf("  - Percentile speed: %.2f Mbps", uploadFinalSpeed*8/1000000)

		result.UploadSpeed = uploadFinalSpeed
		result.BytesUsed += totalUploadBytes
	}

	speedTestLog.Printf("=== Speed Test Complete ===")
	speedTestLog.Printf("Final Results:")
	speedTestLog.Printf("  - Download: %.2f Mbps", result.DownloadSpeed*8/1000000)
	speedTestLog.Printf("  - Upload: %.2f Mbps", result.UploadSpeed*8/1000000)
	speedTestLog.Printf("  - Total Bandwidth Used: %.2f MB", float64(result.BytesUsed)/1024/1024)

	if progressCallback != nil {
		progressCallback("Speed test complete!")
	}

	return result
}

// findBestSpeedtestServer finds the fastest nearby Speedtest.net server
func findBestSpeedtestServer() SpeedtestServer {
	if speedTestLog == nil {
		initSpeedTestLog()
	}

	client := &http.Client{Timeout: 30 * time.Second} // Higher timeout for high-latency networks

	// Get server list
	speedTestLog.Printf("Fetching server list from speedtest.net...")
	resp, err := client.Get("https://www.speedtest.net/speedtest-servers-static.php")
	if err != nil {
		speedTestLog.Printf("Error fetching server list: %v", err)
		return SpeedtestServer{}
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		speedTestLog.Printf("Error reading server list: %v", err)
		return SpeedtestServer{}
	}

	speedTestLog.Printf("Server list response size: %d bytes", len(body))

	// Parse servers (simple extraction)
	servers := parseSpeedtestServers(string(body))
	speedTestLog.Printf("Parsed %d servers from list", len(servers))

	if len(servers) == 0 {
		speedTestLog.Printf("No servers found!")
		return SpeedtestServer{}
	}

	// Test latency on first 5 servers and pick best
	var bestServer SpeedtestServer
	bestLatency := time.Duration(999 * time.Second)

	testCount := 5
	if len(servers) < testCount {
		testCount = len(servers)
	}

	speedTestLog.Printf("Testing latency to %d servers...", testCount)
	for i := 0; i < testCount; i++ {
		server := servers[i]
		latency := testServerLatency(client, server.URL)
		speedTestLog.Printf("  Server %d: %s (%s) - %s - latency: %v", i+1, server.Name, server.Country, server.URL, latency)
		if latency < bestLatency {
			bestLatency = latency
			bestServer = server
		}
	}

	speedTestLog.Printf("Best server: %s with latency %v", bestServer.Name, bestLatency)
	return bestServer
}

// parseSpeedtestServers extracts server info from XML
func parseSpeedtestServers(xml string) []SpeedtestServer {
	var servers []SpeedtestServer

	// Simple parsing - find server entries
	idx := 0
	for {
		start := strings.Index(xml[idx:], "<server ")
		if start == -1 {
			break
		}
		start += idx
		end := strings.Index(xml[start:], "/>")
		if end == -1 {
			break
		}
		end += start

		entry := xml[start : end+2]

		// Extract attributes
		url := extractAttr(entry, "url")
		host := extractAttr(entry, "host")
		name := extractAttr(entry, "name")
		country := extractAttr(entry, "country")

		if url != "" {
			// Get base URL (remove /upload.php if present)
			baseURL := strings.TrimSuffix(url, "/upload.php")
			baseURL = strings.TrimSuffix(baseURL, "/")

			servers = append(servers, SpeedtestServer{
				URL:     baseURL,
				Host:    host,
				Name:    name,
				Country: country,
			})
		}

		idx = end + 2
		if len(servers) >= 20 { // Limit to first 20
			break
		}
	}

	return servers
}

// extractAttr extracts an attribute value from XML
func extractAttr(xml, attr string) string {
	key := attr + `="`
	start := strings.Index(xml, key)
	if start == -1 {
		return ""
	}
	start += len(key)
	end := strings.Index(xml[start:], `"`)
	if end == -1 {
		return ""
	}
	return xml[start : start+end]
}

// testServerLatency tests latency to a server
func testServerLatency(client *http.Client, baseURL string) time.Duration {
	url := baseURL + "/latency.txt?x=" + fmt.Sprintf("%d", time.Now().UnixMilli())

	start := time.Now()
	resp, err := client.Get(url)
	if err != nil {
		return 999 * time.Second
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	return time.Since(start)
}

// newSpeedTestTransport builds an HTTP transport for a single speed-test
// connection. ALPN is pinned to http/1.1 so that each goroutine holds a real,
// independent TCP socket: speed.cloudflare.com offers HTTP/2, and Go's shared
// transport would otherwise multiplex all connections over a couple of h2
// streams, badly under-measuring fast (gigabit+) lines.
func newSpeedTestTransport() *http.Transport {
	return &http.Transport{
		MaxIdleConns:          2,
		MaxIdleConnsPerHost:   2,
		MaxConnsPerHost:       2,
		DisableCompression:    true,
		DisableKeepAlives:     false,
		IdleConnTimeout:       90 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		ForceAttemptHTTP2:     false,
		TLSClientConfig:       &tls.Config{NextProtos: []string{"http/1.1"}},
	}
}

// countingReader wraps an io.Reader and credits bytes to an atomic counter as
// the transport consumes them (i.e. as they are written to the socket). Used
// for the upload test so throughput reflects bytes actually in flight, rather
// than crediting a whole chunk only after the POST has fully completed.
type countingReader struct {
	r       io.Reader
	counter *atomic.Int64
}

func (cr *countingReader) Read(p []byte) (int, error) {
	n, err := cr.r.Read(p)
	if n > 0 {
		cr.counter.Add(int64(n))
	}
	return n, err
}

// parseCFColo extracts the 3-letter Cloudflare colo (PoP) code from a cf-ray
// header value such as "8e1f0a2b3c4d5e6f-FRA". Returns "" if absent. The colo
// is stored on the result purely as informational metadata about which
// Cloudflare edge location served the test.
func parseCFColo(cfRay string) string {
	cfRay = strings.TrimSpace(cfRay)
	if i := strings.LastIndex(cfRay, "-"); i >= 0 && i+1 < len(cfRay) {
		return strings.ToUpper(cfRay[i+1:])
	}
	return ""
}

// runCloudflareSpeedTest uses Cloudflare's speed test endpoint
func runCloudflareSpeedTest(testDuration float64, skipUpload bool, progressCallback func(status string)) SpeedTestResult {
	if speedTestLog == nil {
		initSpeedTestLog()
	}

	result := SpeedTestResult{}
	numConnections := 16
	warmupDuration := 2.0
	sampleInterval := 100 * time.Millisecond
	cfDownloadURL := "https://speed.cloudflare.com/__down?bytes="

	speedTestLog.Printf("=== Starting Cloudflare Speed Test ===")
	speedTestLog.Printf("Config: connections=%d, warmup=%.1fs, testDuration=%.1fs, skipUpload=%v",
		numConnections, warmupDuration, testDuration, skipUpload)
	speedTestLog.Printf("Download URL: %s", cfDownloadURL)

	if progressCallback != nil {
		progressCallback("Testing download speed...")
	}

	// Each connection gets its own HTTP/1.1 client (see newSpeedTestTransport)
	// so the connections are genuinely parallel TCP sockets rather than
	// h2-multiplexed streams. Extra time on the client timeout for slow links.
	clientTimeout := time.Duration(testDuration+warmupDuration+60) * time.Second

	// servedColo records the Cloudflare PoP that served the test, captured once
	// from the first cf-ray header (informational, e.g. "FRA").
	var coloOnce sync.Once
	var servedColo string

	var totalBytes atomic.Int64
	var wg sync.WaitGroup
	done := make(chan struct{})

	var samplesMu sync.Mutex
	var speedSamples []float64
	var lastSampleBytes int64
	var lastSampleTime time.Time

	for i := 0; i < numConnections; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			client := &http.Client{
				Transport: newSpeedTestTransport(),
				Timeout:   clientTimeout,
			}
			defer client.CloseIdleConnections()
			buf := make([]byte, 1024*1024)

			for {
				select {
				case <-done:
					return
				default:
				}

				resp, err := client.Get(fmt.Sprintf("%s%d", cfDownloadURL, 25*1024*1024))
				if err != nil {
					select {
					case <-done:
						return
					case <-time.After(10 * time.Millisecond):
						continue
					}
				}

				if colo := parseCFColo(resp.Header.Get("cf-ray")); colo != "" {
					coloOnce.Do(func() { servedColo = colo })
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

	speedTestLog.Printf("Starting warm-up phase (%.1fs)...", warmupDuration)
	time.Sleep(time.Duration(warmupDuration) * time.Second)
	warmupBytes := totalBytes.Load()
	speedTestLog.Printf("Warm-up complete. Bytes: %d (%.2f MB, %.2f Mbps)",
		warmupBytes, float64(warmupBytes)/1024/1024, float64(warmupBytes)*8/warmupDuration/1000000)

	totalBytes.Store(0)
	startTime := time.Now()
	lastSampleTime = startTime
	lastSampleBytes = 0

	speedTestLog.Printf("Starting measurement phase (%.1fs)...", testDuration)

	go func() {
		ticker := time.NewTicker(sampleInterval)
		defer ticker.Stop()
		sampleCount := 0

		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				currentBytes := totalBytes.Load()
				currentTime := time.Now()
				elapsed := currentTime.Sub(lastSampleTime).Seconds()

				if elapsed > 0 {
					bytesInInterval := currentBytes - lastSampleBytes
					speed := float64(bytesInInterval) / elapsed

					samplesMu.Lock()
					speedSamples = append(speedSamples, speed)
					sampleCount++
					samplesMu.Unlock()

					if sampleCount%10 == 0 {
						speedTestLog.Printf("Sample #%d: %.2f Mbps (interval bytes: %d)",
							sampleCount, speed*8/1000000, bytesInInterval)
					}

					lastSampleBytes = currentBytes
					lastSampleTime = currentTime
				}
			}
		}
	}()

	time.Sleep(time.Duration(testDuration) * time.Second)
	measurementEnd := time.Now()
	close(done)

	wg.Wait()
	downloadDuration := measurementEnd.Sub(startTime).Seconds()
	totalDownloadBytes := totalBytes.Load()

	speedTestLog.Printf("Download complete:")
	speedTestLog.Printf("  - Total bytes: %d (%.2f MB)", totalDownloadBytes, float64(totalDownloadBytes)/1024/1024)
	speedTestLog.Printf("  - Duration: %.2fs", downloadDuration)
	speedTestLog.Printf("  - Simple avg: %.2f Mbps", float64(totalDownloadBytes)*8/downloadDuration/1000000)

	samplesMu.Lock()
	speedTestLog.Printf("  - Samples collected: %d", len(speedSamples))
	finalSpeed := calculatePercentileSpeed(speedSamples, downloadDuration, totalDownloadBytes)
	samplesMu.Unlock()

	speedTestLog.Printf("  - Percentile speed: %.2f Mbps", finalSpeed*8/1000000)

	result.DownloadSpeed = finalSpeed
	result.BytesUsed = totalDownloadBytes
	result.Engine = "cloudflare"
	result.ServedColo = servedColo
	if servedColo != "" {
		speedTestLog.Printf("  - Served by Cloudflare PoP: %s", servedColo)
	}

	if !skipUpload {
		speedTestLog.Printf("=== Starting Upload Test ===")

		if progressCallback != nil {
			progressCallback("Testing upload speed...")
		}

		speedTestLog.Printf("Preparing upload data (4 MB chunks)...")
		uploadData := make([]byte, 4*1024*1024)
		for i := range uploadData {
			uploadData[i] = byte(i % 256)
		}

		var uploadBytes atomic.Int64
		var uploadWg sync.WaitGroup
		uploadDone := make(chan struct{})

		var uploadSamplesMu sync.Mutex
		var uploadSpeedSamples []float64
		var lastUploadSampleBytes int64
		var lastUploadSampleTime time.Time

		speedTestLog.Printf("Starting %d upload connections...", numConnections)
		for i := 0; i < numConnections; i++ {
			uploadWg.Add(1)
			go func(connId int) {
				defer uploadWg.Done()
				client := &http.Client{
					Transport: newSpeedTestTransport(),
					Timeout:   clientTimeout,
				}
				defer client.CloseIdleConnections()

				for {
					select {
					case <-uploadDone:
						return
					default:
					}

					// Credit bytes to the counter as the transport reads them
					// off the body (i.e. as they go onto the wire), rather than
					// crediting the whole chunk only after the POST completes.
					body := &countingReader{r: bytes.NewReader(uploadData), counter: &uploadBytes}
					req, err := http.NewRequest(http.MethodPost, "https://speed.cloudflare.com/__up", body)
					if err != nil {
						return
					}
					req.Header.Set("Content-Type", "application/octet-stream")
					req.ContentLength = int64(len(uploadData))

					resp, err := client.Do(req)
					if err != nil {
						if speedTestLog != nil {
							speedTestLog.Printf("Upload connection %d error: %v", connId, err)
						}
						select {
						case <-uploadDone:
							return
						case <-time.After(10 * time.Millisecond):
							continue
						}
					}
					io.Copy(io.Discard, resp.Body)
					resp.Body.Close()
				}
			}(i)
		}

		speedTestLog.Printf("Starting upload warm-up phase (%.1fs)...", warmupDuration)
		time.Sleep(time.Duration(warmupDuration) * time.Second)
		uploadWarmupBytes := uploadBytes.Load()
		speedTestLog.Printf("Upload warm-up complete. Bytes: %d (%.2f MB, %.2f Mbps)",
			uploadWarmupBytes, float64(uploadWarmupBytes)/1024/1024,
			float64(uploadWarmupBytes)*8/warmupDuration/1000000)

		uploadBytes.Store(0)
		uploadStart := time.Now()
		lastUploadSampleTime = uploadStart
		lastUploadSampleBytes = 0

		speedTestLog.Printf("Starting upload measurement phase (%.1fs)...", testDuration)

		go func() {
			ticker := time.NewTicker(sampleInterval)
			defer ticker.Stop()
			uploadSampleCount := 0

			for {
				select {
				case <-uploadDone:
					return
				case <-ticker.C:
					currentBytes := uploadBytes.Load()
					currentTime := time.Now()
					elapsed := currentTime.Sub(lastUploadSampleTime).Seconds()

					if elapsed > 0 {
						bytesInInterval := currentBytes - lastUploadSampleBytes
						speed := float64(bytesInInterval) / elapsed
						speedMbps := speed * 8 / 1000000

						uploadSamplesMu.Lock()
						uploadSpeedSamples = append(uploadSpeedSamples, speed)
						uploadSampleCount++
						uploadSamplesMu.Unlock()

						if uploadSampleCount%10 == 0 {
							speedTestLog.Printf("Upload Sample #%d: %.2f Mbps (interval bytes: %d)",
								uploadSampleCount, speedMbps, bytesInInterval)
						}

						lastUploadSampleBytes = currentBytes
						lastUploadSampleTime = currentTime
					}
				}
			}
		}()

		time.Sleep(time.Duration(testDuration) * time.Second)
		uploadMeasurementEnd := time.Now()
		close(uploadDone)

		uploadWg.Wait()
		uploadDuration := uploadMeasurementEnd.Sub(uploadStart).Seconds()
		totalUploadBytes := uploadBytes.Load()

		speedTestLog.Printf("Upload complete:")
		speedTestLog.Printf("  - Total bytes: %d (%.2f MB)", totalUploadBytes, float64(totalUploadBytes)/1024/1024)
		speedTestLog.Printf("  - Duration: %.2fs", uploadDuration)
		speedTestLog.Printf("  - Simple avg: %.2f Mbps", float64(totalUploadBytes)*8/uploadDuration/1000000)

		uploadSamplesMu.Lock()
		speedTestLog.Printf("  - Samples collected: %d", len(uploadSpeedSamples))
		uploadFinalSpeed := calculatePercentileSpeed(uploadSpeedSamples, uploadDuration, totalUploadBytes)
		uploadSamplesMu.Unlock()

		speedTestLog.Printf("  - Percentile speed: %.2f Mbps", uploadFinalSpeed*8/1000000)

		result.UploadSpeed = uploadFinalSpeed
		result.BytesUsed += totalUploadBytes
	}

	speedTestLog.Printf("=== Speed Test Complete ===")
	speedTestLog.Printf("Final Results:")
	speedTestLog.Printf("  - Download: %.2f Mbps", result.DownloadSpeed*8/1000000)
	speedTestLog.Printf("  - Upload: %.2f Mbps", result.UploadSpeed*8/1000000)
	speedTestLog.Printf("  - Total Bandwidth Used: %.2f MB", float64(result.BytesUsed)/1024/1024)

	if progressCallback != nil {
		progressCallback("Speed test complete!")
	}

	return result
}

// calculatePercentileSpeed computes a trimmed-mean throughput: it discards the
// slowest 30% and fastest 10% of interval samples to reject slow-start ramp-up
// and transient bursts. Falls back to a simple average if the trimmed result is
// implausible or there are too few samples.
func calculatePercentileSpeed(samples []float64, duration float64, totalBytes int64) float64 {
	// Calculate simple average as fallback
	simpleAvg := float64(0)
	if duration > 0 {
		simpleAvg = float64(totalBytes) / duration
	}

	if len(samples) < 5 {
		return simpleAvg
	}

	// Filter out zero samples (failed intervals)
	var nonZeroSamples []float64
	for _, s := range samples {
		if s > 0 {
			nonZeroSamples = append(nonZeroSamples, s)
		}
	}

	// If more than 50% of samples are zero, use simple average
	if len(nonZeroSamples) < len(samples)/2 {
		if speedTestLog != nil {
			speedTestLog.Printf("Too many zero samples (%d/%d), using simple average", len(samples)-len(nonZeroSamples), len(samples))
		}
		return simpleAvg
	}

	// Use non-zero samples for percentile calculation
	sorted := make([]float64, len(nonZeroSamples))
	copy(sorted, nonZeroSamples)
	for i := 0; i < len(sorted)-1; i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[i] > sorted[j] {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}

	n := len(sorted)
	startIdx := int(float64(n) * 0.30)
	endIdx := int(float64(n) * 0.90)

	if endIdx <= startIdx {
		return sorted[n/2]
	}

	var sum float64
	count := 0
	for i := startIdx; i < endIdx; i++ {
		sum += sorted[i]
		count++
	}

	if count > 0 {
		percentileSpeed := sum / float64(count)
		// If percentile is unreasonably low compared to simple average, use simple average
		if percentileSpeed < simpleAvg*0.3 && simpleAvg > 0 {
			if speedTestLog != nil {
				speedTestLog.Printf("Percentile (%.2f) too low vs simple avg (%.2f), using simple average",
					percentileSpeed*8/1000000, simpleAvg*8/1000000)
			}
			return simpleAvg
		}
		return percentileSpeed
	}

	return simpleAvg
}

// runQuickVerification runs a quick 5-second download-only test
func runQuickVerification() SpeedTestResult {
	if speedTestLog == nil {
		initSpeedTestLog()
	}
	speedTestLog.Printf("Starting quick verification test (5s download only)")
	result := runStreamSpeedTest(5.0, true, nil) // 5 sec, download only, no callback
	speedTestLog.Printf("Quick verification complete: %.2f Mbps", result.DownloadSpeed*8/1000000)
	return result
}

// runFullSpeedTest runs the full speed test (10 seconds each direction)
func runFullSpeedTest(progressCallback func(status string)) SpeedTestResult {
	if speedTestLog == nil {
		initSpeedTestLog()
	}
	speedTestLog.Printf("Starting full speed test (10s download + 10s upload)")
	result := runStreamSpeedTest(10.0, false, progressCallback)
	speedTestLog.Printf("Full speed test complete: Download=%.2f Mbps, Upload=%.2f Mbps",
		result.DownloadSpeed*8/1000000, result.UploadSpeed*8/1000000)
	return result
}
