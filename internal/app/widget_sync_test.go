package app

import (
	"testing"
	"time"

	"ccswitch-mobile/internal/model"
)

func TestBuildWidgetSnapshotModes(t *testing.T) {
	now := time.Now()
	host := &model.PairedHost{
		DeviceID:   "dev-1",
		DeviceName: "Jason-PC",
		Host:       "192.168.1.42:15722",
		KnownHosts: []string{"192.168.1.42:15722"},
	}
	ov := &model.UsageOverview{
		GeneratedAt: now.UnixMilli(),
		Currency:    "CNY",
		ExchangeRates: map[string]float64{
			"CNY": 7.0,
		},
		Summary: model.UsageSummary{
			TotalRequests:    420,
			TotalCost:        "2.500000",
			TotalInputTokens: 1200000,
			TotalOutputTokens: 300000,
			RealTotalTokens:  15000000,
			CacheHitRate:     0.842,
			SuccessRate:      99.5,
		},
		Models: []model.ModelStat{
			{Model: "claude-sonnet-4-5", TotalTokens: 9000000, RequestCount: 280},
		},
		Trends: []model.DailyTrend{
			{Date: "2026-12-19", TotalTokens: 1000},
			{Date: "2026-12-20", TotalTokens: 2000},
			{Date: "2026-12-21", TotalTokens: 3000},
			{Date: "2026-12-22", TotalTokens: 4000},
			{Date: "2026-12-23", TotalTokens: 5000},
			{Date: "2026-12-24", TotalTokens: 6000},
			{Date: "2026-12-25", TotalTokens: 7000},
			{Date: "2026-12-26", TotalTokens: 8000},
		},
	}

	// Online + cost metric
	conn := model.ConnectionState{Status: "online", DeviceID: "dev-1", DeviceName: "Jason-PC", LastSyncAt: now.UnixMilli()}
	settings := model.AppSettings{
		Appearance: "dark",
		Widget:     model.WidgetSettings{Range: model.Range30d, AppType: "claude", Metric: "cost"},
	}
	snap := BuildWidgetSnapshot(conn, host, "tok-secret", settings, ov)
	if !snap.Paired || !snap.Online {
		t.Fatalf("expected paired & online, got paired=%v online=%v", snap.Paired, snap.Online)
	}
	if snap.Metric != "cost" || snap.RangePreset != "30d" || snap.AppLabel != "Claude" {
		t.Fatalf("unexpected metadata: %+v", snap)
	}
	if snap.TokensText != "15.0M" || snap.CostText != "¥17.50" || snap.CacheHitText != "84.2%" {
		t.Fatalf("unexpected formatted metrics: tok=%s cost=%s hit=%s", snap.TokensText, snap.CostText, snap.CacheHitText)
	}
	if len(snap.Trends) != 7 || snap.Trends[0].Label != "12-20" || snap.Trends[6].Label != "12-26" {
		t.Fatalf("expected last 7 trend bars, got %+v", snap.Trends)
	}
	if snap.TopModel != "claude-sonnet-4-5" || snap.TopModelShare < 0.59 || snap.TopModelShare > 0.61 {
		t.Fatalf("unexpected top model: %s share=%.3f", snap.TopModel, snap.TopModelShare)
	}

	// Offline cached preserves metrics and marks Online=false
	conn.Status = "offline"
	off := BuildWidgetSnapshot(conn, host, "tok-secret", settings, ov)
	if !off.Paired || off.Online || off.TokensText != "15.0M" {
		t.Fatalf("unexpected offline snapshot: %+v", off)
	}

	// Unpaired clears token & host
	unpaired := BuildWidgetSnapshot(model.ConnectionState{Status: "disconnected"}, nil, "", model.AppSettings{}, nil)
	if unpaired.Paired || unpaired.Online || unpaired.AuthToken != "" || unpaired.EndpointHost != "" || unpaired.TokensText != "—" {
		t.Fatalf("unexpected unpaired snapshot: %+v", unpaired)
	}
}
