package main

import (
	"fmt"
	"sort"
	"time"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/lipgloss"
	tea "github.com/charmbracelet/bubbletea"
)

// Tab represents the current view
type Tab int

const (
	TabDashboard Tab = iota
	TabGraph
	TabPeers
	TabSpeedTest
)

// GraphStyle represents different graph rendering styles
type GraphStyle int

const (
	GraphLine GraphStyle = iota
	GraphArea
	GraphMirror
	GraphStacked
	GraphBars
	GraphDots
	GraphStep
	GraphBraille
	GraphBrailleArea
	GraphStyleCount // Total number of styles
)

// GraphStyleNames for display
var GraphStyleNames = []string{
	"Line",
	"Area",
	"Mirror",
	"Stacked",
	"Bars",
	"Dots",
	"Step",
	"Braille",
	"Braille Area",
}

// NetworkStats holds current network statistics
type NetworkStats struct {
	DownloadSpeed    float64   // bytes per second
	UploadSpeed      float64   // bytes per second
	DownloadHistory  []float64 // historical data points
	UploadHistory    []float64
	MaxDownload      float64 // capacity
	MaxUpload        float64
	TotalDownloaded  uint64 // session total
	TotalUploaded    uint64
	NetworkInterface string
	NetworkMode      string // "Internet", "LAN", "Mixed"
	Peers            []IPCPeer // active peers from IPC
}

// SpeedTestState represents speed test progress
type SpeedTestState struct {
	Running        bool
	Phase          string  // "download", "upload", "complete"
	Progress       float64 // 0.0 to 1.0
	DownloadResult float64
	UploadResult   float64
	Error          error
}

// Model is the main application model
type Model struct {
	// UI state
	activeTab    Tab
	width        int
	height       int
	help         help.Model
	keys         keyMap
	lastUpdate   time.Time
	graphWidth   int
	graphStyle   GraphStyle

	// Network data
	stats     NetworkStats
	speedTest SpeedTestState

	// History for graphs (60 samples = 1 minute at 1 sample/sec)
	downloadHistory []float64
	uploadHistory   []float64
	historyIndex    int

	// Peer list
	peers []PeerInfo

	// UI components
	spinner  spinner.Model
	progress progress.Model
}

// PeerInfo represents a network peer
type PeerInfo struct {
	Hostname      string
	FriendlyName  string
	IP            string
	DownloadSpeed float64
	UploadSpeed   float64
	LastSeen      time.Time
	IsFluxBit     bool
}

// Key bindings
type keyMap struct {
	Tab        key.Binding
	Quit       key.Binding
	Help       key.Binding
	SpeedTest  key.Binding
	GraphStyle key.Binding
	Left       key.Binding
	Right      key.Binding
	Up         key.Binding
	Down       key.Binding
}

func (k keyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Tab, k.GraphStyle, k.SpeedTest, k.Quit, k.Help}
}

func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Tab, k.SpeedTest, k.GraphStyle},
		{k.Left, k.Right},
		{k.Up, k.Down},
		{k.Quit, k.Help},
	}
}

var defaultKeys = keyMap{
	Tab: key.NewBinding(
		key.WithKeys("tab"),
		key.WithHelp("tab", "switch view"),
	),
	Quit: key.NewBinding(
		key.WithKeys("q", "ctrl+c"),
		key.WithHelp("q", "quit"),
	),
	Help: key.NewBinding(
		key.WithKeys("?"),
		key.WithHelp("?", "help"),
	),
	SpeedTest: key.NewBinding(
		key.WithKeys("s"),
		key.WithHelp("s", "speed test"),
	),
	GraphStyle: key.NewBinding(
		key.WithKeys("g"),
		key.WithHelp("g", "graph style"),
	),
	Left: key.NewBinding(
		key.WithKeys("left", "h"),
		key.WithHelp("←/h", "prev tab"),
	),
	Right: key.NewBinding(
		key.WithKeys("right", "l"),
		key.WithHelp("→/l", "next tab"),
	),
	Up: key.NewBinding(
		key.WithKeys("up", "k"),
		key.WithHelp("↑/k", "scroll up"),
	),
	Down: key.NewBinding(
		key.WithKeys("down", "j"),
		key.WithHelp("↓/j", "scroll down"),
	),
}

