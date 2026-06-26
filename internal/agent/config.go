package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
)

type Config struct {
	HubURL       string `json:"hub_url"`
	EnrollToken  string `json:"enroll_token,omitempty"`
	InviteCode   string `json:"invite_code,omitempty"`
	DeviceID     string `json:"device_id,omitempty"`
	DeviceToken  string `json:"device_token,omitempty"`
	Profile      string `json:"profile,omitempty"`
	TLSPinSHA256 string `json:"tls_pin_sha256,omitempty"`
}

func LoadConfig(defaultHubURL, defaultEnrollToken, defaultTLSPinSHA256 string) (Config, string, error) {
	path, err := ConfigPath()
	if err != nil {
		return Config{}, "", err
	}
	cfg := Config{
		HubURL:       first(os.Getenv("VPN_HUB_URL"), defaultHubURL),
		EnrollToken:  first(os.Getenv("VPN_HUB_ENROLL_TOKEN"), defaultEnrollToken),
		InviteCode:   os.Getenv("VPN_HUB_INVITE_CODE"),
		Profile:      first(os.Getenv("VPN_HUB_PROFILE"), "default"),
		TLSPinSHA256: first(os.Getenv("VPN_HUB_TLS_PIN_SHA256"), defaultTLSPinSHA256),
	}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &cfg)
	}
	if v := os.Getenv("VPN_HUB_URL"); v != "" {
		cfg.HubURL = v
	}
	if v := os.Getenv("VPN_HUB_ENROLL_TOKEN"); v != "" {
		cfg.EnrollToken = v
	}
	if v := os.Getenv("VPN_HUB_INVITE_CODE"); v != "" {
		cfg.InviteCode = v
	}
	if v := os.Getenv("VPN_HUB_PROFILE"); v != "" {
		cfg.Profile = v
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

func ConfigPath() (string, error) {
	if path := os.Getenv("VPN_HUB_AGENT_CONFIG"); path != "" {
		return path, nil
	}
	switch runtime.GOOS {
	case "windows":
		base := os.Getenv("ProgramData")
		if base == "" {
			base = `C:\ProgramData`
		}
		return filepath.Join(base, "VPNHub", "agent.json"), nil
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Application Support", "VPNHub", "agent.json"), nil
	default:
		if os.Geteuid() == 0 {
			return "/etc/vpn-hub/agent.json", nil
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".config", "vpn-hub", "agent.json"), nil
	}
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
