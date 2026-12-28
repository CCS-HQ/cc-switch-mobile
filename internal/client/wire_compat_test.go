package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"ccswitch-mobile/internal/model"
)

// TestRustWireCompatibility verifies exact camelCase JSON payloads emitted by
// cc-switch's src-tauri/src/lan_companion/* deserialize cleanly into Go models.
func TestRustWireCompatibility(t *testing.T) {
	t.Run("PingResponse", func(t *testing.T) {
		raw := `{"deviceId":"u1","deviceName":"DESKTOP-JASON","platform":"windows","appVersion":"4.0.63","httpPort":15722,"pairingOpen":true}`
		var out model.PingResponse
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			t.Fatal(err)
		}
		if out.DeviceID != "u1" || out.HTTPPort != 15722 || !out.PairingOpen {
			t.Fatalf("unexpected ping: %+v", out)
		}
	})

	t.Run("PairResponse", func(t *testing.T) {
		raw := `{"token":"deadbeef","deviceId":"u1","deviceName":"DESKTOP-JASON","platform":"windows","appVersion":"4.0.63"}`
		var out model.PairResponse
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			t.Fatal(err)
		}
		if out.Token != "deadbeef" || out.DeviceID != "u1" {
			t.Fatalf("unexpected pair: %+v", out)
		}
	})

	t.Run("InfoResponse", func(t *testing.T) {
		raw := `{"deviceId":"u1","deviceName":"DESKTOP-JASON","platform":"windows","appVersion":"4.0.63","serverTime":1766848000000,"quotaDisplay":"left","showQuotaPace":true}`
		var out model.InfoResponse
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			t.Fatal(err)
		}
		if out.QuotaDisplay != "left" || !out.ShowQuotaPace || out.ServerTime != 1766848000000 {
			t.Fatalf("unexpected info: %+v", out)
		}
	})

	t.Run("AuthOverview", func(t *testing.T) {
		raw := `{
			"generatedAt": 1766848000000,
			"quotaDisplay": "left",
			"showQuotaPace": true,
			"manualOnly": false,
			"refreshing": false,
			"sections": [{
				"target": "claude_official",
				"name": "Claude",
				"icon": "claude",
				"accounts": [{
					"id": "acc-1",
					"login": "jason@example.com",
					"badge": "Max 20x",
					"domain": "claude.ai",
					"isDefault": true,
					"requiresReauth": false,
					"queriedAt": 1766847950000,
					"quotaStatus": "ok",
					"extras": ["Extra 12.40 / 50.00 USD"],
					"rows": [{
						"key": "five_hour",
						"label": "5h",
						"usedPercent": 36.0,
						"leftPercent": 64.0,
						"resetsAt": "2026-12-28T02:00:00Z",
						"windowSeconds": 18000,
						"warn": false,
						"exhausted": false
					}]
				}, {
					"id": "gh-42",
					"login": "octocat",
					"avatarUrl": "https://avatars.githubusercontent.com/u/42?v=4",
					"domain": "github.com",
					"isDefault": true,
					"requiresReauth": false,
					"quotaStatus": "idle",
					"rows": []
				}]
			}]
		}`
		var out model.AuthOverview
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			t.Fatal(err)
		}
		if len(out.Sections) != 1 || len(out.Sections[0].Accounts) != 2 {
			t.Fatalf("unexpected auth overview: %+v", out)
		}
		if out.Sections[0].Accounts[0].AvatarURL != "" {
			t.Fatalf("expected omitted avatarUrl to unmarshal empty, got %q", out.Sections[0].Accounts[0].AvatarURL)
		}
		if got := out.Sections[0].Accounts[1].AvatarURL; got != "https://avatars.githubusercontent.com/u/42?v=4" {
			t.Fatalf("unexpected avatarUrl: %q", got)
		}
		row := out.Sections[0].Accounts[0].Rows[0]
		if row.LeftPercent == nil || *row.LeftPercent != 64.0 || row.WindowSeconds != 18000 {
			t.Fatalf("unexpected quota row: %+v", row)
		}
	})

	t.Run("UsageOverview", func(t *testing.T) {
		raw := `{
			"generatedAt": 1766848000000,
			"firstDate": "2026-08-12",
			"currency": "USD",
			"summary": {
				"totalRequests": 1240,
				"totalCost": "18.420000",
				"totalInputTokens": 4200000,
				"totalOutputTokens": 680000,
				"totalCacheCreationTokens": 1100000,
				"totalCacheReadTokens": 28500000,
				"successRate": 99.2,
				"realTotalTokens": 34480000,
				"cacheHitRate": 0.843
			},
			"visibleApps": ["claude", "codex", "gemini", "agy"],
			"byApp": [{"appType": "claude", "summary": {"totalRequests": 800, "totalCost": "12.000000", "totalInputTokens": 0, "totalOutputTokens": 0, "totalCacheCreationTokens": 0, "totalCacheReadTokens": 0, "successRate": 99.5, "realTotalTokens": 20000000, "cacheHitRate": 0.85}}],
			"trends": [{"date": "2026-12-27", "requestCount": 142, "totalCost": "2.350000", "totalTokens": 4822000, "totalInputTokens": 510000, "totalOutputTokens": 92000, "totalCacheCreationTokens": 120000, "totalCacheReadTokens": 4100000}],
			"providers": [{"providerId": "p1", "appType": "claude", "providerName": "Official", "requestCount": 800, "totalTokens": 20000000, "totalCost": "12.000000", "successRate": 99.5, "avgLatencyMs": 1200, "cacheReadTokens": 0, "cacheableInputTokens": 0}],
			"models": [{"model": "claude-sonnet-4-5", "requestCount": 500, "totalTokens": 14000000, "totalCost": "8.000000", "avgCostPerRequest": "0.0160", "successRate": 99.6, "cacheReadTokens": 0, "cacheableInputTokens": 0}],
			"recentLogs": [{"requestId": "r1", "appType": "claude", "providerName": "Official", "model": "claude-sonnet-4-5", "statusCode": 200, "latencyMs": 1100, "inputTokens": 1200, "outputTokens": 400, "cacheCreationTokens": 0, "cacheReadTokens": 9000, "totalCostUsd": "0.012000", "createdAt": 1766847990}]
		}`
		var out model.UsageOverview
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			t.Fatal(err)
		}
		if out.Summary.TotalRequests != 1240 || len(out.Trends) != 1 || len(out.RecentLogs) != 1 {
			t.Fatalf("unexpected usage overview: %+v", out)
		}
		if len(out.VisibleApps) != 4 || out.VisibleApps[0] != "claude" {
			t.Fatalf("unexpected visibleApps: %+v", out.VisibleApps)
		}
	})

	t.Run("PushEvent", func(t *testing.T) {
		raw := `{"kind":"usage_updated","ts":1766848000000}`
		var out model.PushEvent
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			t.Fatal(err)
		}
		if out.Kind != "usage_updated" || out.TS != 1766848000000 {
			t.Fatalf("unexpected event: %+v", out)
		}
	})
}

