// Package widget bridges usage statistics snapshots to native Android/iOS home screen widgets.
package widget

// Bridge pushes cached usage snapshots to the platform's home screen widgets
// and exposes launcher pinning capabilities.
//
//mygo:native
type Bridge interface {
	// Sync persists snap locally and refreshes all active home screen widgets.
	Sync(snap Snapshot) error
	// CanPin reports whether the platform launcher supports programmatic widget pinning.
	CanPin() bool
	// RequestPin asks the launcher to pin the widget variant ("compact" or "wide").
	RequestPin(kind string) (bool, error)
}

// TrendBar represents a single daily bar rendered in the widget sparkline.
type TrendBar struct {
	Label    string
	Tokens   int64
	CostVal  float64
	Requests int64
}

// Snapshot is the self-contained, preformatted payload persisted for home screen widgets.
// It also carries the read-only LAN endpoint details so Android can perform background
// refreshes without launching the main UI process.
type Snapshot struct {
	Paired        bool
	Online        bool
	DeviceName    string
	RangePreset   string
	RangeLabel    string
	AppType       string
	AppLabel      string
	Metric        string
	Appearance    string
	Lang          string
	TokensText    string
	InOutText     string
	CostText      string
	RequestsText  string
	CacheHitText  string
	SuccessText   string
	TopModel      string
	TopModelShare float64
	TopModelMeta  string
	UpdatedText   string
	UpdatedAtMs   int64
	Currency      string
	RateCNY       float64
	RateEUR       float64
	RateJPY       float64
	EndpointHost  string
	KnownHosts    []string
	AuthToken     string
	Trends        []TrendBar
}