// Messages
type tickMsg time.Time
type statsUpdateMsg NetworkStats
type speedTestUpdateMsg SpeedTestState

// NewModel creates a new Model
func NewModel() Model {
	// Initialize spinner with a nice style
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = ProgressStyle

	// Initialize progress bar with gradient colors (green to teal)
	p := progress.New(
		progress.WithScaledGradient("#00cc00", "#008080"),
		progress.WithWidth(60),
	)

	return Model{
		activeTab:       TabDashboard,
		help:            help.New(),
		keys:            defaultKeys,
		graphWidth:      60,
		downloadHistory: make([]float64, 60),
		uploadHistory:   make([]float64, 60),
		stats: NetworkStats{
			NetworkMode:     "Internet",
			DownloadHistory: make([]float64, 60),
			UploadHistory:   make([]float64, 60),
		},
		spinner:  s,
		progress: p,
	}
}

// Init initializes the model
func (m Model) Init() tea.Cmd {
	return tea.Batch(
		tickCmd(),
		getInitialStats(),
		m.spinner.Tick,
	)
}

// tickCmd returns a command that ticks every second
func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// getInitialStats fetches initial network stats
func getInitialStats() tea.Cmd {
	return func() tea.Msg {
		stats := getNetworkStats()
		return statsUpdateMsg(stats)
	}
}

// Update handles messages
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, m.keys.Quit):
			return m, tea.Quit

		case key.Matches(msg, m.keys.Tab), key.Matches(msg, m.keys.Right):
			m.activeTab = (m.activeTab + 1) % 4
			return m, nil

		case key.Matches(msg, m.keys.Left):
			if m.activeTab == 0 {
				m.activeTab = 3
			} else {
				m.activeTab--
			}
			return m, nil

		case key.Matches(msg, m.keys.SpeedTest):
			if !m.speedTest.Running {
				return m, startSpeedTest()
			}
			return m, nil

		case key.Matches(msg, m.keys.GraphStyle):
			m.graphStyle = (m.graphStyle + 1) % GraphStyleCount
			return m, nil

		case key.Matches(msg, m.keys.Help):
			m.help.ShowAll = !m.help.ShowAll
			return m, nil
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.graphWidth = msg.Width - 10
		if m.graphWidth < 20 {
			m.graphWidth = 20
		}
		if m.graphWidth > 100 {
			m.graphWidth = 100
		}
		m.progress.Width = msg.Width - 10
		if m.progress.Width < 20 {
			m.progress.Width = 20
		}
		if m.progress.Width > 80 {
			m.progress.Width = 80
		}
		return m, nil

	case tickMsg:
		m.lastUpdate = time.Time(msg)
		return m, tea.Batch(
			tickCmd(),
			updateStats(),
		)

	case statsUpdateMsg:
		m.stats = NetworkStats(msg)
		// Update history
		m.downloadHistory[m.historyIndex] = m.stats.DownloadSpeed
		m.uploadHistory[m.historyIndex] = m.stats.UploadSpeed
		m.historyIndex = (m.historyIndex + 1) % 60
		// Update peers from IPC
		if len(m.stats.Peers) > 0 {
			m.peers = make([]PeerInfo, len(m.stats.Peers))
			for i, p := range m.stats.Peers {
				m.peers[i] = PeerInfo{
					Hostname:      p.Hostname,
					FriendlyName:  p.FriendlyName,
					IP:            p.IP,
					DownloadSpeed: p.DownloadSpeed,
					UploadSpeed:   p.UploadSpeed,
					IsFluxBit:     p.IsFluxBit,
				}
			}
		}
		return m, nil

	case speedTestUpdateMsg:
		m.speedTest = SpeedTestState(msg)
		if m.speedTest.Phase == "complete" {
			// Update capacities
			m.stats.MaxDownload = m.speedTest.DownloadResult
			m.stats.MaxUpload = m.speedTest.UploadResult
		}
		return m, nil

	case spinner.TickMsg:
		m.spinner, cmd = m.spinner.Update(msg)
		cmds = append(cmds, cmd)

	case progress.FrameMsg:
		progressModel, cmd := m.progress.Update(msg)
		m.progress = progressModel.(progress.Model)
		cmds = append(cmds, cmd)
	}

	return m, tea.Batch(cmds...)
}

