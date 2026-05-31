package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Granular loggers for different peer discovery subsystems
var (
	discoveryLogger *log.Logger // [DISCOVERY] - Peer discovery broadcasts and responses
	peerLogger      *log.Logger // [PEER] - Individual peer connections, updates, timeouts
	multicastLogger *log.Logger // [MULTICAST] - Multicast group join/leave operations
	arpLogger       *log.Logger // [ARP] - ARP table scanning for LAN devices
)

func init() {
	// Initialize loggers with granular prefixes - all use shared log writer for log viewer
	discoveryLogger = log.New(GetSharedLogWriter(), "[DISCOVERY] ", log.Ldate|log.Ltime)
	peerLogger = log.New(GetSharedLogWriter(), "[PEER] ", log.Ldate|log.Ltime)
	multicastLogger = log.New(GetSharedLogWriter(), "[MULTICAST] ", log.Ldate|log.Ltime)
	arpLogger = log.New(GetSharedLogWriter(), "[ARP] ", log.Ldate|log.Ltime)
}

// ARP table structures for Windows API
type MIB_IPNETROW struct {
	Index       uint32
	PhysAddrLen uint32
	PhysAddr    [8]byte
	Addr        uint32
	Type        uint32
}

type MIB_IPNETTABLE struct {
	NumEntries uint32
	Table      [1]MIB_IPNETROW
}

var (
	getIpNetTable = iphlpapi.NewProc("GetIpNetTable")
	arpPeers      = make(map[string]*PeerInfo) // Non-FluxBit peers from ARP
	arpMutex      sync.RWMutex
)

// generatePeerID creates a random peer ID
func generatePeerID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// getPeerSecret returns the shared key used to sign LAN peer-discovery messages.
// NOTE: this is a fixed, compiled-in key shared by all instances, so it acts as
// an integrity/versioning tag for the discovery protocol on a trusted local
// network — not a real authentication secret against a determined attacker.
func getPeerSecret() string {
	return "FluxBit-Peer-Discovery-Shared-Key-v1"
}

// signMessage creates HMAC-SHA256 signature for a discovery message
func signMessage(msg *DiscoveryMessage, secret string) string {
	data := fmt.Sprintf("%s|%s|%s|%.2f|%.2f|%d",
		msg.Type, msg.PeerID, msg.Hostname,
		msg.DownloadSpeed, msg.UploadSpeed, msg.Timestamp)

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(data))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// verifyMessage validates the HMAC signature of a discovery message
func verifyMessage(msg *DiscoveryMessage, secret string) bool {
	// Check timestamp freshness
	now := time.Now().Unix()
	if msg.Timestamp < now-MESSAGE_EXPIRY_SEC || msg.Timestamp > now+MESSAGE_EXPIRY_SEC {
		discoveryLogger.Printf("Message verification failed: timestamp out of range for peer %s", msg.PeerID)
		return false
	}

	expected := signMessage(msg, secret)
	return hmac.Equal([]byte(expected), []byte(msg.Signature))
}

// validateMessageFields checks all fields for valid ranges
func validateMessageFields(msg *DiscoveryMessage) bool {
	// Validate hostname length
	if len(msg.Hostname) > MAX_HOSTNAME_LEN || len(msg.Hostname) == 0 {
		discoveryLogger.Printf("Invalid message: hostname length invalid for peer %s", msg.PeerID)
		return false
	}

	// Validate peer ID format (hex string)
	if len(msg.PeerID) > MAX_PEERID_LEN || len(msg.PeerID) == 0 {
		discoveryLogger.Printf("Invalid message: peer ID length invalid")
		return false
	}
	for _, c := range msg.PeerID {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			discoveryLogger.Printf("Invalid message: peer ID format invalid for peer %s", msg.PeerID)
			return false
		}
	}

	// Validate speed values (non-negative, reasonable max)
	if msg.DownloadSpeed < 0 || msg.DownloadSpeed > MAX_SPEED_VALUE {
		discoveryLogger.Printf("Invalid message: download speed out of range for peer %s", msg.PeerID)
		return false
	}
	if msg.UploadSpeed < 0 || msg.UploadSpeed > MAX_SPEED_VALUE {
		discoveryLogger.Printf("Invalid message: upload speed out of range for peer %s", msg.PeerID)
		return false
	}

	// Validate message type
	validTypes := map[string]bool{"HELLO": true, "STATS": true, "HEARTBEAT": true, "GOODBYE": true}
	if !validTypes[msg.Type] {
		discoveryLogger.Printf("Invalid message: unknown message type '%s' for peer %s", msg.Type, msg.PeerID)
		return false
	}

	return true
}

