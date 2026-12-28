package fake

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"
	"time"

	"ccswitch-mobile/internal/app"
	"ccswitch-mobile/internal/discovery"
	"ccswitch-mobile/internal/model"
)

func f64(v float64) *float64 { return &v }

// Fake provides rich sample data for CCSWITCH_FAKE=1 dev mode and snapshot tests.
type Fake struct {
	mu         sync.RWMutex
	settings   model.AppSettings
	conn       model.ConnectionState
	tailnet    model.TailnetStatus
	paired     []model.PairedHost
	discovered []model.DiscoveredHost
	auth       *model.AuthOverview
	avatars    map[string][]byte
	usage      *model.UsageOverview
	subs       map[int]func(app.Topic)
	nextSub    int
	scanning   bool
	canPin     bool
}

func New() *Fake {
	now := time.Now()
	nowMs := now.UnixMilli()
	h3 := now.Add(3*time.Hour + 42*time.Minute).Format(time.RFC3339)
	d4 := now.Add(4*24*time.Hour + 6*time.Hour).Format(time.RFC3339)
	h2 := now.Add(1*time.Hour + 18*time.Minute).Format(time.RFC3339)
	m30 := now.Add(16 * 24 * time.Hour).Format(time.RFC3339)

	f := &Fake{
		settings: model.AppSettings{
			Appearance: "system",
			Language:   "zh",
			ClientName: "Pixel 9 Pro",
			ClientID:   "fake-phone-1",
		},
		tailnet: model.TailnetStatus{
			Status: "disabled",
		},
		conn: model.ConnectionState{
			Status:     "online",
			DeviceID:   "dev-workstation",
			DeviceName: "Jason-Workstation",
			Host:       "192.168.1.42:15722",
			Transport:  "lan",
			LatencyMs:  8,
			LastSyncAt: nowMs - 45_000,
			HasCache:   true,
		},
		paired: []model.PairedHost{
			{
				DeviceID:   "dev-workstation",
				DeviceName: "Jason-Workstation",
				Platform:   "windows",
				AppVersion: "4.0.63",
				Host:       "192.168.1.42:15722",
				PairedAt:   now.Add(-48 * time.Hour).UnixMilli(),
				LastSeenAt: nowMs - 45_000,
			},
			{
				DeviceID:   "dev-macbook",
				DeviceName: "MacBook-Pro-M4",
				Platform:   "macos",
				AppVersion: "4.0.63",
				Host:       "192.168.1.88:15722",
				PairedAt:   now.Add(-7 * 24 * time.Hour).UnixMilli(),
				LastSeenAt: now.Add(-3 * time.Hour).UnixMilli(),
			},
		},
		discovered: []model.DiscoveredHost{
			{
				DeviceID:    "dev-workstation",
				DeviceName:  "Jason-Workstation",
				Platform:    "windows",
				AppVersion:  "4.0.63",
				Host:        "192.168.1.42:15722",
				HTTPPort:    15722,
				PairingOpen: false,
				LatencyMs:   8,
				Paired:      true,
			},
			{
				DeviceID:    "dev-studio",
				DeviceName:  "Mac-Studio-Lab",
				Platform:    "macos",
				AppVersion:  "4.0.63",
				Host:        "192.168.1.105:15722",
				HTTPPort:    15722,
				PairingOpen: true,
				LatencyMs:   14,
				Paired:      false,
			},
		},
		auth: &model.AuthOverview{
			GeneratedAt:   nowMs - 45_000,
			QuotaDisplay:  "left",
			ShowQuotaPace: true,
			Sections: []model.AuthSection{
				{
					Target: "claude_official",
					Name:   "Claude",
					Icon:   "claude",
					Accounts: []model.AuthAccount{
						{
							ID:          "claude-1",
							Login:       "jason@studio.dev",
							Badge:       "Max 20x",
							Domain:      "claude.ai",
							IsDefault:   true,
							QueriedAt:   nowMs - 120_000,
							QuotaStatus: "ok",
							Extras:      []string{"Extra $12.40 / $50.00"},
							Rows: []model.QuotaRow{
								{Key: "five_hour", Label: "5h", UsedPercent: f64(36), LeftPercent: f64(64), ResetsAt: h3, WindowSeconds: 5 * 3600},
								{Key: "seven_day", Label: "7d", UsedPercent: f64(58), LeftPercent: f64(42), ResetsAt: d4, WindowSeconds: 7 * 86400},
							},
						},
					},
				},
				{
					Target: "codex_oauth",
					Name:   "ChatGPT",
					Icon:   "openai",
					Accounts: []model.AuthAccount{
						{
							ID:          "codex-1",
							Login:       "jason@openai.test",
							AvatarURL:   "https://avatars.example.test/codex-1.png",
							Badge:       "Pro 200",
							Domain:      "chatgpt.com",
							IsDefault:   true,
							QueriedAt:   nowMs - 180_000,
							QuotaStatus: "ok",
							Extras:      []string{"2 resets"},
							Rows: []model.QuotaRow{
								{Key: "five_hour", Label: "5h", UsedPercent: f64(84), LeftPercent: f64(16), ResetsAt: h2, WindowSeconds: 5 * 3600, Warn: true},
								{Key: "seven_day", Label: "7d", UsedPercent: f64(41), LeftPercent: f64(59), ResetsAt: d4, WindowSeconds: 7 * 86400},
							},
						},
					},
				},
				{
					Target: "agy_oauth",
					Name:   "Antigravity",
					Icon:   "antigravity",
					Accounts: []model.AuthAccount{
						{
							ID:          "agy-1",
							Login:       "jason.g@gmail.com",
							Badge:       "AI Ultra",
							Domain:      "google.com",
							IsDefault:   true,
							QueriedAt:   nowMs - 240_000,
							QuotaStatus: "ok",
							Rows: []model.QuotaRow{
								{Key: "agy_gemini_five_hour", Label: "Gemini 5h", UsedPercent: f64(22), LeftPercent: f64(78), ResetsAt: h3, WindowSeconds: 5 * 3600},
								{Key: "agy_third_party_weekly", Label: "Claude 7d", UsedPercent: f64(100), LeftPercent: f64(0), ResetsAt: d4, WindowSeconds: 7 * 86400, Exhausted: true},
							},
						},
					},
				},
				{
					Target: "github_copilot",
					Name:   "GitHub Copilot",
					Icon:   "githubcopilot",
					Accounts: []model.AuthAccount{
						{
							ID:          "gh-1",
							Login:       "jason-dev",
							AvatarURL:   "https://avatars.githubusercontent.com/u/10240?v=4",
							Badge:       "Pro+",
							Domain:      "github.com",
							IsDefault:   true,
							QueriedAt:   nowMs - 300_000,
							QuotaStatus: "ok",
							Rows: []model.QuotaRow{
								{Key: "premium", Label: "Premium", UsedPercent: f64(29), LeftPercent: f64(71), ValueText: "1065/1500", ResetsAt: m30, WindowSeconds: 30 * 86400},
								{Key: "chat", Label: "Chat", ValueText: "Unlimited"},
							},
						},
					},
				},
				{
					Target: "dsh_account",
					Name:   "DeepSeek Harness",
					Icon:   "deepseek",
					Accounts: []model.AuthAccount{
						{
							ID:          "dsh-1",
							Login:       "138****8820",
							AvatarURL:   "https://platform.deepseek.com/avatars/dsh-1.png",
							Domain:      "platform.deepseek.com",
							IsDefault:   true,
							QueriedAt:   nowMs - 360_000,
							QuotaStatus: "ok",
							Rows: []model.QuotaRow{
								{Key: "wallet_0", Label: "Balance", ValueText: "68.40 CNY"},
								{Key: "bonus_0", Label: "Bonus", ValueText: "12.00 CNY"},
							},
						},
					},
				},
			},
		},
		avatars: map[string][]byte{
			"codex_oauth|codex-1":  renderSampleAvatarPNG(color.NRGBA{30, 122, 138, 255}, color.NRGBA{47, 156, 174, 255}, color.NRGBA{236, 249, 251, 255}),
			"github_copilot|gh-1":  renderSampleAvatarPNG(color.NRGBA{191, 74, 32, 255}, color.NRGBA{234, 119, 78, 255}, color.NRGBA{255, 244, 238, 255}),
			"dsh_account|dsh-1":    renderSampleAvatarPNG(color.NRGBA{86, 88, 168, 255}, color.NRGBA{115, 117, 199, 255}, color.NRGBA{242, 243, 255, 255}),
		},
		subs: map[int]func(app.Topic){},
	}

	f.usage = buildSampleUsage(now)
	return f
}

