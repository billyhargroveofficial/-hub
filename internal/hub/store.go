package hub

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

func OpenStore(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000; PRAGMA foreign_keys=ON;`); err != nil {
		return nil, err
	}
	s := &Store{db: db}
	return s, s.migrate()
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS devices (
			id TEXT PRIMARY KEY,
			token_hash TEXT NOT NULL,
			stable_id TEXT,
			name TEXT,
			hostname TEXT,
			os TEXT,
			arch TEXT,
			platform TEXT,
			agent_version TEXT,
			profile TEXT,
			config_version TEXT,
			status TEXT NOT NULL DEFAULT 'new',
			last_error TEXT NOT NULL DEFAULT '',
			last_ip TEXT NOT NULL DEFAULT '',
			rx_bytes INTEGER NOT NULL DEFAULT 0,
			tx_bytes INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			last_seen_at TEXT
		);`,
		`CREATE INDEX IF NOT EXISTS idx_devices_last_seen ON devices(last_seen_at);`,
		`CREATE TABLE IF NOT EXISTS nodes (
			id TEXT PRIMARY KEY,
			token_hash TEXT NOT NULL,
			stable_id TEXT,
			name TEXT,
			hostname TEXT,
			public_ip TEXT,
			role TEXT,
			region TEXT,
			provider TEXT,
			os TEXT,
			arch TEXT,
			agent_version TEXT,
			status TEXT NOT NULL DEFAULT 'new',
			last_error TEXT NOT NULL DEFAULT '',
			last_ip TEXT NOT NULL DEFAULT '',
			rx_bytes INTEGER NOT NULL DEFAULT 0,
			tx_bytes INTEGER NOT NULL DEFAULT 0,
			active_services INTEGER NOT NULL DEFAULT 0,
			listener_count INTEGER NOT NULL DEFAULT 0,
			established INTEGER NOT NULL DEFAULT 0,
			peer_count INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			last_seen_at TEXT
		);`,
		`CREATE INDEX IF NOT EXISTS idx_nodes_last_seen ON nodes(last_seen_at);`,
		`CREATE TABLE IF NOT EXISTS heartbeats (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			device_id TEXT NOT NULL,
			ts TEXT NOT NULL,
			status TEXT NOT NULL,
			rx_bytes INTEGER NOT NULL,
			tx_bytes INTEGER NOT NULL,
			payload_json TEXT NOT NULL,
			remote_ip TEXT NOT NULL DEFAULT '',
			FOREIGN KEY(device_id) REFERENCES devices(id) ON DELETE CASCADE
		);`,
		`CREATE INDEX IF NOT EXISTS idx_heartbeats_device_ts ON heartbeats(device_id, ts);`,
		`CREATE TABLE IF NOT EXISTS node_heartbeats (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			node_id TEXT NOT NULL,
			ts TEXT NOT NULL,
			status TEXT NOT NULL,
			rx_bytes INTEGER NOT NULL,
			tx_bytes INTEGER NOT NULL,
			active_services INTEGER NOT NULL,
			listener_count INTEGER NOT NULL,
			established INTEGER NOT NULL,
			peer_count INTEGER NOT NULL,
			payload_json TEXT NOT NULL,
			remote_ip TEXT NOT NULL DEFAULT '',
			FOREIGN KEY(node_id) REFERENCES nodes(id) ON DELETE CASCADE
		);`,
		`CREATE INDEX IF NOT EXISTS idx_node_heartbeats_node_ts ON node_heartbeats(node_id, ts);`,
		`CREATE TABLE IF NOT EXISTS config_bundles (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			platform TEXT NOT NULL,
			profile TEXT NOT NULL,
			version TEXT NOT NULL,
			sha256 TEXT NOT NULL,
			body TEXT NOT NULL,
			active INTEGER NOT NULL DEFAULT 1,
			created_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS events (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			ts TEXT NOT NULL,
			device_id TEXT,
			kind TEXT NOT NULL,
			message TEXT NOT NULL,
			payload TEXT NOT NULL DEFAULT '',
			remote_ip TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE IF NOT EXISTS enrollment_invites (
			id TEXT PRIMARY KEY,
			code_hash TEXT NOT NULL UNIQUE,
			label TEXT NOT NULL DEFAULT '',
			profile TEXT NOT NULL DEFAULT 'default',
			platform TEXT NOT NULL DEFAULT '',
			uses INTEGER NOT NULL DEFAULT 0,
			max_uses INTEGER NOT NULL DEFAULT 1,
			created_at TEXT NOT NULL,
			expires_at TEXT,
			last_used_at TEXT,
			revoked_at TEXT
		);`,
		`CREATE INDEX IF NOT EXISTS idx_enrollment_invites_code ON enrollment_invites(code_hash);`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) CreateInvite(ctx context.Context, id, code string, req CreateInviteRequest) (InviteRecord, error) {
	now := time.Now().UTC()
	maxUses := req.MaxUses
	if maxUses <= 0 {
		maxUses = 1
	}
	profile := req.Profile
	if profile == "" {
		profile = "default"
	}
	var expires *time.Time
	if req.ExpiresIn > 0 {
		t := now.Add(time.Duration(req.ExpiresIn) * time.Minute)
		expires = &t
	}
	var expiresValue any
	if expires != nil {
		expiresValue = expires.UTC().Format(time.RFC3339Nano)
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO enrollment_invites (
			id, code_hash, label, profile, platform, max_uses, created_at, expires_at
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, id, TokenHash(code), req.Label, profile, req.Platform, maxUses, now.Format(time.RFC3339Nano), expiresValue)
	if err != nil {
		return InviteRecord{}, err
	}
	return InviteRecord{
			ID:        id,
			Label:     req.Label,
			Profile:   profile,
			Platform:  req.Platform,
			Uses:      0,
			MaxUses:   maxUses,
			CreatedAt: now,
			ExpiresAt: expires,
		}, s.AddEvent(ctx, EventRecord{
			TS:      now,
			Kind:    "invite.created",
			Message: fmt.Sprintf("invite %s created", id),
		})
}

func (s *Store) ClaimInvite(ctx context.Context, code string) (InviteRecord, bool, error) {
	now := time.Now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return InviteRecord{}, false, err
	}
	defer tx.Rollback()

	var inv InviteRecord
	var created, expires, lastUsed, revoked sql.NullString
	err = tx.QueryRowContext(ctx, `
		SELECT id, label, profile, platform, uses, max_uses, created_at, expires_at, last_used_at, revoked_at
		FROM enrollment_invites
		WHERE code_hash = ?
	`, TokenHash(code)).Scan(&inv.ID, &inv.Label, &inv.Profile, &inv.Platform, &inv.Uses, &inv.MaxUses, &created, &expires, &lastUsed, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return InviteRecord{}, false, nil
	}
	if err != nil {
		return InviteRecord{}, false, err
	}
	inv.CreatedAt = parseTime(created.String)
	if expires.Valid && expires.String != "" {
		t := parseTime(expires.String)
		inv.ExpiresAt = &t
	}
	if lastUsed.Valid && lastUsed.String != "" {
		t := parseTime(lastUsed.String)
		inv.LastUsedAt = &t
	}
	if revoked.Valid && revoked.String != "" {
		t := parseTime(revoked.String)
		inv.RevokedAt = &t
	}
	if inv.RevokedAt != nil || (inv.ExpiresAt != nil && now.After(*inv.ExpiresAt)) || inv.Uses >= inv.MaxUses {
		return inv, false, nil
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE enrollment_invites
		SET uses = uses + 1, last_used_at = ?
		WHERE id = ?
	`, now.Format(time.RFC3339Nano), inv.ID); err != nil {
		return InviteRecord{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return InviteRecord{}, false, err
	}
	inv.Uses++
	inv.LastUsedAt = &now
	return inv, true, nil
}

func (s *Store) ListInvites(ctx context.Context) ([]InviteRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, label, profile, platform, uses, max_uses, created_at, expires_at, last_used_at, revoked_at
		FROM enrollment_invites
		ORDER BY created_at DESC
		LIMIT 100
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []InviteRecord{}
	for rows.Next() {
		var inv InviteRecord
		var created, expires, lastUsed, revoked sql.NullString
		if err := rows.Scan(&inv.ID, &inv.Label, &inv.Profile, &inv.Platform, &inv.Uses, &inv.MaxUses, &created, &expires, &lastUsed, &revoked); err != nil {
			return nil, err
		}
		inv.CreatedAt = parseTime(created.String)
		if expires.Valid && expires.String != "" {
			t := parseTime(expires.String)
			inv.ExpiresAt = &t
		}
		if lastUsed.Valid && lastUsed.String != "" {
			t := parseTime(lastUsed.String)
			inv.LastUsedAt = &t
		}
		if revoked.Valid && revoked.String != "" {
			t := parseTime(revoked.String)
			inv.RevokedAt = &t
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

func TokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Store) UpsertDevice(ctx context.Context, id, token string, info DeviceInfo, remoteIP string) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO devices (
			id, token_hash, stable_id, name, hostname, os, arch, platform,
			agent_version, status, last_ip, created_at
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'enrolled', ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			token_hash=excluded.token_hash,
			name=excluded.name,
			hostname=excluded.hostname,
			os=excluded.os,
			arch=excluded.arch,
			platform=excluded.platform,
			agent_version=excluded.agent_version,
			last_ip=excluded.last_ip
	`, id, TokenHash(token), info.StableID, info.Name, info.Hostname, info.OS, info.Arch, info.Platform, info.AgentVersion, remoteIP, now)
	if err != nil {
		return err
	}
	return s.AddEvent(ctx, EventRecord{
		TS:       time.Now().UTC(),
		DeviceID: id,
		Kind:     "device.enrolled",
		Message:  fmt.Sprintf("%s enrolled", info.Hostname),
		RemoteIP: remoteIP,
	})
}

