package model

// DiscoveredHost is a cc-switch desktop instance found on the LAN.
type DiscoveredHost struct {
	DeviceID    string `json:"deviceId"`
	DeviceName  string `json:"deviceName"`
	Platform    string `json:"platform"`
	AppVersion  string `json:"appVersion"`
	Host        string `json:"host"` // ip:port
	HTTPPort    int    `json:"httpPort"`
	PairingOpen bool   `json:"pairingOpen"`
	LatencyMs   int64  `json:"latencyMs"`
	Paired      bool   `json:"paired"`
}

// PairedHost is a saved desktop host paired with this phone.
type PairedHost struct {
	DeviceID      string   `json:"deviceId"`
	DeviceName    string   `json:"deviceName"`
	Platform      string   `json:"platform"`
	AppVersion    string   `json:"appVersion"`
	Host          string   `json:"host"` // preferred LAN ip:port (kept LAN-only for Android widgets)
	KnownHosts    []string `json:"knownHosts,omitempty"`
	RemoteCands   []string `json:"remoteCands,omitempty"`
	TailscaleHost string   `json:"tailscaleHost,omitempty"`
	P2PKey        string   `json:"p2pKey,omitempty"` // stored via secrets when available
	Token         string   `json:"token,omitempty"`  // stored via secrets when available
	PairedAt      int64    `json:"pairedAt"`
	LastSeenAt    int64    `json:"lastSeenAt,omitempty"`
}

// ConnectionState describes the live connection to the active desktop host.
type ConnectionState struct {
	Status     string `json:"status"` // "disconnected" | "connecting" | "online" | "offline"
	DeviceID   string `json:"deviceId,omitempty"`
	DeviceName string `json:"deviceName,omitempty"`
	Host       string `json:"host,omitempty"`
	Transport  string `json:"transport,omitempty"` // "lan" | "p2p" | "tailscale"
	LatencyMs  int64  `json:"latencyMs"`
	LastError  string `json:"lastError,omitempty"`
	LastSyncAt int64  `json:"lastSyncAt,omitempty"`
	HasCache   bool   `json:"hasCache"`
}

// PairingInvite is parsed from a ccswitch-mobile://pair?... URI or manual input.
type PairingInvite struct {
	DeviceID      string
	DeviceName    string
	Hosts         []string
	PIN           string
	DirectCands   []string
	P2PInviteKey  []byte
	TailscaleHost string
}

// PingResponse mirrors /api/v1/ping.
type PingResponse struct {
	DeviceID    string `json:"deviceId"`
	DeviceName  string `json:"deviceName"`
	Platform    string `json:"platform"`
	AppVersion  string `json:"appVersion"`
	HTTPPort    int    `json:"httpPort"`
	PairingOpen bool   `json:"pairingOpen"`
}

// PairRequest mirrors POST /api/v1/pair body.
type PairRequest struct {
	PIN        string `json:"pin"`
	ClientID   string `json:"clientId"`
	ClientName string `json:"clientName"`
	Platform   string `json:"platform"`
}

// PairResponse mirrors POST /api/v1/pair response.
type PairResponse struct {
	Token         string   `json:"token"`
	DeviceID      string   `json:"deviceId"`
	DeviceName    string   `json:"deviceName"`
	Platform      string   `json:"platform"`
	AppVersion    string   `json:"appVersion"`
	P2PKey        string   `json:"p2pKey,omitempty"`
	P2PCands      []string `json:"p2pCands,omitempty"`
	TailscaleHost string   `json:"tailscaleHost,omitempty"`
}

// InfoResponse mirrors GET /api/v1/info.
type InfoResponse struct {
	DeviceID      string   `json:"deviceId"`
	DeviceName    string   `json:"deviceName"`
	Platform      string   `json:"platform"`
	AppVersion    string   `json:"appVersion"`
	ServerTime    int64    `json:"serverTime"`
	QuotaDisplay  string   `json:"quotaDisplay"`
	ShowQuotaPace bool     `json:"showQuotaPace"`
	P2PCands      []string `json:"p2pCands,omitempty"`
	TailscaleHost string   `json:"tailscaleHost,omitempty"`
}

