package main

import (
	"syscall"
	"time"
)

// Windows API constants
const (
	WS_EX_LAYERED    = 0x00080000
	WS_EX_TOPMOST    = 0x00000008
	WS_EX_TOOLWINDOW = 0x00000080
	WS_POPUP         = 0x80000000
	WS_VISIBLE       = 0x10000000
	WS_CHILD         = 0x40000000
	WS_CAPTION       = 0x00C00000
	WS_SYSMENU       = 0x00080000
	WS_THICKFRAME    = 0x00040000
	WS_MINIMIZEBOX   = 0x00020000
	WS_MAXIMIZEBOX   = 0x00010000
	WS_OVERLAPPED    = 0x00000000
	WS_OVERLAPPEDWINDOW = WS_OVERLAPPED | WS_CAPTION | WS_SYSMENU | WS_THICKFRAME | WS_MINIMIZEBOX | WS_MAXIMIZEBOX
	WS_VSCROLL       = 0x00200000
	WS_HSCROLL       = 0x00100000
	WS_BORDER        = 0x00800000

	// SetWindowPos flags
	SWP_NOSIZE       = 0x0001
	SWP_NOMOVE       = 0x0002
	SWP_NOZORDER     = 0x0004
	SWP_FRAMECHANGED = 0x0020
	SWP_SHOWWINDOW   = 0x0040

	SW_SHOW        = 5
	SW_HIDE        = 0
	HWND_TOPMOST   = ^uintptr(0)
	HWND_NOTOPMOST = ^uintptr(1)

	SM_CXSCREEN = 0
	SM_CYSCREEN = 1

	WM_DESTROY       = 0x0002
	WM_MOVE          = 0x0003
	WM_SIZE          = 0x0005
	WM_CLOSE         = 0x0010
	WM_PAINT         = 0x000F
	WM_SETCURSOR     = 0x0020
	WM_ENTERSIZEMOVE = 0x0231
	WM_EXITSIZEMOVE  = 0x0232
	WM_TIMER         = 0x0113
	WM_NCLBUTTONDOWN = 0x00A1
	WM_LBUTTONDOWN   = 0x0201
	WM_LBUTTONUP     = 0x0202
	WM_RBUTTONDOWN   = 0x0204
	WM_MOUSEMOVE     = 0x0200
	WM_MOUSEWHEEL    = 0x020A
	WM_LBUTTONDBLCLK  = 0x0203
	WM_COMMAND        = 0x0111
	WM_GETMINMAXINFO  = 0x0024
	WM_NCHITTEST      = 0x0084
	WM_USER           = 0x0400
	WM_TRAYICON       = WM_USER + 1

	// Hit test return codes
	HTCLIENT      = 1
	HTCAPTION     = 2
	HTLEFT        = 10
	HTRIGHT       = 11
	HTTOP         = 12
	HTTOPLEFT     = 13
	HTTOPRIGHT    = 14
	HTBOTTOM      = 15
	HTBOTTOMLEFT  = 16
	HTBOTTOMRIGHT = 17
	WS_TABSTOP = 0x00010000

	LWA_ALPHA = 0x00000002

	TRANSPARENT   = 1
	DT_LEFT       = 0x00000000
	DT_CENTER     = 0x00000001
	DT_RIGHT      = 0x00000002
	DT_VCENTER    = 0x00000004
	DT_SINGLELINE = 0x00000020

	MF_STRING       = 0x00000000
	TPM_RIGHTBUTTON = 0x0002
	TPM_RETURNCMD   = 0x0100

	NIM_ADD     = 0x00000000
	NIM_DELETE  = 0x00000002
	NIM_MODIFY  = 0x00000001
	NIF_ICON    = 0x00000002
	NIF_TIP     = 0x00000004
	NIF_MESSAGE = 0x00000001
	NIF_INFO    = 0x00000010
	NIIF_INFO   = 0x00000001

	IMAGE_ICON = 1

	IDC_ARROW  = 32512
	IDC_SIZEWE = 32644
	IDC_HAND   = 32649

	IDM_QUIT    = 1
	IDM_RESET   = 2
	IDM_STARTUP = 3
	IDM_PEERS        = 4
	IDM_NET_INTERNET = 5
	IDM_NET_LAN      = 6
	IDM_NET_MIXED    = 7
	IDM_SET_NAME       = 8
	IDM_INSTALL_NPCAP  = 9
	IDM_LAN_TEST       = 10
	IDM_SET_DOWN_CAP    = 11
	IDM_SET_UP_CAP      = 12
	IDM_RESET_CAPACITY  = 13
	IDM_LINE_SPEED_TEST = 14
	IDM_SHOW_LOG        = 15
	IDM_TERMINAL_MODE   = 16  // Launch CLI/TUI mode
	IDM_SPEED_TEST      = 100 // Starting ID for dynamic peer menu items

	// Network display modes
	NET_MODE_INTERNET = 0
	NET_MODE_LAN      = 1
	NET_MODE_MIXED    = 2

	MF_CHECKED   = 0x00000008
	MF_UNCHECKED = 0x00000000

	// Registry constants
	HKEY_CURRENT_USER = 0x80000001
	KEY_READ          = 0x20019
	KEY_WRITE         = 0x20006
	KEY_ALL_ACCESS    = 0xF003F
	REG_SZ            = 1

	MB_YESNO        = 0x00000004
	MB_YESNOCANCEL  = 0x00000003
	MB_ICONWARNING     = 0x00000030
	MB_ICONQUESTION    = 0x00000020
	MB_ICONINFORMATION = 0x00000040
	IDOK            = 1
	IDCANCEL        = 2
	IDYES           = 6
	IDNO            = 7

	// Peer discovery security
	PEER_SECRET_KEY    = "peer_secret"
	PEER_ENABLED_KEY   = "peers_enabled"
	MAX_HOSTNAME_LEN   = 255
	MAX_PEERID_LEN     = 32
	MAX_SPEED_VALUE    = 100 * 1024 * 1024 * 1024 // 100 GB/s max
	MESSAGE_EXPIRY_SEC = 30

	PS_SOLID = 0
	PS_DOT   = 2
	SRCCOPY  = 0x00CC0020

	BLOCK_WIDTH     = 90  // Width of each text block
	TEXT_WIDTH      = 440 // Total width (My Speed + Peers sections) - wider for peers
	WINDOW_HEIGHT   = 65
	GRAPH_HEIGHT    = 45
	GRAPH_SAMPLES   = 60
	MIN_GRAPH_WIDTH = 60
	RESIZE_BORDER   = 12

	// Time ranges
	TIME_1MIN  = 0
	TIME_1HOUR = 1
	TIME_1DAY  = 2

	// Graph styles
	GRAPH_LINE    = 0
	GRAPH_AREA    = 1
	GRAPH_MIRROR  = 2
	GRAPH_STACKED = 3
	GRAPH_BARS    = 4
	GRAPH_DOTS    = 5
	GRAPH_STEP    = 6
	GRAPH_STYLES  = 7

	// Themes
	THEME_DARK  = 0
	THEME_LIGHT = 1
	THEME_COUNT = 2

	// Dock/minimized states
	DOCK_NONE   = 0
	DOCK_LEFT   = 1
	DOCK_RIGHT  = 2
	DOCK_TOP    = 3
	DOCK_BOTTOM = 4
	DOCK_SUPER  = 5 // Super expanded dashboard view

	// Super expanded dimensions
	SUPER_WIDTH_DEFAULT  = 1200
	SUPER_HEIGHT_DEFAULT = 500
	SUPER_WIDTH_MIN      = 800
	SUPER_HEIGHT_MIN     = 400

	// Minimized dimensions
	// Top/Bottom dock: horizontal text "D:x [graph] U:x [graph] [>]" - wide and short
	MINI_WIDTH_H  = 160 // Horizontal layout width (for top/bottom)
	MINI_HEIGHT_H = 18  // Horizontal layout height
	// Left/Right dock: vertical rotated text with expand at top
	MINI_WIDTH_V  = 26  // Vertical layout width (for left/right) - 2 columns of rotated text
	MINI_HEIGHT_V = 70  // Vertical layout height

	// View modes
	VIEW_LOCAL = 0
	VIEW_PEERS = 1

	// Peer discovery
	DISCOVERY_PORT  = 19999
	SPEED_TEST_PORT = 19998
	DISCOVERY_GROUP = "239.255.42.99"
)