// initPeerDiscovery initializes the peer discovery system
func initPeerDiscovery() error {
	discoveryLogger.Println("Starting peer discovery initialization...")

	// Initialize peer authentication secret

	// Set default interface mode if not configured
	if interfaceConfig.Mode == "" {
		interfaceConfig.Mode = "private_only"
		discoveryLogger.Println("Using default interface mode: private_only")
	}

	localPeerID = generatePeerID()
	peerLogger.Printf("Generated local peer ID: %s", localPeerID)

	hostname, err := os.Hostname()
	if err != nil {
		hostname = "Unknown"
		peerLogger.Printf("Error getting hostname: %v, using 'Unknown'", err)
	} else {
		peerLogger.Printf("Local hostname: %s", hostname)
	}
	localHostname = hostname

	// Load friendly name from settings
	if name := loadSetting("friendlyName"); name != "" {
		localFriendlyName = name
		peerLogger.Printf("Loaded friendly name: %s", name)
	}

	// Select appropriate network interface
	selectedDiscoveryIface, err = selectDiscoveryInterface()
	if err != nil {
		multicastLogger.Printf("ERROR: No suitable network interface found: %v", err)
		return fmt.Errorf("no suitable network interface: %w", err)
	}
	multicastLogger.Printf("Selected network interface: %s (Mode: %s)", selectedDiscoveryIface.Name, interfaceConfig.Mode)

	// Get MAC address from selected interface
	if selectedDiscoveryIface != nil {
		localMAC = selectedDiscoveryIface.HardwareAddr.String()
		peerLogger.Printf("Local MAC address: %s", localMAC)
	}

	// Join multicast group
	addr, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("%s:%d", DISCOVERY_GROUP, DISCOVERY_PORT))
	if err != nil {
		multicastLogger.Printf("ERROR: Failed to resolve multicast address: %v", err)
		return err
	}

	// SECURITY: Bind to selected interface only (not all interfaces)
	conn, err := net.ListenMulticastUDP("udp4", selectedDiscoveryIface, addr)
	if err != nil {
		multicastLogger.Printf("ERROR: Failed to join multicast group: %v", err)
		return err
	}
	discoveryConn = conn
	conn.SetReadBuffer(8192)
	multicastLogger.Printf("Successfully joined multicast group %s:%d on interface %s", DISCOVERY_GROUP, DISCOVERY_PORT, selectedDiscoveryIface.Name)

	// Start listener goroutine with panic recovery
	go listenForPeers()
	discoveryLogger.Println("Started peer listener goroutine")

	// Start broadcast goroutine with panic recovery
	go broadcastPresence()
	discoveryLogger.Println("Started broadcast presence goroutine")

	// Start peer cleanup goroutine
	go cleanupStalePeers()
	peerLogger.Println("Started stale peer cleanup goroutine")

	// Start ARP table scanner for non-FluxBit peers
	startARPScanner()
	arpLogger.Println("Started ARP table scanner")

	// Send initial HELLO
	sendDiscoveryMessage("HELLO")

	// Set loading timeout - stop showing "loading" after 5 seconds
	go func() {
		time.Sleep(5 * time.Second)
		peersLoading = false
	}()

	discoveryLogger.Println("Peer discovery initialization complete")
	return nil
}

