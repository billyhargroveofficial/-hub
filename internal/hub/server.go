package hub

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Server struct {
	store        *Store
	adminToken   string
	enrollToken  string
	webDir       string
	downloadDir  string
	log          *slog.Logger
	sse          *SSEBroker
	allowRemotes []netip.Prefix
}

type ServerConfig struct {
	AdminToken         string
	EnrollToken        string
	WebDir             string
	DownloadDir        string
	Logger             *slog.Logger
	AllowedRemoteAddrs string
}

func NewServer(store *Store, cfg ServerConfig) (*Server, error) {
	if cfg.AdminToken == "" {
		return nil, errors.New("HUB_ADMIN_TOKEN is required")
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	allowRemotes, err := parseAllowedRemoteAddrs(cfg.AllowedRemoteAddrs)
	if err != nil {
		return nil, err
	}
	return &Server{
		store:        store,
		adminToken:   cfg.AdminToken,
		enrollToken:  cfg.EnrollToken,
		webDir:       cfg.WebDir,
		downloadDir:  cfg.DownloadDir,
		log:          cfg.Logger,
		sse:          NewSSEBroker(),
		allowRemotes: allowRemotes,
	}, nil
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/enroll", s.handleEnroll)
	mux.HandleFunc("POST /api/enroll/claim", s.handleInviteClaim)
	mux.HandleFunc("POST /api/device/heartbeat", s.withDevice(s.handleHeartbeat))
	mux.HandleFunc("GET /api/device/config", s.withDevice(s.handleDeviceConfig))
	mux.HandleFunc("POST /api/node/enroll", s.handleNodeEnroll)
	mux.HandleFunc("POST /api/node/heartbeat", s.withNode(s.handleNodeHeartbeat))
	mux.HandleFunc("GET /api/public/downloads/manifest", s.handleDownloadManifest)
	mux.HandleFunc("GET /api/admin/stats", s.withAdmin(s.handleStats))
	mux.HandleFunc("GET /api/admin/devices", s.withAdmin(s.handleDevices))
	mux.HandleFunc("GET /api/admin/nodes", s.withAdmin(s.handleNodes))
	mux.HandleFunc("GET /api/admin/invites", s.withAdmin(s.handleInvites))
	mux.HandleFunc("POST /api/admin/invites", s.withAdmin(s.handleCreateInvite))
	mux.HandleFunc("GET /api/admin/events", s.withAdmin(s.handleEvents))
	mux.HandleFunc("GET /api/admin/live", s.withAdmin(s.handleLive))
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	if s.downloadDir != "" {
		mux.Handle("GET /downloads/", http.StripPrefix("/downloads/", http.FileServer(http.Dir(s.downloadDir))))
	}
	mux.Handle("/", s.staticHandler())
	return withAllowedRemotes(s.allowRemotes, withSecurityHeaders(withRequestLog(s.log, mux)))
}

func (s *Server) handleEnroll(w http.ResponseWriter, r *http.Request) {
	var req EnrollRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if s.enrollToken == "" || req.EnrollToken != s.enrollToken {
		writeError(w, http.StatusUnauthorized, errors.New("invalid enrollment token"))
		return
	}
	deviceID := "dev_" + randomHex(12)
	deviceToken := "dt_" + randomHex(32)
	if req.Device.StableID != "" {
		deviceID = "dev_" + TokenHash(req.Device.StableID)[:20]
	}
	if err := s.store.UpsertDevice(r.Context(), deviceID, deviceToken, req.Device, remoteIP(r)); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.sse.Publish("device.enrolled", map[string]any{"device_id": deviceID, "hostname": req.Device.Hostname})
	writeJSON(w, http.StatusOK, EnrollResponse{DeviceID: deviceID, DeviceToken: deviceToken})
}

func (s *Server) handleInviteClaim(w http.ResponseWriter, r *http.Request) {
	var req InviteClaimRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(req.InviteCode) == "" {
		writeError(w, http.StatusBadRequest, errors.New("invite code required"))
		return
	}
	invite, ok, err := s.store.ClaimInvite(r.Context(), req.InviteCode)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if !ok {
		writeError(w, http.StatusUnauthorized, errors.New("invalid or expired invite"))
		return
	}
	deviceID := "dev_" + randomHex(12)
	deviceToken := "dt_" + randomHex(32)
	if req.Device.StableID != "" {
		deviceID = "dev_" + TokenHash(req.Device.StableID)[:20]
	}
	if req.Device.Platform == "" {
		req.Device.Platform = invite.Platform
	}
	if err := s.store.UpsertDevice(r.Context(), deviceID, deviceToken, req.Device, remoteIP(r)); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.sse.Publish("device.enrolled", map[string]any{"device_id": deviceID, "hostname": req.Device.Hostname, "invite_id": invite.ID})
	writeJSON(w, http.StatusOK, EnrollResponse{DeviceID: deviceID, DeviceToken: deviceToken})
}

func (s *Server) handleHeartbeat(w http.ResponseWriter, r *http.Request, deviceID string) {
	var hb HeartbeatRequest
	if err := readJSON(r, &hb); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if hb.DeviceID == "" {
		hb.DeviceID = deviceID
	}
	if hb.DeviceID != deviceID {
		writeError(w, http.StatusForbidden, errors.New("device token/id mismatch"))
		return
	}
	if hb.CollectedAt.IsZero() {
		hb.CollectedAt = time.Now().UTC()
	}
	if hb.Status == "" {
		hb.Status = "unknown"
	}
	if err := s.store.InsertHeartbeat(r.Context(), hb, remoteIP(r)); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.sse.Publish("heartbeat", hb)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleNodeEnroll(w http.ResponseWriter, r *http.Request) {
	var req NodeEnrollRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if s.enrollToken == "" || req.EnrollToken != s.enrollToken {
		writeError(w, http.StatusUnauthorized, errors.New("invalid enrollment token"))
		return
	}
	nodeID := "node_" + randomHex(12)
	nodeToken := "nt_" + randomHex(32)
	if req.Node.StableID != "" {
		nodeID = "node_" + TokenHash(req.Node.StableID)[:20]
	}
	if err := s.store.UpsertNode(r.Context(), nodeID, nodeToken, req.Node, remoteIP(r)); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.sse.Publish("node.enrolled", map[string]any{"node_id": nodeID, "hostname": req.Node.Hostname, "role": req.Node.Role})
	writeJSON(w, http.StatusOK, NodeEnrollResponse{NodeID: nodeID, NodeToken: nodeToken})
}

func (s *Server) handleNodeHeartbeat(w http.ResponseWriter, r *http.Request, nodeID string) {
	var hb NodeHeartbeatRequest
	if err := readJSON(r, &hb); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if hb.NodeID == "" {
		hb.NodeID = nodeID
	}
	if hb.NodeID != nodeID {
		writeError(w, http.StatusForbidden, errors.New("node token/id mismatch"))
		return
	}
	if hb.CollectedAt.IsZero() {
		hb.CollectedAt = time.Now().UTC()
	}
	if hb.Status == "" {
		hb.Status = "unknown"
	}
	if err := s.store.InsertNodeHeartbeat(r.Context(), hb, remoteIP(r)); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.sse.Publish("node.heartbeat", hb)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDeviceConfig(w http.ResponseWriter, r *http.Request, _ string) {
	platform := strings.TrimSpace(r.URL.Query().Get("platform"))
	profile := strings.TrimSpace(r.URL.Query().Get("profile"))
	if platform == "" {
		platform = "all"
	}
	if profile == "" {
		profile = "default"
	}
	version, hash, body, err := s.store.ActiveConfig(r.Context(), platform, profile)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if body == "" {
		writeJSON(w, http.StatusOK, map[string]any{"version": "", "sha256": "", "body": nil})
		return
	}
	var decoded any
	if err := json.Unmarshal([]byte(body), &decoded); err != nil {
		decoded = body
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": version, "sha256": hash, "body": decoded})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.store.Stats(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	devices, err := s.store.ListDevices(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, devices)
}

func (s *Server) handleNodes(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.store.ListNodes(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, nodes)
}

func (s *Server) handleInvites(w http.ResponseWriter, r *http.Request) {
	invites, err := s.store.ListInvites(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, invites)
}

func (s *Server) handleCreateInvite(w http.ResponseWriter, r *http.Request) {
	var req CreateInviteRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	id := "inv_" + randomHex(8)
	code := "vh_" + randomHex(18)
	invite, err := s.store.CreateInvite(r.Context(), id, code, req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.sse.Publish("invite.created", map[string]any{"invite_id": id, "label": invite.Label, "profile": invite.Profile})
	writeJSON(w, http.StatusCreated, CreateInviteResponse{Invite: invite, Code: code})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	events, err := s.store.ListEvents(r.Context(), 100)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, events)
}

func (s *Server) handleDownloadManifest(w http.ResponseWriter, r *http.Request) {
	manifest, err := s.downloadManifest(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, manifest)
}

func (s *Server) handleLive(w http.ResponseWriter, r *http.Request) {
	s.sse.ServeHTTP(w, r)
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

func (s *Server) withAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" {
			token = r.URL.Query().Get("token")
		}
		if token != s.adminToken {
			writeError(w, http.StatusUnauthorized, errors.New("admin token required"))
			return
		}
		next(w, r)
	}
}

func (s *Server) withDevice(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		deviceID := r.Header.Get("X-Device-ID")
		token := bearerToken(r)
		if deviceID == "" || token == "" {
			writeError(w, http.StatusUnauthorized, errors.New("device token required"))
			return
		}
		ok, err := s.store.VerifyDeviceToken(r.Context(), deviceID, token)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		if !ok {
			writeError(w, http.StatusUnauthorized, errors.New("invalid device token"))
			return
		}
		next(w, r, deviceID)
	}
}

func (s *Server) withNode(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		nodeID := r.Header.Get("X-Node-ID")
		token := bearerToken(r)
		if nodeID == "" || token == "" {
			writeError(w, http.StatusUnauthorized, errors.New("node token required"))
			return
		}
		ok, err := s.store.VerifyNodeToken(r.Context(), nodeID, token)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		if !ok {
			writeError(w, http.StatusUnauthorized, errors.New("invalid node token"))
			return
		}
		next(w, r, nodeID)
	}
}

