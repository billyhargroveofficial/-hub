package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"vpn-hub/internal/hub"
	"vpn-hub/internal/securehttp"
)

const AgentVersion = "0.1.0"

type Client struct {
	http *http.Client
}

func NewClient(pinSHA256 string) *Client {
	return &Client{http: securehttp.Client(pinSHA256, 15*time.Second)}
}

func (c *Client) Enroll(ctx context.Context, cfg Config) (hub.EnrollResponse, error) {
	if cfg.InviteCode != "" {
		req := hub.InviteClaimRequest{
			InviteCode: cfg.InviteCode,
			Device:     DeviceInfo(),
		}
		var res hub.EnrollResponse
		err := c.postJSON(ctx, cfg.HubURL+"/api/enroll/claim", "", "", req, &res)
		return res, err
	}
	if cfg.EnrollToken == "" {
		return hub.EnrollResponse{}, errors.New("missing invite code or enrollment token")
	}
	req := hub.EnrollRequest{
		EnrollToken: cfg.EnrollToken,
		Device:      DeviceInfo(),
	}
	var res hub.EnrollResponse
	err := c.postJSON(ctx, cfg.HubURL+"/api/enroll", "", "", req, &res)
	return res, err
}

func (c *Client) Heartbeat(ctx context.Context, cfg Config, hb hub.HeartbeatRequest) error {
	hb.DeviceID = cfg.DeviceID
	return c.postJSON(ctx, cfg.HubURL+"/api/device/heartbeat", cfg.DeviceID, cfg.DeviceToken, hb, nil)
}

func (c *Client) postJSON(ctx context.Context, url, deviceID, token string, req any, dst any) error {
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/"), bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+token)
		httpReq.Header.Set("X-Device-ID", deviceID)
	}
	res, err := c.http.Do(httpReq)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("hub returned %s", res.Status)
	}
	if dst != nil {
		return json.NewDecoder(res.Body).Decode(dst)
	}
	return nil
}