// listenForPeers listens for peer discovery messages on the multicast group
func listenForPeers() {
	// SAFETY: Add panic recovery to prevent goroutine crashes
	defer func() {
		if r := recover(); r != nil {
			discoveryLogger.Printf("ERROR: Peer listener panic recovered: %v", r)
		}
	}()

	discoveryLogger.Println("Peer discovery listener started, waiting for messages...")
	buf := make([]byte, 4096)
	for {
		n, remoteAddr, err := discoveryConn.ReadFromUDP(buf)
		if err != nil {
			discoveryLogger.Printf("ERROR: Failed to read from UDP: %v", err)
			continue
		}

		var msg DiscoveryMessage
		if err := json.Unmarshal(buf[:n], &msg); err != nil {
			discoveryLogger.Printf("ERROR: Failed to unmarshal discovery message from %s: %v", remoteAddr.IP, err)
			continue
		}

		// Ignore our own messages
		if msg.PeerID == localPeerID {
			continue
		}

		discoveryLogger.Printf("Received %s from peer %s (%s) at %s", msg.Type, msg.PeerID, msg.Hostname, remoteAddr.IP)

		// SECURITY: Validate message fields before processing
		if !validateMessageFields(&msg) {
			discoveryLogger.Printf("Message validation failed for peer %s", msg.PeerID)
			continue
		}

		// SECURITY: Verify the HMAC signature before trusting the message.
		if !verifyMessage(&msg, getPeerSecret()) {
			discoveryLogger.Printf("Message signature verification failed for peer %s", msg.PeerID)
			continue
		}

		handleDiscoveryMessage(msg, remoteAddr.IP.String())
	}
}

// handleDiscoveryMessage processes a received discovery message
func handleDiscoveryMessage(msg DiscoveryMessage, ip string) {
	peersMutex.Lock()
	defer peersMutex.Unlock()

	// Mark loading complete when we receive any peer message
	peersLoading = false

	switch msg.Type {
	case "HELLO", "HEARTBEAT", "STATS":
		peer, exists := activePeers[msg.PeerID]
		if !exists {
			peerLogger.Printf("New peer connected: %s (%s) at %s [MAC: %s]", msg.Hostname, msg.PeerID, ip, msg.MAC)
			peer = &PeerInfo{
				ID:        msg.PeerID,
				Hostname:  msg.Hostname,
				IP:        ip,
				IsFluxBit: true,
			}
			activePeers[msg.PeerID] = peer
		} else {
			// Only log updates for STATS messages with actual speed data
			if msg.Type == "STATS" && (msg.DownloadSpeed > 0 || msg.UploadSpeed > 0) {
				peerLogger.Printf("Speed update: %s (%s) - Down: %.2f Mbps, Up: %.2f Mbps",
					msg.Hostname, msg.PeerID, msg.DownloadSpeed, msg.UploadSpeed)
			}
		}
		peer.LastSeen = time.Now()
		peer.Hostname = msg.Hostname
		peer.FriendlyName = msg.FriendlyName
		peer.MAC = msg.MAC
		peer.IP = ip
		peer.IsFluxBit = true // Ensure it's marked as FluxBit
		if msg.Type == "STATS" {
			peer.DownloadSpeed = msg.DownloadSpeed
			peer.UploadSpeed = msg.UploadSpeed
		}

	case "GOODBYE":
		if _, exists := activePeers[msg.PeerID]; exists {
			peerLogger.Printf("Peer disconnected: %s (%s) at %s", msg.Hostname, msg.PeerID, ip)
			delete(activePeers, msg.PeerID)
		}
	}
}

// broadcastPresence periodically broadcasts presence to the network
func broadcastPresence() {
	// SAFETY: Add panic recovery to prevent goroutine crashes
	defer func() {
		if r := recover(); r != nil {
			discoveryLogger.Printf("ERROR: Broadcast presence panic recovered: %v", r)
		}
	}()

	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()

	discoveryLogger.Printf("Broadcast presence loop started (interval: %v)", heartbeatInterval)
	helloCounter := 0
	for range ticker.C {
		if !peersEnabled {
			continue
		}
		// Send HELLO every 6th tick (30 seconds) to rediscover peers
		helloCounter++
		if helloCounter >= 6 {
			discoveryLogger.Println("Sending periodic HELLO for peer rediscovery")
			sendDiscoveryMessage("HELLO")
			helloCounter = 0
		} else {
			sendDiscoveryMessage("STATS")
		}
	}
}

