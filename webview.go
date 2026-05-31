package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/jchv/go-webview2"
)

// WebView2 instance for super mode
var (
	superWebView  webview2.WebView
	webViewReady  bool
	webViewMutex  sync.Mutex
	webViewClosed bool
)

// initSuperWebView creates the WebView2 for super expanded mode
func initSuperWebView() error {
	webViewMutex.Lock()
	defer webViewMutex.Unlock()

	if superWebView != nil {
		return nil
	}

	webViewClosed = false
	webViewReady = false

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     false,
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  "FluxBit",
			Width:  uint(superWidth),
			Height: uint(superHeight),
			Center: true,
		},
	})
	if w == nil {
		return fmt.Errorf("failed to create WebView2")
	}

	superWebView = w

	// Bind collapse function
	w.Bind("collapse", func() {
		webViewMutex.Lock()
		webViewReady = false
		webViewClosed = true
		webViewMutex.Unlock()
		w.Terminate()
	})

	// Bind ready function
	w.Bind("pageReady", func() {
		webViewMutex.Lock()
		if !webViewClosed {
			webViewReady = true
		}
		webViewMutex.Unlock()
		// Send initial settings
		go func() {
			updateWebViewTheme(currentTheme)
			updateWebViewGraphStyle(currentGraphStyle)
		}()
	})

	// Inject script to call pageReady when DOM is loaded
	w.Init(`document.addEventListener('DOMContentLoaded', function() { if(window.pageReady) pageReady(); });`)

	// Load dashboard HTML
	htmlPath := getDashboardPath()
	if _, err := os.Stat(htmlPath); err == nil {
		w.Navigate("file:///" + filepath.ToSlash(htmlPath))
	} else {
		w.SetHtml(getMinimalDashboardHTML())
	}

	return nil
}

// runSuperWebView runs the WebView2 event loop (blocking)
func runSuperWebView() {
	webViewMutex.Lock()
	w := superWebView
	webViewMutex.Unlock()

	if w != nil {
		w.Run()
	}
}

// destroySuperWebView cleans up WebView2 resources
func destroySuperWebView() {
	webViewMutex.Lock()
	defer webViewMutex.Unlock()

	webViewReady = false
	webViewClosed = true

	if superWebView != nil {
		superWebView.Destroy()
		superWebView = nil
	}
}

// updateWebViewSpeeds sends speed data to the dashboard
func updateWebViewSpeeds(downMbps, upMbps, maxMbps float64) {
	webViewMutex.Lock()
	if superWebView == nil || !webViewReady || webViewClosed {
		webViewMutex.Unlock()
		return
	}
	w := superWebView
	webViewMutex.Unlock()

	downMBps := downMbps / 8.0
	upMBps := upMbps / 8.0
	maxMBps := maxMbps / 8.0
	js := fmt.Sprintf("if(typeof updateSpeeds==='function')updateSpeeds(%f,%f,%f)", downMBps, upMBps, maxMBps)

	w.Dispatch(func() {
		webViewMutex.Lock()
		if superWebView != nil && webViewReady && !webViewClosed {
			superWebView.Eval(js)
		}
		webViewMutex.Unlock()
	})
}

// updateWebViewStats sends stats to the dashboard
func updateWebViewStats(peakDown, peakUp, totalDownGB, totalUpGB float64) {
	webViewMutex.Lock()
	if superWebView == nil || !webViewReady || webViewClosed {
		webViewMutex.Unlock()
		return
	}
	w := superWebView
	webViewMutex.Unlock()

	peakDownMBps := peakDown / 8.0
	peakUpMBps := peakUp / 8.0
	js := fmt.Sprintf("if(typeof updateStats==='function')updateStats(%f,%f,%f,%f)", peakDownMBps, peakUpMBps, totalDownGB, totalUpGB)

	w.Dispatch(func() {
		webViewMutex.Lock()
		if superWebView != nil && webViewReady && !webViewClosed {
			superWebView.Eval(js)
		}
		webViewMutex.Unlock()
	})
}

// updateWebViewNetwork sends network info to the dashboard
func updateWebViewNetwork(iface, ip, gateway string) {
	webViewMutex.Lock()
	if superWebView == nil || !webViewReady || webViewClosed {
		webViewMutex.Unlock()
		return
	}
	w := superWebView
	webViewMutex.Unlock()

	js := fmt.Sprintf("if(typeof updateNetworkInfo==='function')updateNetworkInfo('%s','%s','%s','-')", iface, ip, gateway)

	w.Dispatch(func() {
		webViewMutex.Lock()
		if superWebView != nil && webViewReady && !webViewClosed {
			superWebView.Eval(js)
		}
		webViewMutex.Unlock()
	})
}

// PeerData for JSON encoding
type PeerData struct {
	Name      string  `json:"name"`
	IP        string  `json:"ip"`
	Active    bool    `json:"active"`
	IsFluxBit bool    `json:"isFluxBit"`
	DownSpeed float64 `json:"downSpeed,omitempty"`
	UpSpeed   float64 `json:"upSpeed,omitempty"`
}

// updateWebViewGraphStyle sends graph style to the dashboard
func updateWebViewGraphStyle(style int) {
	webViewMutex.Lock()
	if superWebView == nil || !webViewReady || webViewClosed {
		webViewMutex.Unlock()
		return
	}
	w := superWebView
	webViewMutex.Unlock()

	js := fmt.Sprintf("if(typeof setGraphStyle==='function')setGraphStyle(%d)", style)

	w.Dispatch(func() {
		webViewMutex.Lock()
		if superWebView != nil && webViewReady && !webViewClosed {
			superWebView.Eval(js)
		}
		webViewMutex.Unlock()
	})
}

// updateWebViewTheme sends current theme to the dashboard
func updateWebViewTheme(theme int) {
	webViewMutex.Lock()
	if superWebView == nil || !webViewReady || webViewClosed {
		webViewMutex.Unlock()
		return
	}
	w := superWebView
	webViewMutex.Unlock()

	js := fmt.Sprintf("if(typeof setTheme==='function')setTheme(%d)", theme)

	w.Dispatch(func() {
		webViewMutex.Lock()
		if superWebView != nil && webViewReady && !webViewClosed {
			superWebView.Eval(js)
		}
		webViewMutex.Unlock()
	})
}

// updateWebViewPeers sends peer list to the dashboard
func updateWebViewPeers(peers []PeerData) {
	webViewMutex.Lock()
	if superWebView == nil || !webViewReady || webViewClosed {
		webViewMutex.Unlock()
		return
	}
	w := superWebView
	webViewMutex.Unlock()

	data, _ := json.Marshal(peers)
	js := fmt.Sprintf("if(typeof updatePeers==='function')updatePeers(%s)", string(data))

	w.Dispatch(func() {
		webViewMutex.Lock()
		if superWebView != nil && webViewReady && !webViewClosed {
			superWebView.Eval(js)
		}
		webViewMutex.Unlock()
	})
}

// getDashboardPath returns the path to dashboard.html
func getDashboardPath() string {
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	return filepath.Join(dir, "assets", "dashboard.html")
}

// getMinimalDashboardHTML returns fallback HTML if file not found
func getMinimalDashboardHTML() string {
	return `<!DOCTYPE html>
<html><head><style>
body{background:#1a1a1a;color:#fff;font-family:sans-serif;display:flex;align-items:center;justify-content:center;height:100vh;margin:0}
.msg{text-align:center}h1{color:#008080}
</style></head><body>
<div class="msg"><h1>FluxBit</h1><p>Dashboard loading...</p></div>
</body></html>`
}
