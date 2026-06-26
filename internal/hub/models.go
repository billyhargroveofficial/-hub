package hub

import "time"

type DeviceInfo struct {
	StableID     string            `json:"stable_id"`
	Name         string            `json:"name"`
	Hostname     string            `json:"hostname"`
	OS           string            `json:"os"`
	Arch         string            `json:"arch"`
	Platform     string            `json:"platform"`
	AgentVersion string            `json:"agent_version"`
	Labels       map[string]string `json:"labels,omitempty"`
}

type EnrollRequest struct {
	EnrollToken string     `json:"enroll_token"`
	Device      DeviceInfo `json:"device"`
}

type InviteClaimRequest struct {
	InviteCode string     `json:"invite_code"`
	Device     DeviceInfo `json:"device"`
}

type EnrollResponse struct {
	DeviceID    string `json:"device_id"`
	DeviceToken string `json:"device_token"`
	ConfigHash  string `json:"config_hash,omitempty"`
}

type NodeInfo struct {
	StableID     string            `json:"stable_id"`
	Name         string            `json:"name"`
	Hostname     string            `json:"hostname"`
	PublicIP     string            `json:"public_ip,omitempty"`
	Role         string            `json:"role"`
	Region       string            `json:"region,omitempty"`
	Provider     string            `json:"provider,omitempty"`
	OS           string            `json:"os"`
	Arch         string            `json:"arch"`
	AgentVersion string            `json:"agent_version"`
	Labels       map[string]string `json:"labels,omitempty"`
}

type NodeEnrollRequest struct {
	EnrollToken string   `json:"enroll_token"`
	Node        NodeInfo `json:"node"`
}

type NodeEnrollResponse struct {
	NodeID    string `json:"node_id"`
	NodeToken string `json:"node_token"`
}

type HeartbeatRequest struct {
	DeviceID      string          `json:"device_id"`
	AgentVersion  string          `json:"agent_version"`
	CollectedAt   time.Time       `json:"collected_at"`
	Status        string          `json:"status"`
	LastError     string          `json:"last_error,omitempty"`
	ConfigVersion string          `json:"config_version,omitempty"`
	ConfigHash    string          `json:"config_hash,omitempty"`
	Profile       string          `json:"profile,omitempty"`
	Traffic       TrafficSnapshot `json:"traffic"`
	Cores         []CoreStatus    `json:"cores"`
	Checks        []HealthCheck   `json:"checks"`
}

type TrafficSnapshot struct {
	RxBytes uint64 `json:"rx_bytes"`
	TxBytes uint64 `json:"tx_bytes"`
	Source  string `json:"source"`
}

type CoreStatus struct {
	Kind          string   `json:"kind"`
	Installed     bool     `json:"installed"`
	Running       bool     `json:"running"`
	Version       string   `json:"version,omitempty"`
	BinaryPath    string   `json:"binary_path,omitempty"`
	ConfigPaths   []string `json:"config_paths,omitempty"`
	ServiceStatus string   `json:"service_status,omitempty"`
	Notes         []string `json:"notes,omitempty"`
}

type HealthCheck struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Detail  string `json:"detail,omitempty"`
	Latency int64  `json:"latency_ms,omitempty"`
}

type NodeHeartbeatRequest struct {
	NodeID       string          `json:"node_id"`
	AgentVersion string          `json:"agent_version"`
	CollectedAt  time.Time       `json:"collected_at"`
	Status       string          `json:"status"`
	LastError    string          `json:"last_error,omitempty"`
	Traffic      TrafficSnapshot `json:"traffic"`
	Load         LoadSnapshot    `json:"load"`
	Services     []ServiceStatus `json:"services"`
	Listeners    []Listener      `json:"listeners"`
	PortStats    []PortStat      `json:"port_stats"`
	Peers        []PeerStat      `json:"peers"`
	Checks       []HealthCheck   `json:"checks"`
}

type LoadSnapshot struct {
	UptimeSeconds uint64  `json:"uptime_seconds,omitempty"`
	Load1         float64 `json:"load1,omitempty"`
	Load5         float64 `json:"load5,omitempty"`
	Load15        float64 `json:"load15,omitempty"`
	MemTotalBytes uint64  `json:"mem_total_bytes,omitempty"`
	MemFreeBytes  uint64  `json:"mem_free_bytes,omitempty"`
}