func TestClientGetAccountAvatar(t *testing.T) {
	pngBytes := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15c\x44\x00\x00\x00\rIDATx\x9cc`\x00\x00\x00\x02\x00\x01H\xaf\xa4q\x00\x00\x00\x00IEND\xaeB`\x82")
	var gotTarget, gotAccountID, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/auth/avatar" {
			http.NotFound(w, r)
			return
		}
		gotAuth = r.Header.Get("Authorization")
		if gotAuth == "Bearer revoked" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		gotTarget = r.URL.Query().Get("target")
		gotAccountID = r.URL.Query().Get("accountId")
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	defer srv.Close()

	c := New(srv.URL, "secret-token")
	got, err := c.GetAccountAvatar(context.Background(), "codex_oauth", "email:alice@example.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !bytes.Equal(got, pngBytes) {
		t.Fatalf("avatar bytes mismatch: got %d want %d", len(got), len(pngBytes))
	}
	if gotTarget != "codex_oauth" || gotAccountID != "email:alice@example.com" {
		t.Fatalf("unexpected query params: target=%q accountId=%q", gotTarget, gotAccountID)
	}
	if gotAuth != "Bearer secret-token" {
		t.Fatalf("unexpected auth header: %q", gotAuth)
	}

	unauth := New(srv.URL, "revoked")
	if _, err := unauth.GetAccountAvatar(context.Background(), "codex_oauth", "acc-1"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
}