func (s *Server) staticHandler() http.Handler {
	if s.webDir == "" {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, map[string]string{"service": "vpn-hub"})
		})
	}
	fs := http.FileServer(http.Dir(s.webDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := filepath.Join(s.webDir, filepath.Clean(r.URL.Path))
		if _, err := os.Stat(path); err == nil {
			fs.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(s.webDir, "index.html"))
	})
}

func (s *Server) downloadManifest(_ context.Context) (DownloadManifest, error) {
	manifest := DownloadManifest{
		Channel:     "stable",
		GeneratedAt: time.Now().UTC(),
		Assets:      []DownloadAsset{},
	}
	if s.downloadDir == "" {
		return manifest, nil
	}
	entries, err := os.ReadDir(s.downloadDir)
	if errors.Is(err, os.ErrNotExist) {
		return manifest, nil
	}
	if err != nil {
		return DownloadManifest{}, err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") || name == "manifest.json" {
			continue
		}
		path := filepath.Join(s.downloadDir, name)
		info, err := entry.Info()
		if err != nil {
			return DownloadManifest{}, err
		}
		sha, err := fileSHA256(path)
		if err != nil {
			return DownloadManifest{}, err
		}
		manifest.Assets = append(manifest.Assets, DownloadAsset{
			Name:     name,
			URL:      "/downloads/" + name,
			Platform: assetPlatform(name),
			Arch:     assetArch(name),
			Kind:     assetKind(name),
			Size:     info.Size(),
			SHA256:   sha,
			Modified: info.ModTime().UTC(),
		})
	}
	sort.Slice(manifest.Assets, func(i, j int) bool {
		return manifest.Assets[i].Name < manifest.Assets[j].Name
	})
	return manifest, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func assetPlatform(name string) string {
	switch {
	case strings.Contains(name, "darwin"):
		return "macOS"
	case strings.Contains(name, "windows") || strings.HasSuffix(name, ".exe") || strings.HasSuffix(name, ".msi"):
		return "Windows"
	case strings.Contains(name, "linux") || strings.HasSuffix(name, ".deb") || strings.HasSuffix(name, ".rpm"):
		return "Linux"
	default:
		return "generic"
	}
}

