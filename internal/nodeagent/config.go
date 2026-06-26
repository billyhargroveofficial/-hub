package nodeagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	HubURL       string `json:"hub_url"`
	EnrollToken  string `json:"enroll_token,omitempty"`
	NodeID       string `json:"node_id,omitempty"`
	NodeToken    string `json:"node_token,omitempty"`
	Name         string `json:"name,omitempty"`
	Role         string `json:"role,omitempty"`
	Region       string `json:"region,omitempty"`
	Provider     string `json:"provider,omitempty"`
	PublicIP     string `json:"public_ip,omitempty"`
	WatchPorts   string `json:"watch_ports,omitempty"`
	TLSPinSHA256 string `json:"tls_pin_sha256,omitempty"`
}

func LoadConfig(defaultHubURL, defaultEnrollToken, defaultTLSPinSHA256 string) (Config, string, error) {
	path := first(os.Getenv("VPN_HUB_NODE_CONFIG"), "/etc/vpn-hub/node-agent.json")
	cfg := Config{
		HubURL:       first(os.Getenv("VPN_HUB_URL"), defaultHubURL, "http://127.0.0.1:47880"),
		EnrollToken:  first(os.Getenv("VPN_HUB_NODE_ENROLL_TOKEN"), os.Getenv("VPN_HUB_ENROLL_TOKEN"), defaultEnrollToken),
		Name:         os.Getenv("VPN_HUB_NODE_NAME"),
		Role:         first(os.Getenv("VPN_HUB_NODE_ROLE"), "server"),
		Region:       os.Getenv("VPN_HUB_NODE_REGION"),
		Provider:     os.Getenv("VPN_HUB_NODE_PROVIDER"),
		PublicIP:     os.Getenv("VPN_HUB_NODE_PUBLIC_IP"),
		WatchPorts:   os.Getenv("VPN_HUB_NODE_WATCH_PORTS"),
		TLSPinSHA256: first(os.Getenv("VPN_HUB_TLS_PIN_SHA256"), defaultTLSPinSHA256),
	}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &cfg)
	}
	if v := os.Getenv("VPN_HUB_URL"); v != "" {
		cfg.HubURL = v
	}
	if v := first(os.Getenv("VPN_HUB_NODE_ENROLL_TOKEN"), os.Getenv("VPN_HUB_ENROLL_TOKEN")); v != "" {
		cfg.EnrollToken = v
	}
	if v := os.Getenv("VPN_HUB_NODE_NAME"); v != "" {
		cfg.Name = v
	}
	if v := os.Getenv("VPN_HUB_NODE_ROLE"); v != "" {
		cfg.Role = v
	}
	if v := os.Getenv("VPN_HUB_NODE_REGION"); v != "" {
		cfg.Region = v
	}
	if v := os.Getenv("VPN_HUB_NODE_PROVIDER"); v != "" {
		cfg.Provider = v
	}
	if v := os.Getenv("VPN_HUB_NODE_PUBLIC_IP"); v != "" {
		cfg.PublicIP = v
	}
	if v := os.Getenv("VPN_HUB_NODE_WATCH_PORTS"); v != "" {
		cfg.WatchPorts = v
	}
	if v := os.Getenv("VPN_HUB_TLS_PIN_SHA256"); v != "" {
		cfg.TLSPinSHA256 = v
	}
	return cfg, path, nil
}

func SaveConfig(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func ParseWatchPorts(raw string) map[int]string {
	out := map[int]string{}
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts := strings.SplitN(item, ":", 2)
		port := parseInt(parts[0])
		if port <= 0 {
			continue
		}
		label := ""
		if len(parts) == 2 {
			label = strings.TrimSpace(parts[1])
		}
		out[port] = label
	}
	return out
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
