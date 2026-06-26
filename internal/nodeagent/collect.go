package nodeagent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"vpn-hub/internal/hub"
)

func NodeInfo(cfg Config) hub.NodeInfo {
	hostname, _ := os.Hostname()
	name := cfg.Name
	if name == "" {
		name = hostname
	}
	return hub.NodeInfo{
		StableID:     StableID(cfg),
		Name:         name,
		Hostname:     hostname,
		PublicIP:     cfg.PublicIP,
		Role:         first(cfg.Role, "server"),
		Region:       cfg.Region,
		Provider:     cfg.Provider,
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		AgentVersion: AgentVersion,
	}
}

func StableID(cfg Config) string {
	hostname, _ := os.Hostname()
	raw := runtime.GOOS + "|" + hostname + "|" + cfg.PublicIP + "|" + cfg.Role
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func Collect(ctx context.Context, cfg Config) hub.NodeHeartbeatRequest {
	watchPorts := ParseWatchPorts(cfg.WatchPorts)
	listeners := Listeners(ctx)
	if len(watchPorts) == 0 {
		for _, l := range listeners {
			watchPorts[l.Port] = ""
		}
	}
	services := Services(ctx)
	peers := Peers(ctx)
	checks := Checks(services, listeners, watchPorts)
	status := "ok"
	lastErr := ""
	for _, check := range checks {
		if !check.OK {
			status = "degraded"
			lastErr = check.Name + ": " + check.Detail
			break
		}
	}
	return hub.NodeHeartbeatRequest{
		AgentVersion: AgentVersion,
		CollectedAt:  time.Now().UTC(),
		Status:       status,
		LastError:    lastErr,
		Traffic:      Traffic(),
		Load:         Load(),
		Services:     services,
		Listeners:    listeners,
		PortStats:    PortStats(ctx, watchPorts, listeners),
		Peers:        peers,
		Checks:       checks,
	}
}

func Services(ctx context.Context) []hub.ServiceStatus {
	names := []string{"xray", "sing-box", "hysteria-server", "awg-quick@awg0", "wg-quick@wg0", "docker"}
	out := make([]hub.ServiceStatus, 0, len(names)+1)
	for _, name := range names {
		active := strings.TrimSpace(run(ctx, 3*time.Second, "systemctl", "is-active", name))
		enabled := strings.TrimSpace(run(ctx, 3*time.Second, "systemctl", "is-enabled", name))
		out = append(out, hub.ServiceStatus{
			Name:    name,
			Active:  active == "active",
			Enabled: enabled,
			Detail:  active,
		})
	}
	if docker := strings.TrimSpace(run(ctx, 3*time.Second, "docker", "ps", "--filter", "name=mtproto", "--format", "{{.Names}}:{{.Status}}")); docker != "" {
		out = append(out, hub.ServiceStatus{Name: "docker:mtproto", Active: true, Detail: docker})
	}
	return out
}

func Listeners(ctx context.Context) []hub.Listener {
	out := []hub.Listener{}
	for _, line := range strings.Split(run(ctx, 3*time.Second, "ss", "-H", "-tunlp"), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		proto := fields[0]
		local := fields[4]
		port := endpointPort(local)
		if port <= 0 {
			continue
		}
		process := ""
		if len(fields) > 6 {
			process = strings.Join(fields[6:], " ")
		}
		out = append(out, hub.Listener{
			Protocol: proto,
			Address:  endpointAddress(local),
			Port:     port,
			Process:  process,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Port == out[j].Port {
			return out[i].Protocol < out[j].Protocol
		}
		return out[i].Port < out[j].Port
	})
	return out
}

func PortStats(ctx context.Context, watch map[int]string, listeners []hub.Listener) []hub.PortStat {
	listening := map[int]map[string]bool{}
	for _, listener := range listeners {
		if listening[listener.Port] == nil {
			listening[listener.Port] = map[string]bool{}
		}
		listening[listener.Port][listener.Protocol] = true
	}
	established := EstablishedByPort(ctx, watch)
	ports := make([]int, 0, len(watch))
	for port := range watch {
		ports = append(ports, port)
	}
	sort.Ints(ports)
	out := make([]hub.PortStat, 0, len(ports))
	for _, port := range ports {
		proto := "tcp"
		if listening[port]["udp"] {
			proto = "udp"
		}
		if listening[port]["tcp"] {
			proto = "tcp"
		}
		out = append(out, hub.PortStat{
			Port:        port,
			Protocol:    proto,
			Established: established[port],
			Listening:   len(listening[port]) > 0,
			Label:       watch[port],
		})
	}
	return out
}

func EstablishedByPort(ctx context.Context, watch map[int]string) map[int]int {
	out := map[int]int{}
	for _, line := range strings.Split(run(ctx, 3*time.Second, "ss", "-H", "-tan", "state", "established"), "\n") {
		fields := strings.Fields(line)
		for _, field := range fields {
			port := endpointPort(field)
			if _, ok := watch[port]; ok {
				out[port]++
				break
			}
		}
	}
	return out
}

func Peers(ctx context.Context) []hub.PeerStat {
	out := []hub.PeerStat{}
	out = append(out, parsePeerDump("amneziawg", "awg0", run(ctx, 3*time.Second, "awg", "show", "awg0", "dump"))...)
	out = append(out, parsePeerDump("wireguard", "wg0", run(ctx, 3*time.Second, "wg", "show", "wg0", "dump"))...)
	return out
}

func Checks(services []hub.ServiceStatus, listeners []hub.Listener, watch map[int]string) []hub.HealthCheck {
	checks := []hub.HealthCheck{}
	for _, service := range services {
		if service.Name == "docker" || strings.HasPrefix(service.Name, "docker:") {
			continue
		}
		// Some servers intentionally do not run every supported VPN service.
		if service.Active {
			checks = append(checks, hub.HealthCheck{Name: "service " + service.Name, OK: true, Detail: service.Detail})
		}
	}
	if len(checks) == 0 {
		checks = append(checks, hub.HealthCheck{Name: "vpn services", OK: false, Detail: "no known active VPN services"})
	}
	listening := map[int]bool{}
	for _, listener := range listeners {
		listening[listener.Port] = true
	}
	for port, label := range watch {
		name := "port " + strconv.Itoa(port)
		if label != "" {
			name += " " + label
		}
		checks = append(checks, hub.HealthCheck{Name: name, OK: listening[port], Detail: "listening=" + strconv.FormatBool(listening[port])})
	}
	return checks
}

func Traffic() hub.TrafficSnapshot {
	if runtime.GOOS != "linux" {
		return hub.TrafficSnapshot{Source: runtime.GOOS + " unsupported"}
	}
	var rx, tx uint64
	entries, _ := os.ReadDir("/sys/class/net")
	for _, entry := range entries {
		name := entry.Name()
		if name == "lo" {
			continue
		}
		rx += readUint("/sys/class/net/" + name + "/statistics/rx_bytes")
		tx += readUint("/sys/class/net/" + name + "/statistics/tx_bytes")
	}
	return hub.TrafficSnapshot{RxBytes: rx, TxBytes: tx, Source: "sysfs interfaces"}
}

func Load() hub.LoadSnapshot {
	var load hub.LoadSnapshot
	if data, err := os.ReadFile("/proc/uptime"); err == nil {
		fields := strings.Fields(string(data))
		if len(fields) > 0 {
			load.UptimeSeconds = uint64(parseFloat(fields[0]))
		}
	}
	if data, err := os.ReadFile("/proc/loadavg"); err == nil {
		fields := strings.Fields(string(data))
		if len(fields) >= 3 {
			load.Load1 = parseFloat(fields[0])
			load.Load5 = parseFloat(fields[1])
			load.Load15 = parseFloat(fields[2])
		}
	}
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			value := parseUint(fields[1]) * 1024
			switch strings.TrimSuffix(fields[0], ":") {
			case "MemTotal":
				load.MemTotalBytes = value
			case "MemAvailable":
				load.MemFreeBytes = value
			}
		}
	}
	return load
}