// TCP/UDP table constants
const (
	TCP_TABLE_OWNER_PID_ALL = 5
	UDP_TABLE_OWNER_PID     = 1
	AF_INET                 = 2
	MIB_TCP_STATE_ESTAB     = 5

	// TCP extended stats types
	TcpConnectionEstatsData = 2

	// Bool values for enabling stats
	TcpBoolOptEnabled = 1
)

// GetWindowLong/SetWindowLong indices (must be var for negative uintptr conversion)
var (
	GWL_STYLE   = ^uintptr(15) // -16
	GWL_EXSTYLE = ^uintptr(19) // -20
)

// Windows API structures
type WNDCLASSEXW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     syscall.Handle
	HIcon         syscall.Handle
	HCursor       syscall.Handle
	HbrBackground syscall.Handle
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       syscall.Handle
}

type MSG struct {
	Hwnd    syscall.Handle
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
}

type POINT struct {
	X, Y int32
}

type PAINTSTRUCT struct {
	Hdc         syscall.Handle
	FErase      int32
	RcPaint     RECT
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type RECT struct {
	Left, Top, Right, Bottom int32
}

type MINMAXINFO struct {
	PtReserved     POINT
	PtMaxSize      POINT
	PtMaxPosition  POINT
	PtMinTrackSize POINT
	PtMaxTrackSize POINT
}

type NOTIFYICONDATAW struct {
	CbSize           uint32
	HWnd             syscall.Handle
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            syscall.Handle
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     syscall.Handle
}

type BITMAPINFOHEADER struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type BITMAPINFO struct {
	BmiHeader BITMAPINFOHEADER
	BmiColors [1]uint32
}

type ICONINFO struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

// Network interface structures
type MIB_IFTABLE struct {
	NumEntries uint32
	Table      [1]MIB_IFROW
}

type MIB_IFROW struct {
	Name            [256]uint16
	Index           uint32
	Type            uint32
	Mtu             uint32
	Speed           uint32
	PhysAddrLen     uint32
	PhysAddr        [8]byte
	AdminStatus     uint32
	OperStatus      uint32
	LastChange      uint32
	InOctets        uint32
	InUcastPkts     uint32
	InNUcastPkts    uint32
	InDiscards      uint32
	InErrors        uint32
	InUnknownProtos uint32
	OutOctets       uint32
	OutUcastPkts    uint32
	OutNUcastPkts   uint32
	OutDiscards     uint32
	OutErrors       uint32
	OutQLen         uint32
	DescrLen        uint32
	Descr           [256]byte
}

// TCP/UDP connection table structures for traffic classification
type MIB_TCPROW_OWNER_PID struct {
	State      uint32
	LocalAddr  uint32
	LocalPort  uint32
	RemoteAddr uint32
	RemotePort uint32
	OwningPid  uint32
}

type MIB_TCPTABLE_OWNER_PID struct {
	NumEntries uint32
	Table      [1]MIB_TCPROW_OWNER_PID
}

type MIB_UDPROW_OWNER_PID struct {
	LocalAddr uint32
	LocalPort uint32
	OwningPid uint32
}

type MIB_UDPTABLE_OWNER_PID struct {
	NumEntries uint32
	Table      [1]MIB_UDPROW_OWNER_PID
}

// TCP extended statistics structures for per-connection byte counting
type TCP_ESTATS_DATA_RW_v0 struct {
	EnableCollection uint8
}

type TCP_ESTATS_DATA_ROD_v0 struct {
	DataBytesOut      uint64
	DataSegsOut       uint64
	DataBytesIn       uint64
	DataSegsIn        uint64
	SegsOut           uint64
	SegsIn            uint64
	SoftErrors        uint32
	SoftErrorReason   uint32
	SndUna            uint32
	SndNxt            uint32
	SndMax            uint32
	ThruBytesAcked    uint64
	RcvNxt            uint32
	ThruBytesReceived uint64
}

// MIB_TCPROW for SetPerTcpConnectionEStats (without PID)
type MIB_TCPROW struct {
	State      uint32
	LocalAddr  uint32
	LocalPort  uint32
	RemoteAddr uint32
	RemotePort uint32
}

// Peer discovery structs
type PeerInfo struct {
	ID            string    `json:"id"`
	Hostname      string    `json:"hostname"`
	FriendlyName  string    `json:"friendly_name"` // User-set display name
	IP            string    `json:"ip"`
	MAC           string    `json:"mac"`
	DownloadSpeed float64   `json:"download_speed"`
	UploadSpeed   float64   `json:"upload_speed"`
	LastSeen      time.Time `json:"-"`
	IsFluxCap     bool      `json:"-"` // true = FluxCap peer with speed data
}

type DiscoveryMessage struct {
	Type          string  `json:"type"` // HELLO, STATS, HEARTBEAT, GOODBYE
	PeerID        string  `json:"peer_id"`
	Hostname      string  `json:"hostname"`
	FriendlyName  string  `json:"friendly_name,omitempty"` // User-set display name
	MAC           string  `json:"mac,omitempty"`
	DownloadSpeed float64 `json:"download_speed,omitempty"`
	UploadSpeed   float64 `json:"upload_speed,omitempty"`
	Timestamp     int64   `json:"timestamp"`  // Unix timestamp for replay protection
	Signature     string  `json:"signature"`  // HMAC-SHA256 signature
}

// NetworkInterface represents a discovered network interface
type NetworkInterface struct {
	Index     int
	Name      string
	IP        string
	IsPrivate bool
}

// InterfaceConfig stores user interface preferences
type InterfaceConfig struct {
	Mode          string // "auto", "private_only", "disabled"
	SelectedIndex int
}

// ThemeColors defines the color scheme for the application
type ThemeColors struct {
	bgColor        uintptr
	graphBgColor     uintptr
	gripColor        uintptr
	textPrimary      uintptr
	textSecondary    uintptr
	textDim          uintptr
	textActive       uintptr
	downloadColor    uintptr // Bright color for charts/collapsed
	uploadColor      uintptr // Bright color for charts/collapsed
	downloadBarColor uintptr // Muted color for activity bars
	uploadBarColor   uintptr // Muted color for activity bars
}
