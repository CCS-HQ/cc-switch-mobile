package app

import (
	"context"

	"ccswitch-mobile/internal/model"
)

// Topic identifies which slice of UI state changed.
type Topic uint8

const (
	TopicConnection Topic = iota
	TopicHosts
	TopicAuth
	TopicUsage
	TopicSettings
	TopicTailnet
)

// API is the contract between the MyGo portrait UI and the real/fake backend.
type API interface {
	Connection() model.ConnectionState
	PairedHosts() []model.PairedHost
	DiscoveredHosts() []model.DiscoveredHost
	Scanning() bool
	AuthOverview() *model.AuthOverview
	AccountAvatar(target, accountID, avatarURL string) []byte
	UsageOverview(rng model.UsageRangePreset, appType string) *model.UsageOverview
	Settings() model.AppSettings
	TailnetStatus() model.TailnetStatus

	ScanLAN(ctx context.Context) ([]model.DiscoveredHost, error)
	Pair(ctx context.Context, hosts []string, pin string) (model.PairedHost, error)
	PairInvite(ctx context.Context, inv model.PairingInvite, pin string) (model.PairedHost, error)
	HandlePairingURI(ctx context.Context, raw string) (model.PairingInvite, bool, error)
	ConnectHost(ctx context.Context, deviceID string) error
	UnpairHost(deviceID string) error

	RefreshAuth(ctx context.Context, target, accountID string) error
	LoadUsage(ctx context.Context, rng model.UsageRangePreset, appType string) error
	SaveSettings(s model.AppSettings) error
	SaveNetworkSettings(net model.NetworkSettings, authKey *string) error
	ConnectTailnet(ctx context.Context) error
	LogoutTailnet(ctx context.Context) error

	CanPinWidget() bool
	RequestPinWidget(kind string) (bool, error)
	SyncWidget(ctx context.Context) error

	SetBackground(bg bool)
	Resumed()
	NetworkChanged()
	Subscribe(fn func(Topic)) func()
	Close()
}