// View renders the UI
func (m Model) View() string {
	if m.width == 0 {
		return "Loading..."
	}

	// Build the main view
	var content string

	// Header with tabs
	header := m.renderHeader()

	// Content based on active tab
	switch m.activeTab {
	case TabDashboard:
		content = m.renderDashboard()
	case TabGraph:
		content = m.renderGraph()
	case TabPeers:
		content = m.renderPeers()
	case TabSpeedTest:
		content = m.renderSpeedTest()
	}

	// Footer with help
	footer := m.renderFooter()

	return AppStyle.Width(m.width).Height(m.height).Render(
		header + "\n" + content + "\n\n" + footer,
	)
}

func (m Model) renderHeader() string {
	tabs := []string{"Dashboard", "Graph", "Peers", "Speed Test"}
	tabRow := ""

	for i, tab := range tabs {
		style := InactiveTabStyle
		if Tab(i) == m.activeTab {
			style = ActiveTabStyle
		}
		tabRow += style.Render(tab) + " "
	}

	title := TitleStyle.Render("FluxBit")
	return HeaderStyle.Width(m.width - 2).Render(title + "  " + tabRow)
}

func (m Model) renderDashboard() string {
	// Calculate panel widths
	leftWidth := (m.width * 3) / 5 // 60% for left side
	rightWidth := (m.width * 2) / 5 - 4 // 40% for right side

	if leftWidth < 30 {
		leftWidth = 30
	}
	if rightWidth < 25 {
		rightWidth = 25
	}

	// === LEFT COLUMN: SPEEDS & GRAPHS ===

	// Download section
	downValue, downUnit := formatSpeedParts(m.stats.DownloadSpeed)
	downDisplay := DownloadLabelStyle.Render("↓ Download Speed") + "\n" +
		DownloadStyle.Copy().Render(SpeedValueStyle.Render(downValue)) +
		SpeedUnitStyle.Render(" "+downUnit)

	// Download capacity bar and sparkline
	downRatio := 0.0
	if m.stats.MaxDownload > 0 {
		downRatio = m.stats.DownloadSpeed / m.stats.MaxDownload
	}
	barWidth := leftWidth - 8
	if barWidth < 20 {
		barWidth = 20
	}
	downBar := GradientBar(downRatio, barWidth, ColorDownload, ColorBorder)
	downSparkline := Sparkline(m.getOrderedHistory(m.downloadHistory), barWidth, ColorDownload)

	downloadPanel := PanelStyle.Width(leftWidth).Render(
		downDisplay + "\n" +
			downBar + "\n" +
			downSparkline,
	)

	// Upload section
	upValue, upUnit := formatSpeedParts(m.stats.UploadSpeed)
	upDisplay := UploadLabelStyle.Render("↑ Upload Speed") + "\n" +
		UploadStyle.Copy().Render(SpeedValueStyle.Render(upValue)) +
		SpeedUnitStyle.Render(" "+upUnit)

	// Upload capacity bar and sparkline
	upRatio := 0.0
	if m.stats.MaxUpload > 0 {
		upRatio = m.stats.UploadSpeed / m.stats.MaxUpload
	}
	upBar := GradientBar(upRatio, barWidth, ColorUpload, ColorBorder)
	upSparkline := Sparkline(m.getOrderedHistory(m.uploadHistory), barWidth, ColorUpload)

	uploadPanel := PanelStyle.Width(leftWidth).Render(
		upDisplay + "\n" +
			upBar + "\n" +
			upSparkline,
	)

	// Stack download and upload vertically
	leftColumn := lipgloss.JoinVertical(lipgloss.Left, downloadPanel, uploadPanel)

	// === RIGHT COLUMN: STATS & PEERS ===

	// Network stats section
	statsTitle := PanelTitleStyle.Render("Network Stats")
	statsContent := fmt.Sprintf(
		"%s  %s\n"+
			"%s  %s\n"+
			"%s  %s\n"+
			"%s  %s",
		HelpStyle.Render("Interface:"),
		m.stats.NetworkInterface,
		HelpStyle.Render("Mode:"),
		m.stats.NetworkMode,
		HelpStyle.Render("Capacity ↓:"),
		formatSpeed(m.stats.MaxDownload),
		HelpStyle.Render("Capacity ↑:"),
		formatSpeed(m.stats.MaxUpload),
	)

	statsPanel := PanelStyle.Width(rightWidth).Render(statsTitle + "\n" + statsContent)

	// Peers section
	peersTitle := PanelTitleStyle.Render(fmt.Sprintf("Peers (%d)", len(m.peers)))
	peersContent := m.renderPeersCompact(rightWidth - 4)
	peersPanel := PanelStyle.Width(rightWidth).Render(peersTitle + "\n" + peersContent)

	// Stack stats and peers vertically
	rightColumn := lipgloss.JoinVertical(lipgloss.Left, statsPanel, peersPanel)

	// === COMBINE LEFT AND RIGHT ===
	dashboard := lipgloss.JoinHorizontal(lipgloss.Top, leftColumn, rightColumn)

	// === STATUS BAR ===
	statusBar := m.renderStatusBar()

	return lipgloss.JoinVertical(lipgloss.Left, dashboard, statusBar)
}

