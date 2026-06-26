package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"vpn-hub/internal/hub"
)

func Collect(ctx context.Context, profile string) hub.HeartbeatRequest {
	core := DetectSingBox(ctx)
	status := "ok"
	lastErr := ""
	checks := []hub.HealthCheck{
		{Name: "sing-box installed", OK: core.Installed, Detail: core.BinaryPath},
		{Name: "sing-box running", OK: core.Running, Detail: core.ServiceStatus},
	}
	if !core.Installed || !core.Running {
		status = "degraded"
		lastErr = "sing-box is not installed or not running"
	}
	return hub.HeartbeatRequest{
		DeviceID:     "",
		AgentVersion: AgentVersion,
		CollectedAt:  time.Now().UTC(),
		Status:       status,
		LastError:    lastErr,
		Profile:      profile,
		Traffic:      Traffic(),
		Cores:        []hub.CoreStatus{core},
		Checks:       checks,
		ConfigHash:   ConfigHash(core.ConfigPaths),
	}
}

func DeviceInfo() hub.DeviceInfo {
	hostname, _ := os.Hostname()
	return hub.DeviceInfo{
		StableID:     StableID(),
		Name:         hostname,
		Hostname:     hostname,
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		Platform:     runtime.GOOS,
		AgentVersion: AgentVersion,
	}
}

func StableID() string {
	hostname, _ := os.Hostname()
	home, _ := os.UserHomeDir()
	raw := runtime.GOOS + "|" + hostname + "|" + home
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func DetectSingBox(ctx context.Context) hub.CoreStatus {
	paths := candidateSingBoxPaths()
	var bin string
	for _, p := range paths {
		if fileExists(p) {
			bin = p
			break
		}
	}
	if bin == "" {
		if p, err := exec.LookPath("sing-box"); err == nil {
			bin = p
		}
	}
	configs := existingPaths(candidateConfigPaths())
	notes := []string{}
	if runtime.GOOS == "windows" && !fileExists(filepath.Join(filepath.Dir(bin), "wintun.dll")) {
		notes = append(notes, "wintun.dll not found next to sing-box.exe")
	}
	version := ""
	if bin != "" {
		version = firstLine(run(ctx, 3*time.Second, bin, "version"))
	}
	running := processRunning(ctx, "sing-box")
	service := serviceStatus(ctx)
	if strings.Contains(strings.ToLower(service), "active") || strings.Contains(strings.ToLower(service), "running") {
		running = true
	}
	return hub.CoreStatus{
		Kind:          "sing-box",
		Installed:     bin != "",
		Running:       running,
		Version:       version,
		BinaryPath:    bin,
		ConfigPaths:   configs,
		ServiceStatus: service,
		Notes:         notes,
	}
}

func candidateSingBoxPaths() []string {
	switch runtime.GOOS {
	case "windows":
		return []string{
			`D:\sing-box\sing-box.exe`,
			`C:\sing-box\sing-box.exe`,
			`C:\Program Files\sing-box\sing-box.exe`,
		}
	case "darwin":
		home, _ := os.UserHomeDir()
		return []string{
			filepath.Join(home, "sing-box", "sing-box"),
			"/opt/homebrew/bin/sing-box",
			"/usr/local/bin/sing-box",
			"/usr/bin/sing-box",
		}
	default:
		return []string{"/usr/bin/sing-box", "/usr/local/bin/sing-box", "/opt/sing-box/sing-box"}
	}
}

func candidateConfigPaths() []string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		return []string{`D:\sing-box\config.json`, `C:\sing-box\config.json`}
	case "darwin":
		return []string{
			filepath.Join(home, "sing-box", "config.json"),
			"/usr/local/etc/sing-box/config.json",
			"/opt/homebrew/etc/sing-box/config.json",
		}
	default:
		return []string{"/etc/sing-box/config.json", filepath.Join(home, ".config", "sing-box", "config.json")}
	}
}

func Traffic() hub.TrafficSnapshot {
	switch runtime.GOOS {
	case "linux":
		rx, tx := linuxTraffic()
		return hub.TrafficSnapshot{RxBytes: rx, TxBytes: tx, Source: "sysfs interfaces"}
	case "darwin":
		rx, tx := commandTraffic("netstat", "-ibn")
		return hub.TrafficSnapshot{RxBytes: rx, TxBytes: tx, Source: "netstat interfaces"}
	case "windows":
		rx, tx := commandTraffic("powershell", "-NoProfile", "-Command", "Get-NetAdapterStatistics | ConvertTo-Csv -NoTypeInformation")
		return hub.TrafficSnapshot{RxBytes: rx, TxBytes: tx, Source: "Get-NetAdapterStatistics"}
	default:
		return hub.TrafficSnapshot{Source: "unsupported"}
	}
}

func linuxTraffic() (uint64, uint64) {
	var rx, tx uint64
	entries, _ := os.ReadDir("/sys/class/net")
	for _, entry := range entries {
		name := entry.Name()
		if name == "lo" {
			continue
		}
		rx += readUint(filepath.Join("/sys/class/net", name, "statistics/rx_bytes"))
		tx += readUint(filepath.Join("/sys/class/net", name, "statistics/tx_bytes"))
	}
	return rx, tx
}

func commandTraffic(name string, args ...string) (uint64, uint64) {
	out := run(context.Background(), 3*time.Second, name, args...)
	var rx, tx uint64
	for _, f := range strings.FieldsFunc(out, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '"'
	}) {
		if n := parseUint(f); n > 0 {
			if rx <= tx {
				rx += n
			} else {
				tx += n
			}
		}
	}
	return rx, tx
}

func ConfigHash(paths []string) string {
	h := sha256.New()
	wrote := false
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err == nil {
			h.Write(data)
			wrote = true
		}
	}
	if !wrote {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func serviceStatus(ctx context.Context) string {
	switch runtime.GOOS {
	case "linux":
		return strings.TrimSpace(run(ctx, 3*time.Second, "systemctl", "is-active", "sing-box"))
	case "darwin":
		out := run(ctx, 3*time.Second, "launchctl", "list")
		if strings.Contains(out, "sing-box") {
			return "launchd listed"
		}
	case "windows":
		return strings.TrimSpace(run(ctx, 3*time.Second, "sc", "query", "sing-box"))
	}
	return ""
}

func processRunning(ctx context.Context, name string) bool {
	switch runtime.GOOS {
	case "windows":
		return strings.Contains(strings.ToLower(run(ctx, 3*time.Second, "tasklist")), strings.ToLower(name))
	default:
		out := run(ctx, 3*time.Second, "pgrep", "-fl", name)
		return strings.Contains(out, name)
	}
}

func run(ctx context.Context, timeout time.Duration, name string, args ...string) string {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, name, args...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil && !errors.Is(err, exec.ErrNotFound) {
		return buf.String()
	}
	return buf.String()
}

func existingPaths(paths []string) []string {
	out := []string{}
	for _, p := range paths {
		if fileExists(p) {
			out = append(out, p)
		}
	}
	return out
}

func fileExists(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func readUint(path string) uint64 {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	return parseUint(strings.TrimSpace(string(data)))
}

func parseUint(s string) uint64 {
	var n uint64
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + uint64(r-'0')
	}
	return n
}

func LocalIPs() []string {
	ifaces, _ := net.Interfaces()
	var out []string
	for _, iface := range ifaces {
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			out = append(out, addr.String())
		}
	}
	return out
}
