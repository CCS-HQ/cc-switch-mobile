package app

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"ccswitch-mobile/internal/client"
	"ccswitch-mobile/internal/i18n"
	"ccswitch-mobile/internal/model"
	"ccswitch-mobile/internal/widget"
)

func widgetCacheKey(deviceID string, ws model.WidgetSettings) string {
	return deviceID + "|" + string(ws.Range) + "|" + ws.AppType
}

// BuildWidgetSnapshot converts current connection, settings, and cached usage
// into a self-contained payload for native home screen widgets.
func BuildWidgetSnapshot(
	conn model.ConnectionState,
	host *model.PairedHost,
	token string,
	settings model.AppSettings,
	ov *model.UsageOverview,
) widget.Snapshot {
	ws := settings.NormalizedWidget()
	snap := widget.Snapshot{
		Paired:       host != nil,
		Online:       conn.Status == "online",
		DeviceName:   conn.DeviceName,
		RangePreset:  string(ws.Range),
		RangeLabel:   widgetRangeLabel(ws.Range),
		AppType:      ws.AppType,
		AppLabel:     widgetAppLabel(ws.AppType),
		Metric:       ws.Metric,
		Appearance:   settings.Appearance,
		Lang:         i18n.Lang(),
		TokensText:   "—",
		InOutText:    "",
		CostText:     "—",
		RequestsText: "—",
		CacheHitText: "—",
		SuccessText:  "",
		UpdatedText:  "—",
		Currency:     "USD",
	}
	if host != nil {
		if snap.DeviceName == "" {
			snap.DeviceName = host.DeviceName
		}
		snap.EndpointHost = host.Host
		snap.KnownHosts = slices.Clone(host.KnownHosts)
		snap.AuthToken = token
	}
	if ov == nil {
		return snap
	}

	if ov.Currency != "" {
		snap.Currency = ov.Currency
	}
	snap.RateCNY = rateOrDefault(ov.ExchangeRates, "CNY", 7.2)
	snap.RateEUR = rateOrDefault(ov.ExchangeRates, "EUR", 0.92)
	snap.RateJPY = rateOrDefault(ov.ExchangeRates, "JPY", 152.0)

	costVal, _ := strconv.ParseFloat(ov.Summary.TotalCost, 64)
	snap.TokensText = fmtCompactTokens(ov.Summary.RealTotalTokens)
	snap.InOutText = fmt.Sprintf("In %s · Out %s", fmtCompactTokens(ov.Summary.TotalInputTokens), fmtCompactTokens(ov.Summary.TotalOutputTokens))
	snap.CostText = fmtWidgetCost(costVal, snap.Currency, ov.ExchangeRates)
	snap.RequestsText = fmt.Sprintf("%d", ov.Summary.TotalRequests)
	snap.CacheHitText = fmt.Sprintf("%.1f%%", ov.Summary.CacheHitRate*100)
	snap.SuccessText = fmt.Sprintf("%.1f%%", ov.Summary.SuccessRate)

	if len(ov.Models) > 0 {
		top := ov.Models[0]
		snap.TopModel = top.Model
		totalTok := ov.Summary.RealTotalTokens
		if totalTok > 0 {
			share := float64(top.TotalTokens) / float64(totalTok)
			if share > 1 {
				share = 1
			}
			snap.TopModelShare = share
		}
		snap.TopModelMeta = fmt.Sprintf("%s tok · %d req", fmtCompactTokens(top.TotalTokens), top.RequestCount)
	}

	// Keep up to the last 7 daily bars for clean compact & wide rendering.
	trends := ov.Trends
	if len(trends) > 7 {
		trends = trends[len(trends)-7:]
	}
	snap.Trends = make([]widget.TrendBar, 0, len(trends))
	for _, pt := range trends {
		c, _ := strconv.ParseFloat(pt.TotalCost, 64)
		lbl := pt.Date
		if len(lbl) >= 10 {
			lbl = lbl[5:10]
		}
		snap.Trends = append(snap.Trends, widget.TrendBar{
			Label:    lbl,
			Tokens:   int64(pt.TotalTokens),
			CostVal:  c,
			Requests: int64(pt.RequestCount),
		})
	}

	ts := conn.LastSyncAt
	if ov.GeneratedAt > ts {
		ts = ov.GeneratedAt
	}
	if ts <= 0 {
		ts = time.Now().UnixMilli()
	}
	snap.UpdatedAtMs = ts
	snap.UpdatedText = formatUpdatedClock(ts)
	return snap
}

func (s *Service) currentWidgetSnapshotLocked() widget.Snapshot {
	host := s.activeHostLocked()
	var token string
	if host != nil {
		token = s.tokenLocked(*host)
	}
	ws := s.state.Settings.NormalizedWidget()
	var ov *model.UsageOverview
	if host != nil {
		ov = s.usageCache[usageKey(host.DeviceID, ws.Range, ws.AppType)]
		if ov == nil && s.state.WidgetUsage != nil && s.state.WidgetUsageKey == widgetCacheKey(host.DeviceID, ws) {
			ov = s.state.WidgetUsage
		}
		if ov == nil {
			// Fallback to any cached overview for the active device so widgets don't look blank.
			for k, v := range s.usageCache {
				if k.deviceID == host.DeviceID && v != nil {
					ov = v
					break
				}
			}
		}
	}
	return BuildWidgetSnapshot(s.conn, host, token, s.state.Settings, ov)
}

