package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	watchdog "github.com/Mritunjay2005/watchDog"
)

// ─── Config ──────────────────────────────────────────────────────────────────

type Config struct {
	WatchDir    string        `json:"watch_dir"`
	LogDir      string        `json:"log_dir"`
	Debounce    time.Duration `json:"debounce_ms"`
	IgnoreDirs  []string      `json:"ignore_dirs"`
	AlertOnExt  []string      `json:"alert_on_ext"`
}

func loadConfig(path string) (*Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	cfg := &Config{}
	if err := json.NewDecoder(f).Decode(cfg); err != nil {
		return nil, err
	}
	if cfg.Debounce == 0 {
		cfg.Debounce = 200 * time.Millisecond
	}
	return cfg, nil
}

// ─── Audit Logger ────────────────────────────────────────────────────────────

type AuditLogger struct {
	file    *os.File
	console *log.Logger
	audit   *log.Logger
	stats   map[string]int
}

func NewAuditLogger(logDir string) (*AuditLogger, error) {
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return nil, err
	}

	logFile := filepath.Join(logDir, fmt.Sprintf("audit-%s.log", time.Now().Format("2006-01-02")))
	f, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return nil, err
	}

	return &AuditLogger{
		file:    f,
		console: log.New(os.Stdout, "", 0),
		audit:   log.New(f, "", 0),
		stats:   make(map[string]int),
	}, nil
}

func (a *AuditLogger) Log(e watchdog.Event, label, emoji string) {
	ts := e.Time.Format("15:04:05")
	op := e.Op.String()
	relPath := filepath.Base(e.Path)

	consoleLine := fmt.Sprintf("[%s] %s  %-10s  %s", ts, emoji, op, relPath)
	auditLine := fmt.Sprintf("[%s] [%s] [%s] path=%s size=%d",
		e.Time.Format(time.RFC3339), label, op, e.Path, e.Size)

	a.console.Println(consoleLine)
	a.audit.Println(auditLine)
	a.stats[op]++
}

