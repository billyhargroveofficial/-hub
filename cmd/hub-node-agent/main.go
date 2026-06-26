package main

import (
	"context"
	"flag"
	"log"
	"os"
	"time"

	"vpn-hub/internal/nodeagent"
)

var defaultHubURL = "http://127.0.0.1:47880"
var defaultEnrollToken = ""
var defaultTLSPinSHA256 = ""

func main() {
	once := flag.Bool("once", false, "send one node heartbeat and exit")
	interval := flag.Duration("interval", 30*time.Second, "heartbeat interval")
	name := flag.String("name", "", "node display name")
	role := flag.String("role", "", "node role: relay, exit, mixed, server")
	region := flag.String("region", "", "node region label")
	provider := flag.String("provider", "", "node provider label")
	publicIP := flag.String("public-ip", "", "node public IP")
	watchPorts := flag.String("ports", "", "comma-separated port[:label] list")
	flag.Parse()

	cfg, cfgPath, err := nodeagent.LoadConfig(defaultHubURL, defaultEnrollToken, defaultTLSPinSHA256)
	if err != nil {
		log.Fatal(err)
	}
	if *name != "" {
		cfg.Name = *name
	}
	if *role != "" {
		cfg.Role = *role
	}
	if *region != "" {
		cfg.Region = *region
	}
	if *provider != "" {
		cfg.Provider = *provider
	}
	if *publicIP != "" {
		cfg.PublicIP = *publicIP
	}
	if *watchPorts != "" {
		cfg.WatchPorts = *watchPorts
	}

	client := nodeagent.NewClient(cfg.TLSPinSHA256)
	ctx := context.Background()

	if cfg.NodeID == "" || cfg.NodeToken == "" {
		res, err := client.Enroll(ctx, cfg)
		if err != nil {
			log.Fatalf("node enroll failed: %v", err)
		}
		cfg.NodeID = res.NodeID
		cfg.NodeToken = res.NodeToken
		if err := nodeagent.SaveConfig(cfgPath, cfg); err != nil {
			log.Fatalf("save config: %v", err)
		}
		log.Printf("enrolled node %s, config saved to %s", cfg.NodeID, cfgPath)
	}

	for {
		hb := nodeagent.Collect(ctx, cfg)
		if err := client.Heartbeat(ctx, cfg, hb); err != nil {
			log.Printf("node heartbeat failed: %v", err)
		} else {
			log.Printf("node heartbeat sent: status=%s services=%d listeners=%d peers=%d", hb.Status, len(hb.Services), len(hb.Listeners), len(hb.Peers))
		}
		if *once {
			return
		}
		select {
		case <-time.After(*interval):
		case <-ctx.Done():
			os.Exit(0)
		}
	}
}