func (m Model) renderGraph() string {
	graphWidth := m.width - 6
	if graphWidth < 20 {
		graphWidth = 20
	}

	downData := m.getOrderedHistory(m.downloadHistory)
	upData := m.getOrderedHistory(m.uploadHistory)

	// Render graph based on current style
	var graph string
	switch m.graphStyle {
	case GraphLine:
		graph = RenderLineGraph(downData, upData, graphWidth, 8)
	case GraphArea:
		graph = RenderAreaGraph(downData, upData, graphWidth, 8)
	case GraphMirror:
		graph = RenderMirrorGraph(downData, upData, graphWidth, 8)
	case GraphStacked:
		graph = RenderStackedGraph(downData, upData, graphWidth, 8)
	case GraphBars:
		graph = RenderBarsGraph(downData, upData, graphWidth, 8)
	case GraphDots:
		graph = RenderDotsGraph(downData, upData, graphWidth, 8)
	case GraphStep:
		graph = RenderStepGraph(downData, upData, graphWidth, 8)
	case GraphBraille:
		graph = RenderBrailleGraph(downData, upData, graphWidth, 8)
	case GraphBrailleArea:
		graph = RenderBrailleAreaGraph(downData, upData, graphWidth, 8)
	default:
		graph = DualSparkline(downData, upData, graphWidth)
	}

	// Legend with current style name
	styleName := GraphStyleNames[m.graphStyle]
	legend := DownloadStyle.Render("█ Download") + "  " +
		UploadStyle.Render("█ Upload") + "  " +
		HelpStyle.Render("["+styleName+"]")

	// Time labels
	timeLabel := HelpStyle.Render("← 60s                                now →")

	return GraphBoxStyle.Width(m.width - 4).Render(
		legend + "\n\n" +
			graph + "\n\n" +
			timeLabel,
	)
}

