package main

import (
	"context"
	"flag"
	"log"
	"os"
	"time"

	"vpn-hub/internal/agent"
)

var defaultHubURL = "http://127.0.0.1:47880"
var defaultEnrollToken = ""
var defaultTLSPinSHA256 = ""

func main() {
	once := flag.Bool("once", false, "send one heartbeat and exit")
	interval := flag.Duration("interval", 30*time.Second, "heartbeat interval")
	flag.Parse()

	cfg, cfgPath, err := agent.LoadConfig(defaultHubURL, defaultEnrollToken, defaultTLSPinSHA256)
	if err != nil {
		log.Fatal(err)
	}
	client := agent.NewClient(cfg.TLSPinSHA256)
	ctx := context.Background()

	if cfg.DeviceID == "" || cfg.DeviceToken == "" {
		res, err := client.Enroll(ctx, cfg)
		if err != nil {
			log.Fatalf("enroll failed: %v", err)
		}
		cfg.DeviceID = res.DeviceID
		cfg.DeviceToken = res.DeviceToken
		cfg.InviteCode = ""
		if err := agent.SaveConfig(cfgPath, cfg); err != nil {
			log.Fatalf("save config: %v", err)
		}
		log.Printf("enrolled device %s, config saved to %s", cfg.DeviceID, cfgPath)
	}

	for {
		hb := agent.Collect(ctx, cfg.Profile)
		if err := client.Heartbeat(ctx, cfg, hb); err != nil {
			log.Printf("heartbeat failed: %v", err)
		} else {
			log.Printf("heartbeat sent: status=%s rx=%d tx=%d", hb.Status, hb.Traffic.RxBytes, hb.Traffic.TxBytes)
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
