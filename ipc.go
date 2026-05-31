package main

import (
	"encoding/json"
	"log"
	"net"
	"sync"
	"time"
)

// IPCPeer is a peer for IPC transmission
type IPCPeer struct {
	Hostname      string  `json:"hostname"`
	FriendlyName  string  `json:"friendlyName,omitempty"`
	IP            string  `json:"ip"`
	DownloadSpeed float64 `json:"downloadSpeed"`
	UploadSpeed   float64 `json:"uploadSpeed"`
	IsFluxBit     bool    `json:"isFluxBit"`
}

// IPCStats is the data sent to CLI clients
type IPCStats struct {
	DownloadSpeed   float64   `json:"downloadSpeed"`   // bytes per second
	UploadSpeed     float64   `json:"uploadSpeed"`     // bytes per second
	MaxDownload     float64   `json:"maxDownload"`     // capacity
	MaxUpload       float64   `json:"maxUpload"`       // capacity
	DownloadHistory []float64 `json:"downloadHistory"` // last 60 samples
	UploadHistory   []float64 `json:"uploadHistory"`   // last 60 samples
	NetworkMode     string    `json:"networkMode"`     // "Internet", "LAN", "Mixed"
	Interface       string    `json:"interface"`       // network interface name
	TotalDownloaded uint64    `json:"totalDownloaded"` // session total bytes
	TotalUploaded   uint64    `json:"totalUploaded"`   // session total bytes
	Peers           []IPCPeer `json:"peers"`           // active peers
}

var (
	ipcLogger   *log.Logger
	ipcListener net.Listener
	ipcClients  []net.Conn
	ipcMutex    sync.Mutex
	ipcRunning  bool

	// History buffers for IPC
	ipcDownloadHistory []float64
	ipcUploadHistory   []float64
	ipcHistoryIndex    int
)

const (
	ipcPort        = "127.0.0.1:19847" // localhost only
	ipcHistorySize = 60
)

func initIPCLogger() {
	ipcLogger = log.New(GetSharedLogWriter(), "[IPC] ", log.LstdFlags)
}

// startIPCServer starts the local IPC server for CLI communication
func startIPCServer() {
	if ipcLogger == nil {
		initIPCLogger()
	}

	// Initialize history buffers
	ipcDownloadHistory = make([]float64, ipcHistorySize)
	ipcUploadHistory = make([]float64, ipcHistorySize)

	listener, err := net.Listen("tcp", ipcPort)
	if err != nil {
		if ipcLogger != nil {
			ipcLogger.Printf("Failed to start IPC server: %v", err)
		}
		return
	}

	ipcListener = listener
	ipcRunning = true

	if ipcLogger != nil {
		ipcLogger.Printf("IPC server started on %s", ipcPort)
	}

	// Accept connections in background
	go acceptIPCConnections()

	// Start broadcasting stats
	go broadcastIPCStats()
}

func acceptIPCConnections() {
	for ipcRunning {
		conn, err := ipcListener.Accept()
		if err != nil {
			if ipcRunning {
				if ipcLogger != nil {
					ipcLogger.Printf("Accept error: %v", err)
				}
			}
			continue
		}

		ipcMutex.Lock()
		ipcClients = append(ipcClients, conn)
		if ipcLogger != nil {
			ipcLogger.Printf("CLI client connected (total: %d)", len(ipcClients))
		}
		ipcMutex.Unlock()
	}
}

func broadcastIPCStats() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for ipcRunning {
		<-ticker.C

		// Update history
		ipcMutex.Lock()
		ipcDownloadHistory[ipcHistoryIndex] = displayDownloadSpeed
		ipcUploadHistory[ipcHistoryIndex] = displayUploadSpeed
		ipcHistoryIndex = (ipcHistoryIndex + 1) % ipcHistorySize

		// Build ordered history (oldest to newest)
		orderedDown := make([]float64, ipcHistorySize)
		orderedUp := make([]float64, ipcHistorySize)
		for i := 0; i < ipcHistorySize; i++ {
			idx := (ipcHistoryIndex + i) % ipcHistorySize
			orderedDown[i] = ipcDownloadHistory[idx]
			orderedUp[i] = ipcUploadHistory[idx]
		}

		// Get peers for IPC
		peersList := getPeersList()
		ipcPeers := make([]IPCPeer, 0, len(peersList))
		for _, p := range peersList {
			ipcPeers = append(ipcPeers, IPCPeer{
				Hostname:      p.Hostname,
				FriendlyName:  p.FriendlyName,
				IP:            p.IP,
				DownloadSpeed: p.DownloadSpeed,
				UploadSpeed:   p.UploadSpeed,
				IsFluxBit:     p.IsFluxBit,
			})
		}

		stats := IPCStats{
			DownloadSpeed:   displayDownloadSpeed,
			UploadSpeed:     displayUploadSpeed,
			MaxDownload:     maxDownloadCapacity,
			MaxUpload:       maxUploadCapacity,
			DownloadHistory: orderedDown,
			UploadHistory:   orderedUp,
			NetworkMode:     "Internet",
			Interface:       "",  // TODO: track interface
			TotalDownloaded: 0,   // TODO: track session totals
			TotalUploaded:   0,
			Peers:           ipcPeers,
		}

		data, err := json.Marshal(stats)
		if err != nil {
			ipcMutex.Unlock()
			continue
		}

		// Add newline delimiter
		data = append(data, '\n')

		// Send to all clients, remove dead ones
		var activeClients []net.Conn
		for _, conn := range ipcClients {
			conn.SetWriteDeadline(time.Now().Add(100 * time.Millisecond))
			_, err := conn.Write(data)
			if err != nil {
				conn.Close()
				if ipcLogger != nil {
					ipcLogger.Println("CLI client disconnected")
				}
			} else {
				activeClients = append(activeClients, conn)
			}
		}
		ipcClients = activeClients
		ipcMutex.Unlock()
	}
}

// stopIPCServer stops the IPC server
func stopIPCServer() {
	ipcRunning = false

	ipcMutex.Lock()
	for _, conn := range ipcClients {
		conn.Close()
	}
	ipcClients = nil
	ipcMutex.Unlock()

	if ipcListener != nil {
		ipcListener.Close()
	}

	if ipcLogger != nil {
		ipcLogger.Println("IPC server stopped")
	}
}