func (a *AuditLogger) Summary() {
	fmt.Println("\n━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	fmt.Println("  📊  Session Summary")
	fmt.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	total := 0
	for op, count := range a.stats {
		fmt.Printf("  %-12s %d\n", op, count)
		total += count
	}
	fmt.Printf("  %-12s %d\n", "TOTAL", total)
	fmt.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
}

func (a *AuditLogger) Close() {
	a.file.Close()
}

// ─── Backup Engine ───────────────────────────────────────────────────────────

type BackupEngine struct {
	backupRoot string
	logger     *AuditLogger
}

func NewBackupEngine(root string, logger *AuditLogger) *BackupEngine {
	return &BackupEngine{backupRoot: root, logger: logger}
}

func (b *BackupEngine) Snapshot(e watchdog.Event) {
	// Only snapshot on modify/create, skip deletes
	if e.Op == watchdog.Deleted {
		return
	}

	src, err := os.ReadFile(e.Path)
	if err != nil {
		return // file may have already moved
	}

	ts := e.Time.Format("20060102-150405")
	base := filepath.Base(e.Path)
	backupDir := filepath.Join(b.backupRoot, "snapshots", ts)
	_ = os.MkdirAll(backupDir, 0755)

	dest := filepath.Join(backupDir, base)
	if err := os.WriteFile(dest, src, 0644); err != nil {
		b.logger.console.Printf("[backup] ❌ failed to snapshot %s: %v", base, err)
		return
	}
	b.logger.console.Printf("[backup] 💾 snapshotted → snapshots/%s/%s", ts, base)
}

// ─── Alert Engine ────────────────────────────────────────────────────────────

type AlertEngine struct {
	alertExts map[string]bool
	logger    *AuditLogger
}

func NewAlertEngine(exts []string, logger *AuditLogger) *AlertEngine {
	m := make(map[string]bool)
	for _, ext := range exts {
		m[ext] = true
	}
	return &AlertEngine{alertExts: m, logger: logger}
}

func (a *AlertEngine) Check(e watchdog.Event) {
	ext := filepath.Ext(e.Path)
	if a.alertExts[ext] {
		msg := fmt.Sprintf(
			"\n  ┌─────────────────────────────────┐\n  │  🚨  ALERT: sensitive file %s │\n  │  %s\n  └─────────────────────────────────┘",
			e.Op.String(), filepath.Base(e.Path),
		)
		a.logger.console.Println(msg)
	}
}

// ─── Main ────────────────────────────────────────────────────────────────────

func main() {
	cfgPath := flag.String("config", "config.json", "path to config file")
	flag.Parse()

	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	logger, err := NewAuditLogger(cfg.LogDir)
	if err != nil {
		log.Fatalf("logger error: %v", err)
	}
	defer logger.Close()

	backup := NewBackupEngine(".", logger)
	alert := NewAlertEngine(cfg.AlertOnExt, logger)

	// ── Build watcher ──────────────────────────────────────────────────────
	w := watchdog.New(
		watchdog.WithDebounce(cfg.Debounce),
		watchdog.WithRecursive(true),
		watchdog.WithIgnore(append(cfg.IgnoreDirs, "snapshots", "logs", ".git")...),
	)

	// Handler: Go source files
	w.On(watchdog.Modified|watchdog.Created, "**/*.go", func(e watchdog.Event) {
		logger.Log(e, "GO", "🔵")
		backup.Snapshot(e)
	})
	w.On(watchdog.Deleted, "**/*.go", func(e watchdog.Event) {
		logger.Log(e, "GO", "🔵")
	})

	// Handler: Config files (YAML / JSON / TOML / ENV)
	w.On(watchdog.Modified|watchdog.Created|watchdog.Deleted, "**/*.yaml", func(e watchdog.Event) {
		logger.Log(e, "CONFIG", "🟡")
		alert.Check(e)
		backup.Snapshot(e)
	})
	w.On(watchdog.Modified|watchdog.Created|watchdog.Deleted, "**/*.json", func(e watchdog.Event) {
		logger.Log(e, "CONFIG", "🟡")
		backup.Snapshot(e)
	})
	w.On(watchdog.Modified|watchdog.Created|watchdog.Deleted, "**/*.env", func(e watchdog.Event) {
		logger.Log(e, "ENV", "🔴")
		alert.Check(e)
		backup.Snapshot(e)
	})
	w.On(watchdog.Modified|watchdog.Created|watchdog.Deleted, "**/*.toml", func(e watchdog.Event) {
		logger.Log(e, "CONFIG", "🟡")
		backup.Snapshot(e)
	})

	// Handler: Markdown / docs
	w.On(watchdog.Modified|watchdog.Created, "**/*.md", func(e watchdog.Event) {
		logger.Log(e, "DOCS", "📝")
	})

	// Handler: SQL / migration files — high alert
	w.On(watchdog.Modified|watchdog.Created|watchdog.Deleted, "**/*.sql", func(e watchdog.Event) {
		logger.Log(e, "SQL", "🟠")
		alert.Check(e)
		backup.Snapshot(e)
	})

	// Handler: Rename events on any file
	w.On(watchdog.Renamed, "**/*", func(e watchdog.Event) {
		logger.Log(e, "RENAME", "✏️ ")
	})

	// ── Start ──────────────────────────────────────────────────────────────
	if err := w.Start(cfg.WatchDir); err != nil {
		log.Fatalf("watcher failed to start: %v", err)
	}
	defer w.Stop()

	absDir, _ := filepath.Abs(cfg.WatchDir)
	fmt.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	fmt.Println("  🐕  DevVault — File Audit & Snapshot Monitor")
	fmt.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	fmt.Printf("  📁  Watching : %s\n", absDir)
	fmt.Printf("  📋  Log dir  : %s\n", cfg.LogDir)
	fmt.Printf("  ⏱️   Debounce : %s\n", cfg.Debounce)
	fmt.Printf("  🚫  Ignoring : %v\n", cfg.IgnoreDirs)
	fmt.Println("  Press Ctrl+C to stop")
	fmt.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// ── Graceful shutdown ─────────────────────────────────────────────────
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	logger.Summary()
	fmt.Println("\n  👋  DevVault stopped cleanly.")
}