func (m Model) renderPeers() string {
	if len(m.peers) == 0 {
		return BoxStyle.Width(m.width - 4).Render(
			HelpStyle.Render("No peers discovered yet.\n\n" +
				"Peers running FluxBit on your local network\n" +
				"will appear here automatically."),
		)
	}

	// Sort peers by total bandwidth (download + upload) descending
	sortedPeers := make([]PeerInfo, len(m.peers))
	copy(sortedPeers, m.peers)
	sort.Slice(sortedPeers, func(i, j int) bool {
		totalI := sortedPeers[i].DownloadSpeed + sortedPeers[i].UploadSpeed
		totalJ := sortedPeers[j].DownloadSpeed + sortedPeers[j].UploadSpeed
		return totalI > totalJ
	})

	// Calculate column widths
	nameWidth := 20
	ipWidth := 15
	downWidth := 12
	upWidth := 12

	// Build table header
	header := lipgloss.JoinHorizontal(lipgloss.Left,
		TableHeaderStyle.Width(nameWidth).Render("Name"),
		TableHeaderStyle.Width(ipWidth).Render("IP Address"),
		TableHeaderStyle.Width(downWidth).Render("Download"),
		TableHeaderStyle.Width(upWidth).Render("Upload"),
	)

	// Build table rows
	rows := []string{}
	for i, peer := range sortedPeers {
		name := peer.Hostname
		if peer.FriendlyName != "" {
			name = peer.FriendlyName
		}
		// Truncate long names
		if len(name) > nameWidth-2 {
			name = name[:nameWidth-5] + "..."
		}

		// Truncate long IPs
		ip := peer.IP
		if len(ip) > ipWidth-2 {
			ip = ip[:ipWidth-5] + "..."
		}

		// Choose row style (alternating colors)
		rowStyle := TableRowStyle
		if i%2 == 1 {
			rowStyle = TableRowAltStyle
		}

		row := lipgloss.JoinHorizontal(lipgloss.Left,
			rowStyle.Copy().Width(nameWidth).Render(name),
			rowStyle.Copy().Width(ipWidth).Render(ip),
			rowStyle.Copy().Width(downWidth).Render(DownloadStyle.Render(formatSpeed(peer.DownloadSpeed))),
			rowStyle.Copy().Width(upWidth).Render(UploadStyle.Render(formatSpeed(peer.UploadSpeed))),
		)

		rows = append(rows, row)
	}

	// Combine header and rows
	table := header + "\n" + lipgloss.JoinVertical(lipgloss.Left, rows...)

	return BoxStyle.Width(m.width - 4).Render(table)
}

func (m Model) renderSpeedTest() string {
	if m.speedTest.Running {
		// Use bubbles progress bar with gradient colors
		progressBar := m.progress.ViewAs(m.speedTest.Progress)

		// Determine phase label with color
		phaseLabel := ""
		switch m.speedTest.Phase {
		case "download":
			phaseLabel = DownloadStyle.Render("Testing Download Speed")
		case "upload":
			phaseLabel = UploadStyle.Render("Testing Upload Speed")
		default:
			phaseLabel = TitleStyle.Render("Initializing...")
		}

		return BoxStyle.Width(m.width - 4).Render(
			m.spinner.View() + " " + TitleStyle.Render("Speed Test Running...") + "\n\n" +
				phaseLabel + "\n\n" +
				progressBar + "\n\n" +
				HelpStyle.Render("Please wait..."),
		)
	}

	if m.speedTest.DownloadResult > 0 || m.speedTest.UploadResult > 0 {
		return BoxStyle.Width(m.width - 4).Render(
			TitleStyle.Render("Speed Test Results") + "\n\n" +
				DownloadStyle.Render("Download: "+formatSpeed(m.speedTest.DownloadResult)) + "\n" +
				UploadStyle.Render("Upload: "+formatSpeed(m.speedTest.UploadResult)) + "\n\n" +
				HelpStyle.Render("Press 's' to run again"),
		)
	}

	return BoxStyle.Width(m.width - 4).Render(
		TitleStyle.Render("Speed Test") + "\n\n" +
			"Test your connection speed using\n" +
			"Speedtest.net or Cloudflare servers.\n\n" +
			HelpStyle.Render("Press 's' to start"),
	)
}

func (m Model) renderFooter() string {
	helpView := m.help.View(m.keys)
	return StatusBarStyle.Width(m.width).Render(helpView)
}

