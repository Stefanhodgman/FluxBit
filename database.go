package main

import (
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

// getDBPath returns the path to the database file in %APPDATA%\FluxCap
func getDBPath() string {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		return "fluxcap.db"
	}
	return filepath.Join(appData, "FluxCap", "fluxcap.db")
}

// getOldDBPath returns the legacy database path for migration
func getOldDBPath() string {
	return "C:\\FluxCap\\fluxcap.db"
}

// ensureDBDir creates the database directory if it doesn't exist
func ensureDBDir() error {
	dbPath := getDBPath()
	dir := filepath.Dir(dbPath)
	return os.MkdirAll(dir, 0755)
}

// copyFile copies a file from src to dst
func copyFile(src, dst string) error {
	sourceFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sourceFile.Close()

	destFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer destFile.Close()

	_, err = io.Copy(destFile, sourceFile)
	if err != nil {
		return err
	}
	return destFile.Sync()
}

// verifyDBIntegrity checks if a database file is valid
func verifyDBIntegrity(path string) error {
	testDB, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer testDB.Close()

	var result string
	err = testDB.QueryRow("PRAGMA integrity_check").Scan(&result)
	if err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("integrity check failed: %s", result)
	}
	return nil
}

// migrateDB migrates the database from the old location to the new location
func migrateDB() error {
	oldPath := getOldDBPath()
	newPath := getDBPath()

	// If new DB already exists, no migration needed
	if _, err := os.Stat(newPath); err == nil {
		return nil
	}

	// Check if old DB exists
	if _, err := os.Stat(oldPath); os.IsNotExist(err) {
		return nil // Fresh install
	}

	// Ensure target directory exists
	if err := ensureDBDir(); err != nil {
		return fmt.Errorf("migration: failed to create directory: %w", err)
	}

	// Copy database file
	if err := copyFile(oldPath, newPath); err != nil {
		return fmt.Errorf("migration: failed to copy database: %w", err)
	}

	// Verify the new database
	if err := verifyDBIntegrity(newPath); err != nil {
		os.Remove(newPath)
		return fmt.Errorf("migration: verification failed: %w", err)
	}

	return nil
}