type ServiceStatus struct {
	Name    string `json:"name"`
	Active  bool   `json:"active"`
	Enabled string `json:"enabled,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

type Listener struct {
	Protocol string `json:"protocol"`
	Address  string `json:"address"`
	Port     int    `json:"port"`
	Process  string `json:"process,omitempty"`
}

type PortStat struct {
	Port        int    `json:"port"`
	Protocol    string `json:"protocol"`
	Established int    `json:"established"`
	Listening   bool   `json:"listening"`
	Label       string `json:"label,omitempty"`
}

type PeerStat struct {
	Kind                string `json:"kind"`
	Interface           string `json:"interface"`
	PeerHash            string `json:"peer_hash"`
	Endpoint            string `json:"endpoint,omitempty"`
	LatestHandshakeUnix int64  `json:"latest_handshake_unix,omitempty"`
	RxBytes             uint64 `json:"rx_bytes,omitempty"`
	TxBytes             uint64 `json:"tx_bytes,omitempty"`
}

type DeviceRecord struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Hostname      string     `json:"hostname"`
	OS            string     `json:"os"`
	Arch          string     `json:"arch"`
	Platform      string     `json:"platform"`
	AgentVersion  string     `json:"agent_version"`
	Profile       string     `json:"profile"`
	ConfigVersion string     `json:"config_version"`
	Status        string     `json:"status"`
	LastError     string     `json:"last_error"`
	LastIP        string     `json:"last_ip"`
	CreatedAt     time.Time  `json:"created_at"`
	LastSeenAt    *time.Time `json:"last_seen_at,omitempty"`
	RxBytes       uint64     `json:"rx_bytes"`
	TxBytes       uint64     `json:"tx_bytes"`
}

type NodeRecord struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Hostname       string     `json:"hostname"`
	PublicIP       string     `json:"public_ip"`
	Role           string     `json:"role"`
	Region         string     `json:"region"`
	Provider       string     `json:"provider"`
	OS             string     `json:"os"`
	Arch           string     `json:"arch"`
	AgentVersion   string     `json:"agent_version"`
	Status         string     `json:"status"`
	LastError      string     `json:"last_error"`
	LastIP         string     `json:"last_ip"`
	CreatedAt      time.Time  `json:"created_at"`
	LastSeenAt     *time.Time `json:"last_seen_at,omitempty"`
	RxBytes        uint64     `json:"rx_bytes"`
	TxBytes        uint64     `json:"tx_bytes"`
	ActiveServices int        `json:"active_services"`
	ListenerCount  int        `json:"listener_count"`
	Established    int        `json:"established"`
	PeerCount      int        `json:"peer_count"`
}

type Stats struct {
	DeviceCount   int            `json:"device_count"`
	OnlineCount   int            `json:"online_count"`
	NodeCount     int            `json:"node_count"`
	OnlineNodes   int            `json:"online_nodes"`
	Unhealthy     int            `json:"unhealthy"`
	RxBytes       uint64         `json:"rx_bytes"`
	TxBytes       uint64         `json:"tx_bytes"`
	ByPlatform    map[string]int `json:"by_platform"`
	ByStatus      map[string]int `json:"by_status"`
	LastUpdatedAt time.Time      `json:"last_updated_at"`
}

type CreateInviteRequest struct {
	Label     string `json:"label"`
	Profile   string `json:"profile"`
	Platform  string `json:"platform"`
	MaxUses   int    `json:"max_uses"`
	ExpiresIn int    `json:"expires_in_minutes"`
}

type CreateInviteResponse struct {
	Invite InviteRecord `json:"invite"`
	Code   string       `json:"code"`
}

type InviteRecord struct {
	ID         string     `json:"id"`
	Label      string     `json:"label"`
	Profile    string     `json:"profile"`
	Platform   string     `json:"platform"`
	Uses       int        `json:"uses"`
	MaxUses    int        `json:"max_uses"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
}

type DownloadManifest struct {
	Channel     string          `json:"channel"`
	GeneratedAt time.Time       `json:"generated_at"`
	Assets      []DownloadAsset `json:"assets"`
}

type DownloadAsset struct {
	Name     string    `json:"name"`
	URL      string    `json:"url"`
	Platform string    `json:"platform"`
	Arch     string    `json:"arch"`
	Kind     string    `json:"kind"`
	Size     int64     `json:"size"`
	SHA256   string    `json:"sha256"`
	Modified time.Time `json:"modified_at"`
}

type EventRecord struct {
	ID       int64     `json:"id"`
	TS       time.Time `json:"ts"`
	DeviceID string    `json:"device_id,omitempty"`
	Kind     string    `json:"kind"`
	Message  string    `json:"message"`
	Payload  string    `json:"payload,omitempty"`
	RemoteIP string    `json:"remote_ip,omitempty"`
}