// AuthOverview mirrors GET /api/v1/auth/overview.
type AuthOverview struct {
	GeneratedAt   int64         `json:"generatedAt"`
	QuotaDisplay  string        `json:"quotaDisplay"` // "left" | "used"
	ShowQuotaPace bool          `json:"showQuotaPace"`
	ManualOnly    bool          `json:"manualOnly"`
	Refreshing    bool          `json:"refreshing"`
	Sections      []AuthSection `json:"sections"`
}

type AuthSection struct {
	Target   string        `json:"target"`
	Name     string        `json:"name"`
	Icon     string        `json:"icon"`
	Accounts []AuthAccount `json:"accounts"`
}

type AuthAccount struct {
	ID             string     `json:"id"`
	Login          string     `json:"login"`
	AvatarURL      string     `json:"avatarUrl,omitempty"`
	Badge          string     `json:"badge,omitempty"`
	Domain         string     `json:"domain"`
	IsDefault      bool       `json:"isDefault"`
	RequiresReauth bool       `json:"requiresReauth"`
	ExpiresAt      int64      `json:"expiresAt,omitempty"`
	QueriedAt      int64      `json:"queriedAt,omitempty"`
	QuotaStatus    string     `json:"quotaStatus"` // "ok" | "loading" | "idle" | "failed" | "note"
	Note           string     `json:"note,omitempty"`
	Error          string     `json:"error,omitempty"`
	Extras         []string   `json:"extras,omitempty"`
	Rows           []QuotaRow `json:"rows"`
}

type QuotaRow struct {
	Key           string   `json:"key"`
	Label         string   `json:"label"`
	UsedPercent   *float64 `json:"usedPercent,omitempty"`
	LeftPercent   *float64 `json:"leftPercent,omitempty"`
	ValueText     string   `json:"valueText,omitempty"`
	ResetsAt      string   `json:"resetsAt,omitempty"`
	WindowSeconds int64    `json:"windowSeconds,omitempty"`
	Warn          bool     `json:"warn"`
	Exhausted     bool     `json:"exhausted"`
}

// UsageRangePreset is a time filter on the Usage tab.
type UsageRangePreset string

const (
	RangeToday UsageRangePreset = "today"
	Range24h   UsageRangePreset = "24h"
	Range7d    UsageRangePreset = "7d"
	Range14d   UsageRangePreset = "14d"
	Range30d   UsageRangePreset = "30d"
	RangeAll   UsageRangePreset = "all"
)

// UsageOverview mirrors GET /api/v1/usage/overview.
type UsageOverview struct {
	GeneratedAt   int64              `json:"generatedAt"`
	FirstDate     string             `json:"firstDate,omitempty"`
	Currency      string             `json:"currency"`
	ExchangeRates map[string]float64 `json:"exchangeRates,omitempty"`
	Summary       UsageSummary       `json:"summary"`
	VisibleApps   []string           `json:"visibleApps,omitempty"`
	ByApp         []UsageSummaryApp  `json:"byApp"`
	Trends        []DailyTrend       `json:"trends"`
	Providers     []ProviderStat     `json:"providers"`
	Models        []ModelStat        `json:"models"`
	RecentLogs    []RequestLogEntry  `json:"recentLogs"`
}

type UsageSummary struct {
	TotalRequests            uint64  `json:"totalRequests"`
	TotalCost                string  `json:"totalCost"`
	TotalInputTokens         uint64  `json:"totalInputTokens"`
	TotalOutputTokens        uint64  `json:"totalOutputTokens"`
	TotalCacheCreationTokens uint64  `json:"totalCacheCreationTokens"`
	TotalCacheReadTokens     uint64  `json:"totalCacheReadTokens"`
	SuccessRate              float32 `json:"successRate"`
	RealTotalTokens          uint64  `json:"realTotalTokens"`
	CacheHitRate             float64 `json:"cacheHitRate"`
}

type UsageSummaryApp struct {
	AppType string       `json:"appType"`
	Summary UsageSummary `json:"summary"`
}

type DailyTrend struct {
	Date                     string `json:"date"`
	RequestCount             uint64 `json:"requestCount"`
	TotalCost                string `json:"totalCost"`
	TotalTokens              uint64 `json:"totalTokens"`
	TotalInputTokens         uint64 `json:"totalInputTokens"`
	TotalOutputTokens        uint64 `json:"totalOutputTokens"`
	TotalCacheCreationTokens uint64 `json:"totalCacheCreationTokens"`
	TotalCacheReadTokens     uint64 `json:"totalCacheReadTokens"`
}