// getOrderedHistory returns history ordered from oldest to newest
func (m Model) getOrderedHistory(history []float64) []float64 {
	result := make([]float64, len(history))
	for i := 0; i < len(history); i++ {
		idx := (m.historyIndex + i) % len(history)
		result[i] = history[idx]
	}
	return result
}

// Helper functions
func formatSpeed(bytesPerSec float64) string {
	bitsPerSec := bytesPerSec * 8
	switch {
	case bitsPerSec >= 1e9:
		return fmt.Sprintf("%.1f Gbps", bitsPerSec/1e9)
	case bitsPerSec >= 1e6:
		return fmt.Sprintf("%.1f Mbps", bitsPerSec/1e6)
	case bitsPerSec >= 1e3:
		return fmt.Sprintf("%.1f Kbps", bitsPerSec/1e3)
	default:
		return fmt.Sprintf("%.0f bps", bitsPerSec)
	}
}

func formatSpeedParts(bytesPerSec float64) (string, string) {
	bitsPerSec := bytesPerSec * 8
	switch {
	case bitsPerSec >= 1e9:
		return fmt.Sprintf("%.1f", bitsPerSec/1e9), "Gbps"
	case bitsPerSec >= 1e6:
		return fmt.Sprintf("%.1f", bitsPerSec/1e6), "Mbps"
	case bitsPerSec >= 1e3:
		return fmt.Sprintf("%.1f", bitsPerSec/1e3), "Kbps"
	default:
		return fmt.Sprintf("%.0f", bitsPerSec), "bps"
	}
}

func formatBytes(bytes uint64) string {
	switch {
	case bytes >= 1e12:
		return fmt.Sprintf("%.2f TB", float64(bytes)/1e12)
	case bytes >= 1e9:
		return fmt.Sprintf("%.2f GB", float64(bytes)/1e9)
	case bytes >= 1e6:
		return fmt.Sprintf("%.2f MB", float64(bytes)/1e6)
	case bytes >= 1e3:
		return fmt.Sprintf("%.2f KB", float64(bytes)/1e3)
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

// renderPeersCompact renders a compact peer list for the dashboard
func (m Model) renderPeersCompact(width int) string {
	if len(m.peers) == 0 {
		return HelpStyle.Render("No peers discovered")
	}

	// Sort peers by total bandwidth
	sortedPeers := make([]PeerInfo, len(m.peers))
	copy(sortedPeers, m.peers)
	sort.Slice(sortedPeers, func(i, j int) bool {
		totalI := sortedPeers[i].DownloadSpeed + sortedPeers[i].UploadSpeed
		totalJ := sortedPeers[j].DownloadSpeed + sortedPeers[j].UploadSpeed
		return totalI > totalJ
	})

	content := ""
	for i, peer := range sortedPeers {
		if i >= 5 { // Limit to 5 peers in compact view
			content += HelpStyle.Render(fmt.Sprintf("\n...and %d more", len(sortedPeers)-5))
			break
		}

		name := peer.Hostname
		if peer.FriendlyName != "" {
			name = peer.FriendlyName
		}

		// Truncate name if too long
		if len(name) > 15 {
			name = name[:12] + "..."
		}

		peerLine := fmt.Sprintf("• %s  ", name) +
			DownloadStyle.Render(formatSpeed(peer.DownloadSpeed)) + " " +
			UploadStyle.Render(formatSpeed(peer.UploadSpeed))

		content += peerLine
		if i < len(sortedPeers)-1 && i < 4 {
			content += "\n"
		}
	}

	return content
}

// renderStatusBar renders a status bar at the bottom
func (m Model) renderStatusBar() string {
	status := HelpStyle.Render(fmt.Sprintf(
		"Updated: %s  |  Total ↓ %s  ↑ %s",
		m.lastUpdate.Format("15:04:05"),
		formatBytes(m.stats.TotalDownloaded),
		formatBytes(m.stats.TotalUploaded),
	))
	return StatusBarStyle.Width(m.width).Render(status)
}