func assetArch(name string) string {
	switch {
	case strings.Contains(name, "arm64") || strings.Contains(name, "aarch64"):
		return "arm64"
	case strings.Contains(name, "amd64") || strings.Contains(name, "x86_64"):
		return "amd64"
	default:
		return ""
	}
}

func assetKind(name string) string {
	switch {
	case strings.Contains(name, "node-agent"):
		return "node-agent"
	case strings.Contains(name, "agent"):
		return "desktop-agent"
	case strings.Contains(name, "installer") || strings.HasSuffix(name, ".pkg") || strings.HasSuffix(name, ".msi"):
		return "installer"
	default:
		return "artifact"
	}
}

func readJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return ""
	}
	return strings.TrimSpace(h[7:])
}

func remoteIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func directRemoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func parseAllowedRemoteAddrs(raw string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if strings.Contains(item, "/") {
			prefix, err := netip.ParsePrefix(item)
			if err != nil {
				return nil, fmt.Errorf("parse allowed remote %q: %w", item, err)
			}
			out = append(out, prefix)
			continue
		}
		addr, err := netip.ParseAddr(item)
		if err != nil {
			return nil, fmt.Errorf("parse allowed remote %q: %w", item, err)
		}
		out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return out, nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func withAllowedRemotes(prefixes []netip.Prefix, next http.Handler) http.Handler {
	if len(prefixes) == 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isPublicPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		addr, err := netip.ParseAddr(directRemoteIP(r))
		if err == nil {
			if addr.IsLoopback() {
				next.ServeHTTP(w, r)
				return
			}
			for _, prefix := range prefixes {
				if prefix.Contains(addr) {
					next.ServeHTTP(w, r)
					return
				}
			}
		}
		writeError(w, http.StatusForbidden, errors.New("remote address is not allowed"))
	})
}

