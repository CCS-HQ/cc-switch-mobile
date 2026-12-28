package client

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"ccswitch-mobile/internal/model"
)

// ErrUnauthorized is returned when the desktop revoked or rejected the Bearer token.
var ErrUnauthorized = errors.New("unauthorized: device pairing revoked or invalid")

// Client communicates with a cc-switch desktop LAN companion server.
// It deliberately bypasses system/environment HTTP proxies so LAN requests
// never get hijacked by a VPN or proxy tool.
type Client struct {
	http    *http.Client
	sse     *http.Client
	base    string
	token   string
	closeFn func() error
}

// New returns a client targeting host (e.g. "192.168.1.42:15722").
func New(host, token string) *Client {
	dialer := &net.Dialer{
		Timeout:   4 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	transport := &http.Transport{
		Proxy:           nil, // Never route LAN companion calls through system proxy.
		DialContext:     dialer.DialContext,
		MaxIdleConns:    8,
		IdleConnTimeout: 60 * time.Second,
	}
	return NewWithTransport(normalizeBaseURL(host), token, transport, nil)
}

// NewWithDialer returns a client that routes requests through a custom DialContext
// (e.g., embedded Tailscale `tsnet.Server.Dial`).
func NewWithDialer(host, token string, dialContext func(ctx context.Context, network, addr string) (net.Conn, error)) *Client {
	transport := &http.Transport{
		Proxy:           nil,
		DialContext:     dialContext,
		MaxIdleConns:    8,
		IdleConnTimeout: 60 * time.Second,
	}
	return NewWithTransport(normalizeBaseURL(host), token, transport, func() error {
		transport.CloseIdleConnections()
		return nil
	})
}

// NewWithTransport returns a client bound to an already-constructed transport
// (e.g., bidirectional QUIC streams over a punched UDP socket).
func NewWithTransport(baseURL, token string, transport *http.Transport, closeFn func() error) *Client {
	sseTransport := transport.Clone()
	sseTransport.ResponseHeaderTimeout = 15 * time.Second
	// Requests are bound to the selected desktop, including POST bodies.
	noRedirect := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{
		http: &http.Client{
			Transport:     transport,
			CheckRedirect: noRedirect,
		},
		sse: &http.Client{
			Transport:     sseTransport,
			CheckRedirect: noRedirect,
		},
		base:    strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		token:   token,
		closeFn: closeFn,
	}
}

func normalizeBaseURL(host string) string {
	base := strings.TrimRight(strings.TrimSpace(host), "/")
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}
	return base
}

// Close releases any underlying overlay transport (e.g., QUIC link).
func (c *Client) Close() error {
	if c == nil || c.closeFn == nil {
		return nil
	}
	return c.closeFn()
}

func (c *Client) Ping(ctx context.Context) (model.PingResponse, int64, error) {
	start := time.Now()
	var out model.PingResponse
	if err := c.doJSON(ctx, http.MethodGet, "/api/v1/ping", nil, false, &out); err != nil {
		return out, 0, err
	}
	lat := time.Since(start).Milliseconds()
	if lat < 1 {
		lat = 1
	}
	return out, lat, nil
}

func (c *Client) Pair(ctx context.Context, req model.PairRequest) (model.PairResponse, error) {
	var out model.PairResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/pair", req, false, &out)
	return out, err
}

func (c *Client) GetInfo(ctx context.Context) (model.InfoResponse, int64, error) {
	start := time.Now()
	var out model.InfoResponse
	if err := c.doJSON(ctx, http.MethodGet, "/api/v1/info", nil, true, &out); err != nil {
		return out, 0, err
	}
	lat := time.Since(start).Milliseconds()
	if lat < 1 {
		lat = 1
	}
	return out, lat, nil
}

func (c *Client) GetAuthOverview(ctx context.Context) (model.AuthOverview, error) {
	var out model.AuthOverview
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/auth/overview", nil, true, &out)
	return out, err
}

// GetAccountAvatar fetches an account avatar image from the desktop LAN companion
// proxy endpoint without accepting or sending arbitrary external URLs.
func (c *Client) GetAccountAvatar(ctx context.Context, target, accountID string) ([]byte, error) {
	target = strings.TrimSpace(target)
	accountID = strings.TrimSpace(accountID)
	if target == "" || accountID == "" {
		return nil, errors.New("avatar target and accountId are required")
	}
	q := url.Values{
		"target":    {target},
		"accountId": {accountID},
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/api/v1/auth/avatar?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "image/png, image/jpeg, image/webp, image/gif, image/*")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, ErrUnauthorized
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		text := strings.TrimSpace(string(msg))
		if text == "" {
			text = http.StatusText(resp.StatusCode)
		}
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, text)
	}
	const maxAvatarBytes = 2 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAvatarBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errors.New("empty avatar response")
	}
	if len(data) > maxAvatarBytes {
		return nil, errors.New("avatar response exceeds 2 MiB")
	}
	return data, nil
}

func (c *Client) RefreshAuth(ctx context.Context, target, accountID string) (model.AuthOverview, error) {
	body := map[string]any{}
	if target != "" {
		body["target"] = target
	}
	if accountID != "" {
		body["accountId"] = accountID
	}
	var out model.AuthOverview
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/auth/refresh", body, true, &out)
	return out, err
}

func (c *Client) GetUsageOverview(ctx context.Context, startDate, endDate int64, appType string) (model.UsageOverview, error) {
	q := url.Values{}
	if startDate > 0 {
		q.Set("startDate", strconv.FormatInt(startDate, 10))
	}
	if endDate > 0 {
		q.Set("endDate", strconv.FormatInt(endDate, 10))
	}
	if appType != "" && appType != "all" {
		q.Set("appType", appType)
	}
	path := "/api/v1/usage/overview"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var out model.UsageOverview
	err := c.doJSON(ctx, http.MethodGet, path, nil, true, &out)
	return out, err
}

// SubscribeEvents streams SSE `event: update` notifications until ctx is cancelled.
func (c *Client) SubscribeEvents(ctx context.Context, onEvent func(model.PushEvent)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/api/v1/events", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.sse.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("SSE returned HTTP %d", resp.StatusCode)
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 8192), 64*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" {
			continue
		}
		var evt model.PushEvent
		if json.Unmarshal([]byte(payload), &evt) == nil && evt.Kind != "" {
			onEvent(evt)
		}
	}
	return scanner.Err()
}

func (c *Client) doJSON(ctx context.Context, method, path string, body any, auth bool, out any) error {
	timeout := 15 * time.Second
	if path == "/api/v1/auth/refresh" {
		timeout = 45 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth && c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if auth && resp.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		text := strings.TrimSpace(string(msg))
		if text == "" {
			text = http.StatusText(resp.StatusCode)
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, text)
	}
	if out == nil {
		return nil
	}
	const maxResponse = 8 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return err
	}
	if len(data) > maxResponse {
		return errors.New("desktop response exceeds 8 MiB")
	}
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return errors.New("empty desktop response")
	}
	return json.Unmarshal(data, out)
}
