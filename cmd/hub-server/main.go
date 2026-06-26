package main

import (
	"log"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"vpn-hub/internal/hub"
)

func main() {
	listen := env("HUB_LISTEN", "127.0.0.1:47880")
	dataDir := env("HUB_DATA_DIR", "./data")
	webDir := env("HUB_WEB_DIR", "./web/dist")
	downloadDir := env("HUB_DOWNLOAD_DIR", filepath.Join(dataDir, "downloads"))
	adminToken := os.Getenv("HUB_ADMIN_TOKEN")
	if adminToken == "" && os.Getenv("HUB_DEV") == "1" {
		adminToken = "dev-admin"
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		log.Fatal(err)
	}
	store, err := hub.OpenStore(filepath.Join(dataDir, "hub.sqlite"))
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()

	server, err := hub.NewServer(store, hub.ServerConfig{
		AdminToken:         adminToken,
		EnrollToken:        os.Getenv("HUB_ENROLL_TOKEN"),
		WebDir:             webDir,
		DownloadDir:        downloadDir,
		Logger:             slog.Default(),
		AllowedRemoteAddrs: os.Getenv("HUB_ALLOWED_REMOTE_ADDRS"),
	})
	if err != nil {
		log.Fatal(err)
	}

	cert := os.Getenv("HUB_TLS_CERT")
	key := os.Getenv("HUB_TLS_KEY")
	slog.Info("starting hub", "listen", listen, "data_dir", dataDir, "web_dir", webDir, "download_dir", downloadDir, "tls", cert != "" && key != "")
	if cert != "" && key != "" {
		log.Fatal(http.ListenAndServeTLS(listen, cert, key, server.Routes()))
	}
	log.Fatal(http.ListenAndServe(listen, server.Routes()))
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