// sendDiscoveryMessage sends a discovery message to the multicast group
func sendDiscoveryMessage(msgType string) {
	if discoveryConn == nil {
		discoveryLogger.Println("ERROR: Cannot send discovery message - connection is nil")
		return
	}

	msg := DiscoveryMessage{
		Type:          msgType,
		PeerID:        localPeerID,
		Hostname:      localHostname,
		FriendlyName:  localFriendlyName,
		MAC:           localMAC,
		DownloadSpeed: downloadSpeed,
		UploadSpeed:   uploadSpeed,
		Timestamp:     time.Now().Unix(),
	}
	msg.Signature = signMessage(&msg, getPeerSecret())

	data, err := json.Marshal(msg)
	if err != nil {
		discoveryLogger.Printf("ERROR: Failed to marshal %s message: %v", msgType, err)
		return
	}

	addr, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("%s:%d", DISCOVERY_GROUP, DISCOVERY_PORT))
	if err != nil {
		discoveryLogger.Printf("ERROR: Failed to resolve multicast address: %v", err)
		return
	}

	// SECURITY: Bind to selected interface only
	var localAddr *net.UDPAddr
	if selectedDiscoveryIface != nil {
		localIP := getLocalIPForInterface(selectedDiscoveryIface)
		localAddr, _ = net.ResolveUDPAddr("udp4", localIP+":0")
	}

	conn, err := net.DialUDP("udp4", localAddr, addr)
	if err != nil {
		discoveryLogger.Printf("ERROR: Failed to dial UDP for %s broadcast: %v", msgType, err)
		return
	}
	defer conn.Close()

	_, err = conn.Write(data)
	if err != nil {
		discoveryLogger.Printf("ERROR: Failed to send %s message: %v", msgType, err)
	} else {
		// Only log HELLO broadcasts and STATS with non-zero speeds to reduce log noise
		if msgType == "HELLO" || (msgType == "STATS" && (downloadSpeed > 0 || uploadSpeed > 0)) {
			discoveryLogger.Printf("Broadcast %s sent (Down: %.2f Mbps, Up: %.2f Mbps)",
				msgType, downloadSpeed, uploadSpeed)
		}
	}
}

// Stale threshold - peers not seen for this long are marked stale
const arpStaleThreshold = 45 * time.Second

// isPeerStale returns true if a non-FluxBit peer hasn't been seen recently
func isPeerStale(peer *PeerInfo) bool {
	if peer.IsFluxBit {
		return false // FluxBit peers have their own timeout
	}
	return time.Since(peer.LastSeen) > arpStaleThreshold
}

// cleanupStalePeers removes peers that haven't been seen recently
func cleanupStalePeers() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	// ARP peers timeout after 2 minutes (longer than scan interval)
	arpTimeout := 2 * time.Minute

	peerLogger.Println("Stale peer cleanup loop started")
	for range ticker.C {
		now := time.Now()

		// Clean up FluxBit peers
		peersMutex.Lock()
		for id, peer := range activePeers {
			if now.Sub(peer.LastSeen) > peerTimeout {
				peerLogger.Printf("Peer timeout: %s (%s) at %s - last seen %v ago",
					peer.Hostname, peer.ID, peer.IP, now.Sub(peer.LastSeen).Round(time.Second))
				delete(activePeers, id)
			}
		}
		peersMutex.Unlock()

		// Clean up ARP peers
		arpMutex.Lock()
		for id, peer := range arpPeers {
			if now.Sub(peer.LastSeen) > arpTimeout {
				arpLogger.Printf("ARP peer timeout: %s at %s - last seen %v ago",
					peer.Hostname, peer.IP, now.Sub(peer.LastSeen).Round(time.Second))
				delete(arpPeers, id)
			}
		}
		arpMutex.Unlock()
	}
}

// getPeerCount returns the number of active peers (FluxBit + ARP)
func getPeerCount() int {
	peersMutex.RLock()
	fluxbitCount := len(activePeers)
	peersMutex.RUnlock()

	arpMutex.RLock()
	arpCount := len(arpPeers)
	arpMutex.RUnlock()

	return fluxbitCount + arpCount
}