func parsePeerDump(kind, iface, dump string) []hub.PeerStat {
	lines := strings.Split(strings.TrimSpace(dump), "\n")
	if len(lines) <= 1 {
		return nil
	}
	out := []hub.PeerStat{}
	for _, line := range lines[1:] {
		fields := strings.Split(line, "\t")
		if len(fields) < 8 {
			continue
		}
		out = append(out, hub.PeerStat{
			Kind:                kind,
			Interface:           iface,
			PeerHash:            shortHash(fields[0]),
			Endpoint:            fields[2],
			LatestHandshakeUnix: int64(parseUint(fields[4])),
			RxBytes:             parseUint(fields[5]),
			TxBytes:             parseUint(fields[6]),
		})
	}
	return out
}

func endpointPort(endpoint string) int {
	endpoint = strings.Trim(endpoint, "[]")
	if strings.Count(endpoint, ":") > 1 {
		idx := strings.LastIndex(endpoint, ":")
		return parseInt(endpoint[idx+1:])
	}
	idx := strings.LastIndex(endpoint, ":")
	if idx < 0 {
		return 0
	}
	return parseInt(endpoint[idx+1:])
}

func endpointAddress(endpoint string) string {
	idx := strings.LastIndex(endpoint, ":")
	if idx < 0 {
		return endpoint
	}
	return strings.Trim(endpoint[:idx], "[]")
}

func shortHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])[:16]
}

func readUint(path string) uint64 {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	return parseUint(strings.TrimSpace(string(data)))
}

func parseUint(s string) uint64 {
	n, _ := strconv.ParseUint(cleanNumeric(s), 10, 64)
	return n
}

func parseInt(s string) int {
	n, _ := strconv.Atoi(cleanNumeric(s))
	return n
}

func parseFloat(s string) float64 {
	n, _ := strconv.ParseFloat(cleanNumericFloat(s), 64)
	return n
}

func cleanNumeric(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func cleanNumericFloat(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= '0' && r <= '9') || r == '.' {
			b.WriteRune(r)
		}
	}
	return b.String()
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
