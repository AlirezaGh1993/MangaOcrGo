package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"mangaserver/internal/paths"
)

const serverURL = "http://127.0.0.1:6465"

type browserSettings struct {
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	Lang          string `json:"lang"`
	Kiosk         bool   `json:"kiosk"`
}

func defaultSettings() browserSettings {
	return browserSettings{Width: 1280, Height: 800, Lang: "fa", Kiosk: false}
}

func browserDir(exeDir string) string { return filepath.Join(exeDir, "browser") }

func loadSettings(exeDir string) browserSettings {
	s := defaultSettings()
	if b, err := os.ReadFile(filepath.Join(browserDir(exeDir), "settings.json")); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	if s.Width < 640 {
		s.Width = 1280
	}
	if s.Height < 480 {
		s.Height = 800
	}
	if s.Lang == "" {
		s.Lang = "fa"
	}
	return s
}

func saveSettings(exeDir string, s browserSettings) {
	_ = os.MkdirAll(browserDir(exeDir), 0o755)
	b, _ := json.MarshalIndent(s, "", "  ")
	_ = os.WriteFile(filepath.Join(browserDir(exeDir), "settings.json"), b, 0o644)
}

// findChrome هم chrome.exe در ریشهٔ browser/ و هم در یک زیرپوشه را پیدا می‌کند.
func findChrome(exeDir string) string {
	b := browserDir(exeDir)
	direct := filepath.Join(b, "chrome.exe")
	if fileExists(direct) {
		return direct
	}
	entries, err := os.ReadDir(b)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if e.IsDir() {
			cand := filepath.Join(b, e.Name(), "chrome.exe")
			if fileExists(cand) {
				return cand
			}
		}
	}
	return ""
}

func buildArgs(exeDir string, s browserSettings) []string {
	b := browserDir(exeDir)
	profile := filepath.Join(b, "profile")
	cache := filepath.Join(b, "cache")
	url := serverURL + "/"
	args := []string{
		"--app=" + url,
		"--user-data-dir=" + profile,
		"--disk-cache-dir=" + cache,
		fmt.Sprintf("--window-size=%d,%d", s.Width, s.Height),
		"--window-position=80,60",
		"--no-first-run",
		"--no-default-browser-check",
		// ungoogled خودش سرویس‌های گوگل را حذف کرده؛ این‌ها محکم‌کاری اضافه‌اند:
		"--disable-background-networking",
		"--disable-component-update",
		"--disable-domain-reliability",
		"--disable-sync",
		"--disable-breakpad",
		"--disable-crash-reporter",
		"--metrics-recording-only",
		"--no-pings",
		"--no-report-upload",
		"--disable-features=Translate,MediaRouter,OptimizationHints,InterestFeedContentSuggestions",
		"--disable-background-timer-throttling",
		"--disable-renderer-backgrounding",
		"--disable-backgrounding-occluded-windows",
		"--lang=" + s.Lang,
	}
	if s.Kiosk {
		args = append(args, "--kiosk")
	}
	return args
}

func main() {
	exeDir, err := paths.ExeDir()
	if err != nil {
		fatal(err)
	}
	_ = os.MkdirAll(browserDir(exeDir), 0o755)
	settings := loadSettings(exeDir)
	saveSettings(exeDir, settings)

	chrome := findChrome(exeDir)
	if chrome == "" {
		fmt.Println("[!] مرورگر پرتابل یافت نشد:", filepath.Join(browserDir(exeDir), "chrome.exe"))
		fmt.Println("    ابتدا نصب کنید:")
		fmt.Println("    powershell -NoProfile -ExecutionPolicy Bypass -File setup_browser.ps1")
		fatal(fmt.Errorf("browser/chrome.exe موجود نیست"))
	}

	fmt.Println("══════════════════════════════════════════")
	fmt.Println("  Manga Browser (Portable ungoogled-Chromium)")
	fmt.Println("  URL:", serverURL)
	fmt.Println("  Browser:", chrome)
	fmt.Println("  Profile:", filepath.Join(browserDir(exeDir), "profile"))
	fmt.Println("══════════════════════════════════════════")

	srv, logFile := ensureServer(exeDir)
	if logFile != nil {
		defer logFile.Close()
	}
	if !waitServer(30 * time.Second) {
		stopServer(srv)
		fatal(fmt.Errorf("سرور روی %s بالا نیامد", serverURL))
	}
	fmt.Println("[OK] سرور آنلاین است")

	cmd := exec.Command(chrome, buildArgs(exeDir, settings)...)
	cmd.Dir = filepath.Dir(chrome)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		stopServer(srv)
		fatal(err)
	}
	fmt.Println("[OK] مرورگر پرتابل اجرا شد")

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()

	select {
	case <-done:
		fmt.Println("[...] مرورگر بسته شد")
	case <-sig:
		fmt.Println("\n[...] توقف با درخواست کاربر")
		_ = cmd.Process.Kill()
	}
	stopServer(srv)
	fmt.Println("[OK] خداحافظ")
}

// ── helpers ─────────────────────────────────────────────────────────

func ensureServer(exeDir string) (*exec.Cmd, *os.File) {
	if ping() {
		return nil, nil // سرور از قبل بالاست؛ مال ما نیست، بعداً نمی‌کشیمش
	}
	logFile, err := os.Create(filepath.Join(exeDir, "server.log"))
	if err != nil {
		logFile = nil
	}
	binName := "mangaserver"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	bin := filepath.Join(exeDir, binName)
	var cmd *exec.Cmd
	if fileExists(bin) {
		cmd = exec.Command(bin)
	} else {
		cmd = exec.Command("go", "run", ".")
	}
	cmd.Dir = exeDir
	if logFile != nil {
		cmd.Stdout = logFile
		cmd.Stderr = logFile
	}
	if err := cmd.Start(); err != nil {
		fatal(fmt.Errorf("اجرای سرور: %w", err))
	}
	return cmd, logFile
}

func waitServer(timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ping() {
			return true
		}
		time.Sleep(250 * time.Millisecond)
	}
	return false
}

func ping() bool {
	c := &http.Client{Timeout: 400 * time.Millisecond}
	resp, err := c.Get(serverURL + "/api/config")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == 200
}

func stopServer(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "[ERROR]", err)
	os.Exit(1)
}