// getPeersList returns a sorted list of all peers
// FluxBit peers first (sorted by bandwidth desc), then ARP peers (sorted by IP, excluding FluxBit IPs)
func getPeersList() []*PeerInfo {
	// Collect FluxBit peers and build IP set for filtering
	peersMutex.RLock()
	fluxbitPeers := make([]*PeerInfo, 0, len(activePeers))
	fluxbitIPs := make(map[string]bool)
	for _, p := range activePeers {
		fluxbitPeers = append(fluxbitPeers, p)
		fluxbitIPs[p.IP] = true
	}
	peersMutex.RUnlock()

	// Collect ARP peers, excluding any that are FluxBit peers
	arpMutex.RLock()
	nonFluxbitPeers := make([]*PeerInfo, 0, len(arpPeers))
	for _, p := range arpPeers {
		if !fluxbitIPs[p.IP] {
			nonFluxbitPeers = append(nonFluxbitPeers, p)
		}
	}
	arpMutex.RUnlock()

	// Sort FluxBit peers by total bandwidth (descending)
	sort.Slice(fluxbitPeers, func(i, j int) bool {
		totalI := fluxbitPeers[i].DownloadSpeed + fluxbitPeers[i].UploadSpeed
		totalJ := fluxbitPeers[j].DownloadSpeed + fluxbitPeers[j].UploadSpeed
		return totalI > totalJ
	})

	// Sort non-FluxBit peers by IP address (ascending, so .254 is at bottom)
	sort.Slice(nonFluxbitPeers, func(i, j int) bool {
		// Parse IP addresses and compare numerically
		ipI := net.ParseIP(nonFluxbitPeers[i].IP)
		ipJ := net.ParseIP(nonFluxbitPeers[j].IP)
		if ipI == nil || ipJ == nil {
			return nonFluxbitPeers[i].IP < nonFluxbitPeers[j].IP
		}
		// Compare as IPv4
		ipI = ipI.To4()
		ipJ = ipJ.To4()
		if ipI == nil || ipJ == nil {
			return nonFluxbitPeers[i].IP < nonFluxbitPeers[j].IP
		}
		// Compare each octet
		for k := 0; k < 4; k++ {
			if ipI[k] != ipJ[k] {
				return ipI[k] < ipJ[k]
			}
		}
		return false
	})

	// Combine: FluxBit first, then ARP
	result := make([]*PeerInfo, 0, len(fluxbitPeers)+len(nonFluxbitPeers))
	result = append(result, fluxbitPeers...)
	result = append(result, nonFluxbitPeers...)

	return result
}

// shutdownPeerDiscovery shuts down the peer discovery system
func shutdownPeerDiscovery() {
	discoveryLogger.Println("Shutting down peer discovery system...")

	// Send GOODBYE message to notify peers of disconnect
	sendDiscoveryMessage("GOODBYE")
	discoveryLogger.Println("GOODBYE message sent to all peers")

	// Close multicast connection
	if discoveryConn != nil {
		discoveryConn.Close()
		multicastLogger.Printf("Left multicast group %s:%d", DISCOVERY_GROUP, DISCOVERY_PORT)
	}

	discoveryLogger.Println("Peer discovery shutdown complete")
}

// refreshPeers sends a HELLO message to rediscover peers on the network
func refreshPeers() {
	if peersEnabled {
		discoveryLogger.Println("Manual peer refresh triggered by user")
		sendDiscoveryMessage("HELLO")
	}
}

// showPeersPopup displays a popup with information about discovered peers
func showPeersPopup(hwnd syscall.Handle) {
	peers := getPeersList()
	var msg string
	if len(peers) == 0 {
		msg = "No FluxBit peers found on the network.\n\nOther FluxBit users on your local network will appear here automatically."
	} else {
		msg = fmt.Sprintf("FluxBit Peers on Network (%d found):\n\n", len(peers))
		for _, p := range peers {
			msg += fmt.Sprintf("%s (%s)\n", p.Hostname, p.IP)
			msg += fmt.Sprintf("  Down: %s  Up: %s\n\n", formatSpeed(p.DownloadSpeed), formatSpeed(p.UploadSpeed))
		}
	}
	title := "Network Peers"
	messageBoxW.Call(
		uintptr(hwnd),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(msg))),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(title))),
		0, // MB_OK
	)
}

