package client

import (
	"encoding/json"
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
				}]
			}]
		}`
		var out model.AuthOverview
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			t.Fatal(err)
		}
		if len(out.Sections) != 1 || len(out.Sections[0].Accounts) != 1 {
			t.Fatalf("unexpected auth overview: %+v", out)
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