type ProviderStat struct {
	ProviderID           string  `json:"providerId"`
	AppType              string  `json:"appType"`
	ProviderName         string  `json:"providerName"`
	RequestCount         uint64  `json:"requestCount"`
	TotalTokens          uint64  `json:"totalTokens"`
	TotalCost            string  `json:"totalCost"`
	SuccessRate          float32 `json:"successRate"`
	AvgLatencyMs         uint64  `json:"avgLatencyMs"`
	CacheReadTokens      uint64  `json:"cacheReadTokens"`
	CacheableInputTokens uint64  `json:"cacheableInputTokens"`
}

type ModelStat struct {
	Model                string  `json:"model"`
	RequestCount         uint64  `json:"requestCount"`
	TotalTokens          uint64  `json:"totalTokens"`
	TotalCost            string  `json:"totalCost"`
	AvgCostPerRequest    string  `json:"avgCostPerRequest"`
	SuccessRate          float32 `json:"successRate"`
	CacheReadTokens      uint64  `json:"cacheReadTokens"`
	CacheableInputTokens uint64  `json:"cacheableInputTokens"`
}

type RequestLogEntry struct {
	RequestID           string `json:"requestId"`
	AppType             string `json:"appType"`
	ProviderName        string `json:"providerName"`
	Model               string `json:"model"`
	StatusCode          int    `json:"statusCode"`
	LatencyMs           uint64 `json:"latencyMs"`
	InputTokens         uint32 `json:"inputTokens"`
	OutputTokens        uint32 `json:"outputTokens"`
	CacheCreationTokens uint32 `json:"cacheCreationTokens"`
	CacheReadTokens     uint32 `json:"cacheReadTokens"`
	TotalCostUSD        string `json:"totalCostUsd"`
	CreatedAt           int64  `json:"createdAt"`
	ErrorMessage        string `json:"errorMessage,omitempty"`
}

// PushEvent mirrors SSE `event: update` JSON payload.
type PushEvent struct {
	Kind string `json:"kind"` // "auth_updated" | "usage_updated" | "pairing_changed"
	TS   int64  `json:"ts"`
}

// WidgetSettings configures the Android/iOS home screen usage widgets.
type WidgetSettings struct {
	Range   UsageRangePreset `json:"range,omitempty"`   // "today" | "24h" | "7d" | "30d"
	AppType string           `json:"appType,omitempty"` // "all" or specific appType
	Metric  string           `json:"metric,omitempty"`  // "tokens" | "cost"
}

// NetworkSettings stores built-in Tailscale fallback settings.
// Zero-VPS STUN/DHT UDP P2P runs automatically with no server configuration.
type NetworkSettings struct {
	TailscaleEnabled    bool   `json:"tailscaleEnabled,omitempty"`
	TailscaleControlURL string `json:"tailscaleControlUrl,omitempty"`
}

// TailnetStatus describes the embedded userspace Tailscale (`tsnet`) node state.
type TailnetStatus struct {
	Status     string `json:"status"` // "disabled" | "starting" | "needs_login" | "running" | "error"
	IP         string `json:"ip,omitempty"`
	LoginURL   string `json:"loginUrl,omitempty"`
	HasAuthKey bool   `json:"hasAuthKey,omitempty"`
	LastError  string `json:"lastError,omitempty"`
}

// AppSettings stores mobile client preferences.
type AppSettings struct {
	Appearance string          `json:"appearance"` // "system" | "light" | "dark"
	Language   string          `json:"language"`   // "zh" | "en"
	ClientName string          `json:"clientName"`
	ClientID   string          `json:"clientId"`
	Widget     WidgetSettings  `json:"widget,omitempty"`
	Network    NetworkSettings `json:"network,omitempty"`
}

// NormalizedWidget returns widget settings populated with valid defaults.
func (s AppSettings) NormalizedWidget() WidgetSettings {
	ws := s.Widget
	switch ws.Range {
	case RangeToday, Range24h, Range7d, Range14d, Range30d, RangeAll:
	default:
		ws.Range = Range7d
	}
	if ws.AppType == "" {
		ws.AppType = "all"
	}
	if ws.Metric != "cost" {
		ws.Metric = "tokens"
	}
	return ws
}