func renderSampleAvatarPNG(c1, c2, fg color.NRGBA) []byte {
	const sz = 64
	img := image.NewNRGBA(image.Rect(0, 0, sz, sz))
	lerp := func(a, b uint8, t float64) uint8 {
		return uint8(math.Round(float64(a)*(1-t) + float64(b)*t))
	}
	blend := func(dst, src color.NRGBA, a float64) color.NRGBA {
		if a <= 0 {
			return dst
		}
		if a >= 1 {
			return src
		}
		return color.NRGBA{
			R: lerp(dst.R, src.R, a),
			G: lerp(dst.G, src.G, a),
			B: lerp(dst.B, src.B, a),
			A: 255,
		}
	}
	smoothEdge := func(dist, radius float64) float64 {
		return math.Max(0, math.Min(1, radius-dist+0.5))
	}
	for y := range sz {
		for x := range sz {
			fx := float64(x) + 0.5
			fy := float64(y) + 0.5
			t := (fx + fy) / float64(2*sz)
			bg := color.NRGBA{
				R: lerp(c1.R, c2.R, t),
				G: lerp(c1.G, c2.G, t),
				B: lerp(c1.B, c2.B, t),
				A: 255,
			}
			// Subtle top-left studio glow.
			glowDist := math.Hypot(fx-20, fy-16)
			glow := math.Max(0, 1-glowDist/42) * 0.22
			col := blend(bg, fg, glow)
			// Minimal geometric user silhouette (head + shoulders).
			headDist := math.Hypot(fx-32, fy-24)
			bodyDist := math.Hypot((fx-32)/1.18, fy-55)
			alpha := math.Max(smoothEdge(headDist, 10.5), smoothEdge(bodyDist, 19.5))
			col = blend(col, fg, alpha*0.94)
			img.SetNRGBA(x, y, col)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}

func buildSampleUsage(now time.Time) *model.UsageOverview {
	days := []struct {
		offset int
		req    uint64
		cost   float64
		in     uint64
		out    uint64
		cc     uint64
		cr     uint64
	}{
		{-6, 148, 2.41, 420000, 68000, 120000, 2900000},
		{-5, 192, 3.18, 560000, 91000, 145000, 3850000},
		{-4, 114, 1.85, 310000, 52000, 82000, 2100000},
		{-3, 246, 4.12, 710000, 128000, 210000, 5400000},
		{-2, 205, 3.55, 620000, 102000, 175000, 4620000},
		{-1, 179, 2.94, 510000, 88000, 138000, 4050000},
		{0, 156, 2.67, 450000, 74000, 130000, 3480000},
	}
	var trends []model.DailyTrend
	var totalReq, tIn, tOut, tCC, tCR uint64
	var totalCost float64
	for _, d := range days {
		dt := now.AddDate(0, 0, d.offset)
		trends = append(trends, model.DailyTrend{
			Date:                     dt.Format("2006-01-02"),
			RequestCount:             d.req,
			TotalCost:                fmt.Sprintf("%.6f", d.cost),
			TotalTokens:              d.in + d.out + d.cc + d.cr,
			TotalInputTokens:         d.in,
			TotalOutputTokens:        d.out,
			TotalCacheCreationTokens: d.cc,
			TotalCacheReadTokens:     d.cr,
		})
		totalReq += d.req
		totalCost += d.cost
		tIn += d.in
		tOut += d.out
		tCC += d.cc
		tCR += d.cr
	}
	realTotal := tIn + tOut + tCC + tCR
	hit := float64(tCR) / float64(tIn+tCC+tCR)
	return &model.UsageOverview{
		GeneratedAt: now.UnixMilli(),
		FirstDate:   now.AddDate(0, -2, 0).Format("2006-01-02"),
		Currency:    "USD",
		Summary: model.UsageSummary{
			TotalRequests:            totalReq,
			TotalCost:                fmt.Sprintf("%.6f", totalCost),
			TotalInputTokens:         tIn,
			TotalOutputTokens:        tOut,
			TotalCacheCreationTokens: tCC,
			TotalCacheReadTokens:     tCR,
			SuccessRate:              99.2,
			RealTotalTokens:          realTotal,
			CacheHitRate:             hit,
		},
		VisibleApps: []string{"claude", "codex", "gemini", "agy", "copilot", "kimi", "dsh", "opencode"},
		ByApp: []model.UsageSummaryApp{
			{AppType: "claude", Summary: model.UsageSummary{TotalRequests: 682, TotalCost: "12.480000", RealTotalTokens: 19200000, CacheHitRate: 0.86, SuccessRate: 99.4}},
			{AppType: "codex", Summary: model.UsageSummary{TotalRequests: 394, TotalCost: "6.140000", RealTotalTokens: 9840000, CacheHitRate: 0.81, SuccessRate: 99.0}},
			{AppType: "agy", Summary: model.UsageSummary{TotalRequests: 164, TotalCost: "2.100000", RealTotalTokens: 2543000, CacheHitRate: 0.77, SuccessRate: 98.8}},
		},
		Trends: trends,
		Providers: []model.ProviderStat{
			{ProviderID: "p1", AppType: "claude", ProviderName: "Claude Official", RequestCount: 682, TotalTokens: 19200000, TotalCost: "12.480000", SuccessRate: 99.4, AvgLatencyMs: 1420},
			{ProviderID: "p2", AppType: "codex", ProviderName: "OpenAI Pro", RequestCount: 394, TotalTokens: 9840000, TotalCost: "6.140000", SuccessRate: 99.0, AvgLatencyMs: 1180},
			{ProviderID: "p3", AppType: "agy", ProviderName: "Antigravity Ultra", RequestCount: 164, TotalTokens: 2543000, TotalCost: "2.100000", SuccessRate: 98.8, AvgLatencyMs: 960},
		},
		Models: []model.ModelStat{
			{Model: "claude-sonnet-4-5", RequestCount: 512, TotalTokens: 14800000, TotalCost: "8.920000", AvgCostPerRequest: "0.0174", SuccessRate: 99.6},
			{Model: "gpt-5.2-codex", RequestCount: 394, TotalTokens: 9840000, TotalCost: "6.140000", AvgCostPerRequest: "0.0156", SuccessRate: 99.0},
			{Model: "claude-opus-4-6", RequestCount: 170, TotalTokens: 4400000, TotalCost: "3.560000", AvgCostPerRequest: "0.0209", SuccessRate: 98.8},
			{Model: "gemini-3-pro", RequestCount: 164, TotalTokens: 2543000, TotalCost: "2.100000", AvgCostPerRequest: "0.0128", SuccessRate: 98.8},
		},
		RecentLogs: []model.RequestLogEntry{
			{RequestID: "r1", AppType: "claude", ProviderName: "Claude Official", Model: "claude-sonnet-4-5", StatusCode: 200, LatencyMs: 1240, InputTokens: 3200, OutputTokens: 890, CacheReadTokens: 48200, TotalCostUSD: "0.032100", CreatedAt: now.Add(-2 * time.Minute).Unix()},
			{RequestID: "r2", AppType: "codex", ProviderName: "OpenAI Pro", Model: "gpt-5.2-codex", StatusCode: 200, LatencyMs: 980, InputTokens: 1850, OutputTokens: 640, CacheReadTokens: 22100, TotalCostUSD: "0.018400", CreatedAt: now.Add(-5 * time.Minute).Unix()},
			{RequestID: "r3", AppType: "agy", ProviderName: "Antigravity Ultra", Model: "gemini-3-pro", StatusCode: 429, LatencyMs: 410, InputTokens: 920, OutputTokens: 0, TotalCostUSD: "0.000000", CreatedAt: now.Add(-11 * time.Minute).Unix(), ErrorMessage: "Rate limit exceeded"},
		},
	}
}

func (f *Fake) ClearPaired() {
	f.mu.Lock()
	f.paired = nil
	f.conn = model.ConnectionState{Status: "disconnected"}
	f.auth = nil
	f.usage = nil
	f.mu.Unlock()
	f.emit(app.TopicHosts, app.TopicConnection, app.TopicAuth, app.TopicUsage)
}

func (f *Fake) SetOffline() {
	f.mu.Lock()
	f.conn.Status = "offline"
	f.conn.LastError = "connection refused"
	f.mu.Unlock()
	f.emit(app.TopicConnection)
}

func (f *Fake) emit(topics ...app.Topic) {
	f.mu.RLock()
	fns := make([]func(app.Topic), 0, len(f.subs))
	for _, fn := range f.subs {
		fns = append(fns, fn)
	}
	f.mu.RUnlock()
	for _, fn := range fns {
		for _, t := range topics {
			fn(t)
		}
	}
}

func (f *Fake) Subscribe(fn func(app.Topic)) func() {
	f.mu.Lock()
	id := f.nextSub
	f.nextSub++
	f.subs[id] = fn
	f.mu.Unlock()
	return func() {
		f.mu.Lock()
		delete(f.subs, id)
		f.mu.Unlock()
	}
}

func (f *Fake) Connection() model.ConnectionState {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.conn
}

func (f *Fake) PairedHosts() []model.PairedHost {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make([]model.PairedHost, len(f.paired))
	copy(out, f.paired)
	return out
}

func (f *Fake) DiscoveredHosts() []model.DiscoveredHost {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make([]model.DiscoveredHost, len(f.discovered))
	copy(out, f.discovered)
	return out
}

func (f *Fake) Scanning() bool {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.scanning
}

func (f *Fake) AuthOverview() *model.AuthOverview {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.auth
}

func (f *Fake) AccountAvatar(target, accountID, _ string) []byte {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.avatars[target+"|"+accountID]
}

func (f *Fake) UsageOverview(_ model.UsageRangePreset, appType string) *model.UsageOverview {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.usage == nil {
		return nil
	}
	if appType == "" || appType == "all" {
		return f.usage
	}
	out := *f.usage
	out.Summary = model.UsageSummary{TotalCost: "0.000000"}
	for _, a := range f.usage.ByApp {
		if a.AppType == appType {
			out.Summary = a.Summary
			break
		}
	}
	out.Providers = nil
	for _, p := range f.usage.Providers {
		if p.AppType == appType {
			out.Providers = append(out.Providers, p)
		}
	}
	out.RecentLogs = nil
	for _, l := range f.usage.RecentLogs {
		if l.AppType == appType {
			out.RecentLogs = append(out.RecentLogs, l)
		}
	}
	if out.Summary.TotalRequests == 0 {
		out.Trends = nil
		out.Models = nil
	}
	return &out
}

func (f *Fake) Settings() model.AppSettings {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.settings
}

func (f *Fake) ScanLAN(context.Context) ([]model.DiscoveredHost, error) {
	f.mu.Lock()
	f.scanning = false
	f.mu.Unlock()
	f.emit(app.TopicHosts)
	return f.DiscoveredHosts(), nil
}

func (f *Fake) Pair(ctx context.Context, hosts []string, pin string) (model.PairedHost, error) {
	return f.PairInvite(ctx, model.PairingInvite{Hosts: hosts}, pin)
}

func (f *Fake) PairInvite(_ context.Context, inv model.PairingInvite, pin string) (model.PairedHost, error) {
	if pin != "123456" {
		return model.PairedHost{}, errors.New("Invalid pairing code (fake expects 123456)")
	}
	host := "192.168.1.105:15722"
	if len(inv.Hosts) > 0 {
		host = inv.Hosts[0]
	}
	transport := "lan"
	if len(inv.Hosts) == 0 && len(inv.P2PInviteKey) > 0 {
		transport = "p2p"
	} else if len(inv.Hosts) == 0 && inv.TailscaleHost != "" {
		transport = "tailscale"
	}
	p := model.PairedHost{
		DeviceID:      "dev-studio",
		DeviceName:    "Mac-Studio-Lab",
		Platform:      "macos",
		AppVersion:    "4.0.63",
		Host:          host,
		RemoteCands:   inv.DirectCands,
		TailscaleHost: inv.TailscaleHost,
		PairedAt:      time.Now().UnixMilli(),
		LastSeenAt:    time.Now().UnixMilli(),
	}
	f.mu.Lock()
	f.paired = append([]model.PairedHost{p}, f.paired...)
	f.conn = model.ConnectionState{
		Status:     "online",
		DeviceID:   p.DeviceID,
		DeviceName: p.DeviceName,
		Host:       p.Host,
		Transport:  transport,
		LatencyMs:  11,
		LastSyncAt: p.LastSeenAt,
		HasCache:   true,
	}
	f.mu.Unlock()
	f.emit(app.TopicHosts, app.TopicConnection)
	return p, nil
}

func (f *Fake) TailnetStatus() model.TailnetStatus {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.tailnet
}

func (f *Fake) SaveNetworkSettings(netCfg model.NetworkSettings, authKey *string) error {
	f.mu.Lock()
	f.settings.Network = netCfg
	if authKey != nil {
		f.tailnet.HasAuthKey = *authKey != ""
	}
	if !netCfg.TailscaleEnabled {
		f.tailnet.Status = "disabled"
		f.tailnet.IP = ""
		f.tailnet.LoginURL = ""
	}
	f.mu.Unlock()
	f.emit(app.TopicSettings, app.TopicTailnet)
	return nil
}

func (f *Fake) ConnectTailnet(context.Context) error {
	f.mu.Lock()
	f.tailnet.Status = "running"
	f.tailnet.IP = "100.88.12.99"
	f.mu.Unlock()
	f.emit(app.TopicTailnet)
	return nil
}

func (f *Fake) LogoutTailnet(context.Context) error {
	f.mu.Lock()
	f.settings.Network.TailscaleEnabled = false
	f.tailnet = model.TailnetStatus{Status: "disabled"}
	f.mu.Unlock()
	f.emit(app.TopicSettings, app.TopicTailnet)
	return nil
}

func (f *Fake) HandlePairingURI(ctx context.Context, raw string) (model.PairingInvite, bool, error) {
	inv, err := discovery.ParsePairingURI(raw)
	if err != nil {
		return inv, false, err
	}
	if len(inv.PIN) == 6 {
		_, err := f.PairInvite(ctx, inv, inv.PIN)
		return inv, err == nil, err
	}
	return inv, false, nil
}

func (f *Fake) ConnectHost(_ context.Context, deviceID string) error {
	f.mu.Lock()
	defer func() {
		f.mu.Unlock()
		f.emit(app.TopicConnection)
	}()
	for _, h := range f.paired {
		if h.DeviceID == deviceID {
			f.conn = model.ConnectionState{
				Status:     "online",
				DeviceID:   h.DeviceID,
				DeviceName: h.DeviceName,
				Host:       h.Host,
				LatencyMs:  9,
				LastSyncAt: time.Now().UnixMilli(),
				HasCache:   true,
			}
			return nil
		}
	}
	return errors.New("host not found")
}

func (f *Fake) UnpairHost(deviceID string) error {
	f.mu.Lock()
	var next []model.PairedHost
	for _, h := range f.paired {
		if h.DeviceID != deviceID {
			next = append(next, h)
		}
	}
	f.paired = next
	if f.conn.DeviceID == deviceID {
		if len(next) > 0 {
			f.conn = model.ConnectionState{Status: "online", DeviceID: next[0].DeviceID, DeviceName: next[0].DeviceName, Host: next[0].Host, LatencyMs: 10, HasCache: true}
		} else {
			f.conn = model.ConnectionState{Status: "disconnected"}
		}
	}
	f.mu.Unlock()
	f.emit(app.TopicHosts, app.TopicConnection)
	return nil
}

func (f *Fake) RefreshAuth(context.Context, string, string) error {
	f.mu.Lock()
	if f.auth != nil {
		next := *f.auth
		next.GeneratedAt = time.Now().UnixMilli()
		f.auth = &next
	}
	f.conn.LastSyncAt = time.Now().UnixMilli()
	f.mu.Unlock()
	f.emit(app.TopicAuth, app.TopicConnection)
	return nil
}

func (f *Fake) LoadUsage(context.Context, model.UsageRangePreset, string) error {
	f.emit(app.TopicUsage)
	return nil
}

func (f *Fake) SaveSettings(s model.AppSettings) error {
	f.mu.Lock()
	f.settings = s
	f.mu.Unlock()
	f.emit(app.TopicSettings)
	return nil
}

func (f *Fake) SetCanPinWidget(v bool) {
	f.mu.Lock()
	f.canPin = v
	f.mu.Unlock()
}

func (f *Fake) CanPinWidget() bool {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.canPin
}

func (f *Fake) RequestPinWidget(string) (bool, error) {
	return f.CanPinWidget(), nil
}

func (f *Fake) SyncWidget(context.Context) error {
	f.emit(app.TopicSettings)
	return nil
}

func (f *Fake) SetBackground(bool) {}
func (f *Fake) Resumed()           {}
func (f *Fake) NetworkChanged()    {}
func (f *Fake) Close()             {}
