package nodeagent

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

func (c *Client) Enroll(ctx context.Context, cfg Config) (hub.NodeEnrollResponse, error) {
	if cfg.EnrollToken == "" {
		return hub.NodeEnrollResponse{}, errors.New("missing node enrollment token")
	}
	req := hub.NodeEnrollRequest{
		EnrollToken: cfg.EnrollToken,
		Node:        NodeInfo(cfg),
	}
	var res hub.NodeEnrollResponse
	err := c.postJSON(ctx, cfg.HubURL+"/api/node/enroll", "", "", req, &res)
	return res, err
}

func (c *Client) Heartbeat(ctx context.Context, cfg Config, hb hub.NodeHeartbeatRequest) error {
	hb.NodeID = cfg.NodeID
	return c.postJSON(ctx, cfg.HubURL+"/api/node/heartbeat", cfg.NodeID, cfg.NodeToken, hb, nil)
}

func (c *Client) postJSON(ctx context.Context, url, nodeID, token string, req any, dst any) error {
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
		httpReq.Header.Set("X-Node-ID", nodeID)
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