func (s *Store) UpsertNode(ctx context.Context, id, token string, info NodeInfo, remoteIP string) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO nodes (
			id, token_hash, stable_id, name, hostname, public_ip, role, region,
			provider, os, arch, agent_version, status, last_ip, created_at
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'enrolled', ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			token_hash=excluded.token_hash,
			name=excluded.name,
			hostname=excluded.hostname,
			public_ip=excluded.public_ip,
			role=excluded.role,
			region=excluded.region,
			provider=excluded.provider,
			os=excluded.os,
			arch=excluded.arch,
			agent_version=excluded.agent_version,
			last_ip=excluded.last_ip
	`, id, TokenHash(token), info.StableID, info.Name, info.Hostname, info.PublicIP, info.Role, info.Region, info.Provider, info.OS, info.Arch, info.AgentVersion, remoteIP, now)
	if err != nil {
		return err
	}
	return s.AddEvent(ctx, EventRecord{
		TS:       time.Now().UTC(),
		Kind:     "node.enrolled",
		Message:  fmt.Sprintf("%s enrolled", info.Name),
		RemoteIP: remoteIP,
	})
}

func (s *Store) VerifyDeviceToken(ctx context.Context, id, token string) (bool, error) {
	var got string
	err := s.db.QueryRowContext(ctx, `SELECT token_hash FROM devices WHERE id = ?`, id).Scan(&got)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return got == TokenHash(token), nil
}

func (s *Store) VerifyNodeToken(ctx context.Context, id, token string) (bool, error) {
	var got string
	err := s.db.QueryRowContext(ctx, `SELECT token_hash FROM nodes WHERE id = ?`, id).Scan(&got)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return got == TokenHash(token), nil
}

func (s *Store) InsertHeartbeat(ctx context.Context, hb HeartbeatRequest, remoteIP string) error {
	payload, err := json.Marshal(hb)
	if err != nil {
		return err
	}
	ts := hb.CollectedAt
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO heartbeats (device_id, ts, status, rx_bytes, tx_bytes, payload_json, remote_ip)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, hb.DeviceID, ts.UTC().Format(time.RFC3339Nano), hb.Status, hb.Traffic.RxBytes, hb.Traffic.TxBytes, string(payload), remoteIP); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE devices SET
			agent_version = ?,
			profile = ?,
			config_version = ?,
			status = ?,
			last_error = ?,
			last_ip = ?,
			rx_bytes = ?,
			tx_bytes = ?,
			last_seen_at = ?
		WHERE id = ?
	`, hb.AgentVersion, hb.Profile, hb.ConfigVersion, hb.Status, hb.LastError, remoteIP, hb.Traffic.RxBytes, hb.Traffic.TxBytes, ts.UTC().Format(time.RFC3339Nano), hb.DeviceID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) InsertNodeHeartbeat(ctx context.Context, hb NodeHeartbeatRequest, remoteIP string) error {
	payload, err := json.Marshal(hb)
	if err != nil {
		return err
	}
	ts := hb.CollectedAt
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	activeServices := 0
	for _, service := range hb.Services {
		if service.Active {
			activeServices++
		}
	}
	established := 0
	for _, port := range hb.PortStats {
		established += port.Established
	}
	listenerCount := len(hb.Listeners)
	peerCount := len(hb.Peers)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO node_heartbeats (
			node_id, ts, status, rx_bytes, tx_bytes, active_services,
			listener_count, established, peer_count, payload_json, remote_ip
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, hb.NodeID, ts.UTC().Format(time.RFC3339Nano), hb.Status, hb.Traffic.RxBytes, hb.Traffic.TxBytes, activeServices, listenerCount, established, peerCount, string(payload), remoteIP); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE nodes SET
			agent_version = ?,
			status = ?,
			last_error = ?,
			last_ip = ?,
			rx_bytes = ?,
			tx_bytes = ?,
			active_services = ?,
			listener_count = ?,
			established = ?,
			peer_count = ?,
			last_seen_at = ?
		WHERE id = ?
	`, hb.AgentVersion, hb.Status, hb.LastError, remoteIP, hb.Traffic.RxBytes, hb.Traffic.TxBytes, activeServices, listenerCount, established, peerCount, ts.UTC().Format(time.RFC3339Nano), hb.NodeID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListDevices(ctx context.Context) ([]DeviceRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, hostname, os, arch, platform, agent_version, profile,
		       config_version, status, last_error, last_ip, created_at, last_seen_at,
		       rx_bytes, tx_bytes
		FROM devices
		ORDER BY COALESCE(last_seen_at, created_at) DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []DeviceRecord{}
	for rows.Next() {
		var d DeviceRecord
		var created, last sql.NullString
		if err := rows.Scan(&d.ID, &d.Name, &d.Hostname, &d.OS, &d.Arch, &d.Platform, &d.AgentVersion, &d.Profile, &d.ConfigVersion, &d.Status, &d.LastError, &d.LastIP, &created, &last, &d.RxBytes, &d.TxBytes); err != nil {
			return nil, err
		}
		d.CreatedAt = parseTime(created.String)
		if last.Valid && last.String != "" {
			t := parseTime(last.String)
			d.LastSeenAt = &t
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) ListNodes(ctx context.Context) ([]NodeRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, hostname, public_ip, role, region, provider, os, arch,
		       agent_version, status, last_error, last_ip, created_at, last_seen_at,
		       rx_bytes, tx_bytes, active_services, listener_count, established, peer_count
		FROM nodes
		ORDER BY COALESCE(last_seen_at, created_at) DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []NodeRecord{}
	for rows.Next() {
		var n NodeRecord
		var created, last sql.NullString
		if err := rows.Scan(&n.ID, &n.Name, &n.Hostname, &n.PublicIP, &n.Role, &n.Region, &n.Provider, &n.OS, &n.Arch, &n.AgentVersion, &n.Status, &n.LastError, &n.LastIP, &created, &last, &n.RxBytes, &n.TxBytes, &n.ActiveServices, &n.ListenerCount, &n.Established, &n.PeerCount); err != nil {
			return nil, err
		}
		n.CreatedAt = parseTime(created.String)
		if last.Valid && last.String != "" {
			t := parseTime(last.String)
			n.LastSeenAt = &t
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) Stats(ctx context.Context) (Stats, error) {
	devices, err := s.ListDevices(ctx)
	if err != nil {
		return Stats{}, err
	}
	nodes, err := s.ListNodes(ctx)
	if err != nil {
		return Stats{}, err
	}
	stats := Stats{
		DeviceCount:   len(devices),
		NodeCount:     len(nodes),
		ByPlatform:    map[string]int{},
		ByStatus:      map[string]int{},
		LastUpdatedAt: time.Now().UTC(),
	}
	now := time.Now().UTC()
	for _, d := range devices {
		stats.ByPlatform[d.Platform]++
		stats.ByStatus[d.Status]++
		if d.Status != "ok" {
			stats.Unhealthy++
		}
		if d.LastSeenAt != nil && now.Sub(*d.LastSeenAt) <= 90*time.Second {
			stats.OnlineCount++
		}
		stats.RxBytes += d.RxBytes
		stats.TxBytes += d.TxBytes
	}
	for _, n := range nodes {
		stats.ByPlatform["node:"+n.Role]++
		stats.ByStatus["node:"+n.Status]++
		if n.Status != "ok" {
			stats.Unhealthy++
		}
		if n.LastSeenAt != nil && now.Sub(*n.LastSeenAt) <= 90*time.Second {
			stats.OnlineNodes++
		}
		stats.RxBytes += n.RxBytes
		stats.TxBytes += n.TxBytes
	}
	return stats, nil
}

func (s *Store) AddEvent(ctx context.Context, e EventRecord) error {
	if e.TS.IsZero() {
		e.TS = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO events (ts, device_id, kind, message, payload, remote_ip)
		VALUES (?, ?, ?, ?, ?, ?)
	`, e.TS.UTC().Format(time.RFC3339Nano), e.DeviceID, e.Kind, e.Message, e.Payload, e.RemoteIP)
	return err
}

func (s *Store) ListEvents(ctx context.Context, limit int) ([]EventRecord, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, ts, COALESCE(device_id, ''), kind, message, payload, remote_ip
		FROM events
		ORDER BY id DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []EventRecord{}
	for rows.Next() {
		var e EventRecord
		var ts string
		if err := rows.Scan(&e.ID, &ts, &e.DeviceID, &e.Kind, &e.Message, &e.Payload, &e.RemoteIP); err != nil {
			return nil, err
		}
		e.TS = parseTime(ts)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) ActiveConfig(ctx context.Context, platform, profile string) (string, string, string, error) {
	var version, hash, body string
	err := s.db.QueryRowContext(ctx, `
		SELECT version, sha256, body
		FROM config_bundles
		WHERE active = 1 AND platform IN (?, 'all') AND profile IN (?, 'default')
		ORDER BY platform = ? DESC, profile = ? DESC, id DESC
		LIMIT 1
	`, platform, profile, platform, profile).Scan(&version, &hash, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", "", nil
	}
	return version, hash, body, err
}

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}