func isPublicPath(path string) bool {
	return path == "/healthz" ||
		path == "/api/public/downloads/manifest" ||
		strings.HasPrefix(path, "/downloads/") ||
		strings.HasPrefix(path, "/s/")
}

func withRequestLog(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Debug("request", "method", r.Method, "path", r.URL.Path, "duration_ms", time.Since(start).Milliseconds(), "remote", remoteIP(r))
	})
}

type SSEBroker struct {
	mu      sync.Mutex
	clients map[chan []byte]struct{}
}

func NewSSEBroker() *SSEBroker {
	return &SSEBroker{clients: map[chan []byte]struct{}{}}
}

func (b *SSEBroker) Publish(event string, payload any) {
	body, _ := json.Marshal(map[string]any{"event": event, "payload": payload, "ts": time.Now().UTC()})
	msg := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", event, body))
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.clients {
		select {
		case ch <- msg:
		default:
		}
	}
}

func (b *SSEBroker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, errors.New("streaming unsupported"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := make(chan []byte, 32)
	b.mu.Lock()
	b.clients[ch] = struct{}{}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.clients, ch)
		b.mu.Unlock()
		close(ch)
	}()

	_, _ = w.Write([]byte(": connected\n\n"))
	flusher.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-ch:
			_, _ = w.Write(msg)
			flusher.Flush()
		case <-time.After(25 * time.Second):
			_, _ = w.Write([]byte(": ping\n\n"))
			flusher.Flush()
		}
	}
}