func initDB() error {
	// Attempt migration from old location
	if err := migrateDB(); err != nil {
		// Log but continue - user starts fresh
	}

	// Ensure directory exists
	if err := ensureDBDir(); err != nil {
		return fmt.Errorf("failed to create database directory: %w", err)
	}

	var err error
	db, err = sql.Open("sqlite", getDBPath())
	if err != nil {
		return err
	}

	// Test connection
	if err := db.Ping(); err != nil {
		db.Close()
		db = nil
		return fmt.Errorf("database connection failed: %w", err)
	}

	// Create tables
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS samples (
			timestamp INTEGER PRIMARY KEY,
			download REAL,
			upload REAL
		);
		CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT
		);
		CREATE TABLE IF NOT EXISTS gateway_capacity (
			gateway_id TEXT PRIMARY KEY,
			gateway_ip TEXT,
			ssid TEXT,
			download_capacity REAL,
			upload_capacity REAL,
			lan_down_capacity REAL DEFAULT 0,
			lan_up_capacity REAL DEFAULT 0,
			last_speed_test INTEGER,
			last_lan_test INTEGER DEFAULT 0,
			last_seen INTEGER
		);
		CREATE INDEX IF NOT EXISTS idx_samples_time ON samples(timestamp);
		CREATE INDEX IF NOT EXISTS idx_gateway_lastseen ON gateway_capacity(last_seen);
	`)
	if err != nil {
		db.Close()
		db = nil
		return fmt.Errorf("schema creation failed: %w", err)
	}

	// Migrate existing gateway_capacity tables to add LAN fields
	// (ALTER TABLE ADD COLUMN is safe - it does nothing if column exists)
	db.Exec("ALTER TABLE gateway_capacity ADD COLUMN lan_down_capacity REAL DEFAULT 0")
	db.Exec("ALTER TABLE gateway_capacity ADD COLUMN lan_up_capacity REAL DEFAULT 0")
	db.Exec("ALTER TABLE gateway_capacity ADD COLUMN last_lan_test INTEGER DEFAULT 0")

	// Clean up old samples (keep last 7 days)
	cutoff := time.Now().Add(-7 * 24 * time.Hour).Unix()
	_, _ = db.Exec("DELETE FROM samples WHERE timestamp < ?", cutoff)

	return nil
}

// showDBErrorNotification displays a warning when database initialization fails
func showDBErrorNotification(err error) {
	msg := fmt.Sprintf("FluxCap cannot initialize database:\n%v\n\n"+
		"The app will run without data persistence.", err)

	messageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(msg))),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("FluxCap - Database Warning"))),
		MB_ICONWARNING,
	)
}

func saveSample(timestamp int64, download, upload float64) {
	if db == nil {
		return
	}
	_, _ = db.Exec("INSERT OR REPLACE INTO samples (timestamp, download, upload) VALUES (?, ?, ?)",
		timestamp, download, upload)
}

func loadHistory() {
	if db == nil {
		return
	}

	now := time.Now().Unix()

	// Load last 60 seconds for 1-minute view
	rows, err := db.Query("SELECT timestamp, download, upload FROM samples WHERE timestamp > ? ORDER BY timestamp ASC", now-60)
	if err == nil {
		defer rows.Close()
		historyIndex1Min = 0
		for rows.Next() {
			var ts int64
			var down, up float64
			if rows.Scan(&ts, &down, &up) == nil {
				downloadHistory1Min[historyIndex1Min%GRAPH_SAMPLES] = down
				uploadHistory1Min[historyIndex1Min%GRAPH_SAMPLES] = up
				historyIndex1Min++
			}
		}
		historyIndex1Min = historyIndex1Min % GRAPH_SAMPLES
	}

	// Load last hour (aggregate to 1-minute samples = 60 samples)
	rows, err = db.Query(`
		SELECT (timestamp / 60) * 60 as minute, MAX(download), MAX(upload)
		FROM samples
		WHERE timestamp > ?
		GROUP BY minute
		ORDER BY minute ASC`, now-3600)
	if err == nil {
		defer rows.Close()
		historyIndex1Hour = 0
		for rows.Next() {
			var ts int64
			var down, up float64
			if rows.Scan(&ts, &down, &up) == nil {
				downloadHistory1Hour[historyIndex1Hour%GRAPH_SAMPLES] = down
				uploadHistory1Hour[historyIndex1Hour%GRAPH_SAMPLES] = up
				historyIndex1Hour++
			}
		}
		historyIndex1Hour = historyIndex1Hour % GRAPH_SAMPLES
	}

	// Load last day (aggregate to 5-minute samples = ~288 samples, we use 60)
	rows, err = db.Query(`
		SELECT (timestamp / 300) * 300 as period, MAX(download), MAX(upload)
		FROM samples
		WHERE timestamp > ?
		GROUP BY period
		ORDER BY period ASC`, now-86400)
	if err == nil {
		defer rows.Close()
		historyIndex1Day = 0
		for rows.Next() {
			var ts int64
			var down, up float64
			if rows.Scan(&ts, &down, &up) == nil {
				downloadHistory1Day[historyIndex1Day%GRAPH_SAMPLES] = down
				uploadHistory1Day[historyIndex1Day%GRAPH_SAMPLES] = up
				historyIndex1Day++
			}
		}
		historyIndex1Day = historyIndex1Day % GRAPH_SAMPLES
	}
}

func saveSetting(key, value string) {
	if db == nil {
		return
	}
	_, _ = db.Exec("INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)", key, value)
}

func loadSetting(key string) string {
	if db == nil {
		return ""
	}
	var value string
	err := db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&value)
	if err != nil {
		return ""
	}
	return value
}

// loadGatewayCapacity loads capacity for a specific gateway
func loadGatewayCapacity(gatewayID string) *GatewayCapacity {
	if db == nil {
		return nil
	}

	var cap GatewayCapacity
	var lastSpeedTest, lastLANTest, lastSeen int64

	err := db.QueryRow(`
		SELECT gateway_id, gateway_ip, ssid, download_capacity, upload_capacity,
		       COALESCE(lan_down_capacity, 0), COALESCE(lan_up_capacity, 0),
		       last_speed_test, COALESCE(last_lan_test, 0), last_seen
		FROM gateway_capacity WHERE gateway_id = ?`, gatewayID).Scan(
		&cap.GatewayMAC, &cap.GatewayIP, &cap.SSID,
		&cap.DownloadCapacity, &cap.UploadCapacity,
		&cap.LANDownCapacity, &cap.LANUpCapacity,
		&lastSpeedTest, &lastLANTest, &lastSeen)

	if err != nil {
		return nil
	}

	cap.LastSpeedTest = time.Unix(lastSpeedTest, 0)
	cap.LastLANTest = time.Unix(lastLANTest, 0)
	cap.LastSeen = time.Unix(lastSeen, 0)
	return &cap
}

// saveGatewayCapacity saves capacity for a specific gateway
func saveGatewayCapacity(cap *GatewayCapacity) {
	if db == nil || cap == nil {
		return
	}

	_, err := db.Exec(`
		INSERT OR REPLACE INTO gateway_capacity
		(gateway_id, gateway_ip, ssid, download_capacity, upload_capacity,
		 lan_down_capacity, lan_up_capacity, last_speed_test, last_lan_test, last_seen)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		cap.GatewayMAC, cap.GatewayIP, cap.SSID,
		cap.DownloadCapacity, cap.UploadCapacity,
		cap.LANDownCapacity, cap.LANUpCapacity,
		cap.LastSpeedTest.Unix(), cap.LastLANTest.Unix(), cap.LastSeen.Unix())

	if err != nil && databaseLogger != nil {
		databaseLogger.Printf("Failed to save gateway capacity: %v", err)
	}
}

// updateGatewayLastSeen updates only the last_seen timestamp for a gateway
func updateGatewayLastSeen(gatewayID string) {
	if db == nil {
		return
	}
	_, _ = db.Exec("UPDATE gateway_capacity SET last_seen = ? WHERE gateway_id = ?",
		time.Now().Unix(), gatewayID)
}

// cleanupOldGateways removes gateways not seen in the specified number of days
func cleanupOldGateways(daysOld int) {
	if db == nil {
		return
	}
	cutoff := time.Now().Add(-time.Duration(daysOld) * 24 * time.Hour).Unix()
	_, _ = db.Exec("DELETE FROM gateway_capacity WHERE last_seen < ?", cutoff)
}