func (s *Service) pushWidgetSnapshot() {
	if s.widgetBridge == nil {
		return
	}
	s.mu.RLock()
	snap := s.currentWidgetSnapshotLocked()
	bridge := s.widgetBridge
	s.mu.RUnlock()
	go func() {
		_ = bridge.Sync(snap)
	}()
}

func (s *Service) fetchWidgetUsage(session context.Context, deviceID string, c *client.Client) {
	s.mu.RLock()
	ws := s.state.Settings.NormalizedWidget()
	key := usageKey(deviceID, ws.Range, ws.AppType)
	s.mu.RUnlock()
	_ = s.fetchUsage(session, session, c, key)
}

func (s *Service) CanPinWidget() bool {
	if s.widgetBridge == nil {
		return false
	}
	return s.widgetBridge.CanPin()
}

func (s *Service) RequestPinWidget(kind string) (bool, error) {
	if s.widgetBridge == nil {
		return false, nil
	}
	if kind != "wide" {
		kind = "compact"
	}
	return s.widgetBridge.RequestPin(kind)
}

func (s *Service) SyncWidget(ctx context.Context) error {
	s.mu.RLock()
	deviceID, c, clientErr := s.activeClientLocked()
	session := s.session
	ws := s.state.Settings.NormalizedWidget()
	s.mu.RUnlock()

	var fetchErr error
	if clientErr == nil {
		fetchErr = s.fetchUsage(ctx, session, c, usageKey(deviceID, ws.Range, ws.AppType))
	}
	if s.widgetBridge != nil {
		s.mu.RLock()
		snap := s.currentWidgetSnapshotLocked()
		bridge := s.widgetBridge
		s.mu.RUnlock()
		if err := bridge.Sync(snap); err != nil {
			return err
		}
	}
	return fetchErr
}

func widgetRangeLabel(rng model.UsageRangePreset) string {
	switch rng {
	case model.RangeToday:
		return i18n.T("今日")
	case model.Range24h:
		return i18n.T("24h")
	case model.Range14d:
		return i18n.T("14天")
	case model.Range30d:
		return i18n.T("30天")
	case model.RangeAll:
		return i18n.T("全部")
	default:
		return i18n.T("7天")
	}
}

func widgetAppLabel(appType string) string {
	switch strings.ToLower(strings.TrimSpace(appType)) {
	case "", "all":
		return i18n.T("全部")
	case "claude":
		return "Claude"
	case "claude-desktop":
		return "Claude Desk"
	case "codex":
		return "Codex"
	case "gemini":
		return "Gemini"
	case "grokbuild":
		return "Grok"
	case "opencode":
		return "OpenCode"
	case "openclaw":
		return "OpenClaw"
	case "hermes":
		return "Hermes"
	case "pi":
		return "Pi"
	case "mcode":
		return "MiniMax"
	case "kimi":
		return "Kimi"
	case "dsh":
		return "DSH"
	case "qoder":
		return "Qoder"
	case "agy":
		return "Antigravity"
	case "omp":
		return "Oh My Pi"
	case "copilot":
		return "Copilot"
	case "workbuddy":
		return "WorkBuddy"
	case "codebuddy":
		return "CodeBuddy"
	case "zcode":
		return "ZCode"
	case "stepcode":
		return "Step Code"
	default:
		return appType
	}
}

func fmtCompactTokens(n uint64) string {
	switch {
	case n >= 1_000_000_000:
		return fmt.Sprintf("%.2fB", float64(n)/1e9)
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 10_000:
		return fmt.Sprintf("%.0fK", float64(n)/1e3)
	case n >= 1_000:
		return fmt.Sprintf("%.1fK", float64(n)/1e3)
	default:
		return fmt.Sprintf("%d", n)
	}
}

func rateOrDefault(rates map[string]float64, code string, fallback float64) float64 {
	if rates != nil {
		if r, ok := rates[code]; ok && r > 0 {
			return r
		}
	}
	return fallback
}

func fmtWidgetCost(usd float64, currency string, rates map[string]float64) string {
	rate := 1.0
	sym := "$"
	switch currency {
	case "CNY":
		rate = rateOrDefault(rates, "CNY", 7.2)
		sym = "¥"
	case "EUR":
		rate = rateOrDefault(rates, "EUR", 0.92)
		sym = "€"
	case "JPY":
		rate = rateOrDefault(rates, "JPY", 152.0)
		sym = "¥"
	}
	v := usd * rate
	if currency == "JPY" {
		return fmt.Sprintf("%s%.0f", sym, v)
	}
	if v >= 100 {
		return fmt.Sprintf("%s%.1f", sym, v)
	}
	if v >= 1 {
		return fmt.Sprintf("%s%.2f", sym, v)
	}
	if v >= 0.01 {
		return fmt.Sprintf("%s%.3f", sym, v)
	}
	return fmt.Sprintf("%s%.4f", sym, v)
}

func formatUpdatedClock(ms int64) string {
	if ms <= 0 {
		return "—"
	}
	return time.UnixMilli(ms).Format("15:04")
}