// scanARPTable reads the Windows ARP table and discovers non-FluxBit peers
func scanARPTable() {
	arpLogger.Println("Starting ARP table scan...")

	// Get required buffer size
	var size uint32
	getIpNetTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if size == 0 {
		arpLogger.Println("ARP table is empty, no entries found")
		return
	}

	// Allocate buffer and get table
	buf := make([]byte, size)
	ret, _, _ := getIpNetTable.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
		0,
	)
	if ret != 0 {
		arpLogger.Printf("ERROR: Failed to retrieve ARP table, error code: %d", ret)
		return
	}

	// Parse the table
	table := (*MIB_IPNETTABLE)(unsafe.Pointer(&buf[0]))
	rowSize := unsafe.Sizeof(MIB_IPNETROW{})

	arpLogger.Printf("ARP table contains %d total entries", table.NumEntries)

	// Get local IPs to exclude
	localIPs := getLocalIPs()

	arpMutex.Lock()
	defer arpMutex.Unlock()

	newPeersCount := 0
	skippedCount := 0
	invalidCount := 0
	for i := uint32(0); i < table.NumEntries; i++ {
		row := (*MIB_IPNETROW)(unsafe.Pointer(uintptr(unsafe.Pointer(&table.Table[0])) + uintptr(i)*rowSize))

		// Skip invalid entries (Type 2 = invalid/incomplete)
		if row.Type == 2 {
			invalidCount++
			continue
		}

		// Convert IP address
		ip := fmt.Sprintf("%d.%d.%d.%d",
			byte(row.Addr), byte(row.Addr>>8),
			byte(row.Addr>>16), byte(row.Addr>>24))

		// Skip local IPs
		if localIPs[ip] {
			skippedCount++
			continue
		}

		// Skip multicast/broadcast addresses
		if strings.HasPrefix(ip, "224.") || strings.HasPrefix(ip, "239.") ||
			strings.HasPrefix(ip, "255.") || ip == "0.0.0.0" {
			skippedCount++
			continue
		}

		// Convert MAC address
		mac := fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X",
			row.PhysAddr[0], row.PhysAddr[1], row.PhysAddr[2],
			row.PhysAddr[3], row.PhysAddr[4], row.PhysAddr[5])

		// Skip broadcast MAC
		if mac == "FF:FF:FF:FF:FF:FF" || mac == "00:00:00:00:00:00" {
			skippedCount++
			continue
		}

		// Check if this is already a FluxBit peer (by IP)
		peersMutex.RLock()
		isFluxBit := false
		for _, p := range activePeers {
			if p.IP == ip && p.IsFluxBit {
				isFluxBit = true
				break
			}
		}
		peersMutex.RUnlock()

		if isFluxBit {
			skippedCount++
			continue
		}

		// Create or update ARP peer
		peerID := "arp_" + ip

		peer, exists := arpPeers[peerID]
		if !exists {
			// Resolve hostname asynchronously
			hostname := resolveHostname(ip)
			peer = &PeerInfo{
				ID:        peerID,
				Hostname:  hostname,
				IP:        ip,
				MAC:       mac,
				IsFluxBit: false,
				LastSeen:  time.Now(),
			}
			arpPeers[peerID] = peer
			arpLogger.Printf("Discovered new LAN device: %s at %s [MAC: %s]", hostname, ip, mac)
			newPeersCount++
		} else {
			// Update existing peer timestamp
			peer.LastSeen = time.Now()
			peer.MAC = mac
		}
	}

	arpLogger.Printf("ARP scan complete: %d new devices, %d existing, %d skipped, %d invalid",
		newPeersCount, len(arpPeers)-newPeersCount, skippedCount, invalidCount)
}

// resolveHostname attempts to resolve IP to hostname via reverse DNS
func resolveHostname(ip string) string {
	names, err := net.LookupAddr(ip)
	if err != nil || len(names) == 0 {
		return "Unknown" // Return Unknown if no hostname found
	}
	// Remove trailing dot from DNS name
	hostname := strings.TrimSuffix(names[0], ".")
	// Truncate long hostnames
	if len(hostname) > 30 {
		hostname = hostname[:30]
	}
	return hostname
}

// getLocalIPs returns a map of local IP addresses
func getLocalIPs() map[string]bool {
	ips := make(map[string]bool)
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ips
	}
	for _, addr := range addrs {
		if ipnet, ok := addr.(*net.IPNet); ok {
			if ip4 := ipnet.IP.To4(); ip4 != nil {
				ips[ip4.String()] = true
			}
		}
	}
	return ips
}

// startARPScanner starts a goroutine that periodically scans the ARP table
func startARPScanner() {
	go func() {
		// Add panic recovery
		defer func() {
			if r := recover(); r != nil {
				arpLogger.Printf("ERROR: ARP scanner panic recovered: %v", r)
			}
		}()

		arpLogger.Println("ARP scanner goroutine started (scan interval: 30s)")

		// Initial scan
		scanARPTable()

		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()

		for range ticker.C {
			if peersEnabled {
				scanARPTable()
			} else {
				arpLogger.Println("Skipping ARP scan - peers disabled")
			}
		}
	}()
}
