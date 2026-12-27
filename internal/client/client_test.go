package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ccswitch-mobile/internal/model"
)

func TestClientFullRoundTripAndSSE(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/ping", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(model.PingResponse{
			DeviceID:    "dev-1",
			DeviceName:  "Test-PC",
			Platform:    "windows",
			AppVersion:  "4.0.63",
			HTTPPort:    15722,
			PairingOpen: true,
		})
	})
	mux.HandleFunc("/api/v1/pair", func(w http.ResponseWriter, r *http.Request) {
		var req model.PairRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.PIN != "482915" {
			http.Error(w, "Invalid pairing code", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(model.PairResponse{
			Token:      "tok-secret-123",
			DeviceID:   "dev-1",
			DeviceName: "Test-PC",
			Platform:   "windows",
			AppVersion: "4.0.63",
		})
	})
	mux.HandleFunc("/api/v1/info", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok-secret-123" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(model.InfoResponse{
			DeviceID:      "dev-1",
			DeviceName:    "Test-PC",
			Platform:      "windows",
			AppVersion:    "4.0.63",
			QuotaDisplay:  "left",
			ShowQuotaPace: true,
		})
	})
	mux.HandleFunc("/api/v1/auth/overview", func(w http.ResponseWriter, r *http.Request) {
		left := 64.0
		_ = json.NewEncoder(w).Encode(model.AuthOverview{
			GeneratedAt:   time.Now().UnixMilli(),
			QuotaDisplay:  "left",
			ShowQuotaPace: true,
			Sections: []model.AuthSection{
				{
					Target: "claude_official",
					Name:   "Claude",
					Icon:   "claude",
					Accounts: []model.AuthAccount{
						{
							ID:          "a1",
							Login:       "dev@example.com",
							Badge:       "Max 20x",
							QuotaStatus: "ok",
							Rows:        []model.QuotaRow{{Key: "five_hour", Label: "5h", LeftPercent: &left}},
						},
					},
				},
			},
		})
	})
	mux.HandleFunc("/api/v1/usage/overview", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(model.UsageOverview{
			Currency: "USD",
			Summary: model.UsageSummary{
				TotalRequests:   42,
				TotalCost:       "1.250000",
				RealTotalTokens: 123456,
				CacheHitRate:    0.75,
				SuccessRate:     97.6,
			},
		})
	})
	mux.HandleFunc("/api/v1/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "event: update\ndata: {\"kind\":\"auth_updated\",\"ts\":123}\n\n")
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")

	pub := New(host, "")
	ping, _, err := pub.Ping(context.Background())
	if err != nil || !ping.PairingOpen {
		t.Fatalf("ping failed: %+v err=%v", ping, err)
	}
	pairResp, err := pub.Pair(context.Background(), model.PairRequest{
		PIN:        "482915",
		ClientID:   "m1",
		ClientName: "Phone",
		Platform:   "android",
	})
	if err != nil || pairResp.Token != "tok-secret-123" {
		t.Fatalf("pair failed: %+v err=%v", pairResp, err)
	}

	authed := New(host, pairResp.Token)
	if _, _, err := authed.GetInfo(context.Background()); err != nil {
		t.Fatalf("info failed: %v", err)
	}
	authOv, err := authed.GetAuthOverview(context.Background())
	if err != nil || len(authOv.Sections) != 1 {
		t.Fatalf("auth overview failed: %+v err=%v", authOv, err)
	}
	usageOv, err := authed.GetUsageOverview(context.Background(), 0, 0, "")
	if err != nil || usageOv.Summary.TotalRequests != 42 {
		t.Fatalf("usage overview failed: %+v err=%v", usageOv, err)
	}

	var gotEvent model.PushEvent
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = authed.SubscribeEvents(ctx, func(e model.PushEvent) {
		gotEvent = e
		cancel()
	})
	if gotEvent.Kind != "auth_updated" {
		t.Fatalf("expected SSE auth_updated, got %+v", gotEvent)
	}
}
