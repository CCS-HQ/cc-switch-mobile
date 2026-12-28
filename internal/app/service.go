package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"ccswitch-mobile/internal/client"
	"ccswitch-mobile/internal/discovery"
	"ccswitch-mobile/internal/model"
	"ccswitch-mobile/internal/widget"
)

type persistedState struct {
	Settings       model.AppSettings              `json:"settings"`
	ActiveDeviceID string                         `json:"activeDeviceId,omitempty"`
	PairedHosts    []model.PairedHost             `json:"pairedHosts,omitempty"`
	AuthCache      map[string]*model.AuthOverview `json:"authCache,omitempty"`
	WidgetUsage    *model.UsageOverview           `json:"widgetUsage,omitempty"`
	WidgetUsageKey string                         `json:"widgetUsageKey,omitempty"`
}

// Service manages paired hosts, LAN discovery, SSE sync, and local offline cache.
type Service struct {
	mu            sync.RWMutex
	pairMu        sync.Mutex // serialize credential changes without holding mu across OS prompts
	tokens        map[string]string
	statePath     string
	stateReadErr  error
	state         persistedState
	conn          model.ConnectionState
	discovered    []model.DiscoveredHost
	scanning      bool
	usageCache     map[usageFilter]*model.UsageOverview
	avatarDir      string
	avatarMem      map[string][]byte
	avatarDiskMiss map[string]bool
	avatarInflight map[string]bool
	avatarFailed   map[string]time.Time
	avatarSem      chan struct{}
	selectedRange  model.UsageRangePreset
	selectedApp   string
	background    bool
	session       context.Context
	cancel        context.CancelFunc
	subs          map[int]func(Topic)
	nextSubID     int
	closed        bool
	secretGet     func(key string) (string, error)
	secretSet     func(key, val string) error
	secretDelete  func(key string) error
	widgetBridge  widget.Bridge
}

// Options configures Service storage and optional OS keychain hooks.
type Options struct {
	DataDir      string
	SecretGet    func(key string) (string, error)
	SecretSet    func(key, val string) error
	SecretDelete func(key string) error
}

func DefaultDataDir() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "cc-switch-mobile")
}

func NewService(opts Options) *Service {
	dir := opts.DataDir
	if dir == "" {
		dir = DefaultDataDir()
	}
	s := &Service{
		statePath:      filepath.Join(dir, "state.json"),
		avatarDir:      filepath.Join(dir, "avatars"),
		tokens:         make(map[string]string),
		usageCache:     map[usageFilter]*model.UsageOverview{},
		avatarMem:      map[string][]byte{},
		avatarDiskMiss: map[string]bool{},
		avatarInflight: map[string]bool{},
		avatarFailed:   map[string]time.Time{},
		avatarSem:      make(chan struct{}, 4),
		selectedRange:  model.Range7d,
		selectedApp:   "all",
		subs:          map[int]func(Topic){},
		secretGet:     opts.SecretGet,
		secretSet:     opts.SecretSet,
		secretDelete:  opts.SecretDelete,
		conn: model.ConnectionState{
			Status: "disconnected",
		},
	}
	s.session, s.cancel = context.WithCancel(context.Background())
	if bridge, err := widget.NewBridge(); err == nil {
		s.widgetBridge = bridge
	}
	s.loadLocked()
	s.ensureIdentityLocked()
	if host := s.activeHostLocked(); host != nil {
		ws := s.state.Settings.NormalizedWidget()
		if s.state.WidgetUsage != nil && s.state.WidgetUsageKey == widgetCacheKey(host.DeviceID, ws) {
			s.usageCache[usageKey(host.DeviceID, ws.Range, ws.AppType)] = s.state.WidgetUsage
		}
		s.conn = model.ConnectionState{
			Status:     "offline",
			DeviceID:   host.DeviceID,
			DeviceName: host.DeviceName,
			Host:       host.Host,
			HasCache:   s.state.AuthCache[host.DeviceID] != nil,
		}
		s.reconnectLocked()
	}
	s.pushWidgetSnapshot()
	go func() {
		_, _ = s.ScanLAN(context.Background())
	}()
	return s
}

func (s *Service) loadLocked() {
	raw, err := os.ReadFile(s.statePath)
	if err == nil {
		var saved *persistedState
		err = json.Unmarshal(raw, &saved)
		if err == nil && saved == nil {
			err = errors.New("empty saved state")
		}
		if err == nil {
			s.state = *saved
		}
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		// Never overwrite a file we could not fully read or decode.
		s.stateReadErr = fmt.Errorf("read saved state: %w", err)
	}
	if s.state.AuthCache == nil {
		s.state.AuthCache = map[string]*model.AuthOverview{}
	}
	if s.state.Settings.Appearance == "" {
		s.state.Settings.Appearance = "system"
	}
	// Only migrate a legacy token after the OS has confirmed the write.
	migrated := false
	for i := range s.state.PairedHosts {
		h := &s.state.PairedHosts[i]
		key := "token:" + h.DeviceID
		if h.Token != "" && s.secretGet != nil && s.secretSet != nil {
			if err := s.secretSet(key, h.Token); err == nil {
				s.tokens[h.DeviceID] = h.Token
				h.Token = ""
				migrated = true
			}
		} else if h.Token == "" && s.secretGet != nil {
			if token, err := s.secretGet(key); err == nil {
				s.tokens[h.DeviceID] = token
			}
		}
	}
	if migrated {
		_ = s.saveLocked()
	}
}

func (s *Service) tokenLocked(h model.PairedHost) string {
	if h.Token != "" {
		return h.Token
	}
	return s.tokens[h.DeviceID]
}

func (s *Service) ensureIdentityLocked() {
	dirty := false
	if s.state.Settings.ClientID == "" {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		s.state.Settings.ClientID = "mobile-" + hex.EncodeToString(b)
		dirty = true
	}
	if s.state.Settings.ClientName == "" {
		if h, err := os.Hostname(); err == nil && h != "" {
			s.state.Settings.ClientName = h
		} else {
			s.state.Settings.ClientName = "CC Switch Mobile"
		}
		dirty = true
	}
	if dirty {
		s.saveLocked()
	}
}

func (s *Service) saveLocked() error {
	if s.stateReadErr != nil {
		return s.stateReadErr
	}
	dir := filepath.Dir(s.statePath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "state-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(data)
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.statePath)
}

func (s *Service) emit(topics ...Topic) {
	s.mu.RLock()
	fns := make([]func(Topic), 0, len(s.subs))
	for _, fn := range s.subs {
		fns = append(fns, fn)
	}
	s.mu.RUnlock()
	for _, fn := range fns {
		for _, t := range topics {
			fn(t)
		}
	}
}

func (s *Service) Subscribe(fn func(Topic)) func() {
	s.mu.Lock()
	id := s.nextSubID
	s.nextSubID++
	s.subs[id] = fn
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.subs, id)
		s.mu.Unlock()
	}
}

func (s *Service) Connection() model.ConnectionState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.conn
}

func (s *Service) PairedHosts() []model.PairedHost {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.PairedHost, len(s.state.PairedHosts))
	copy(out, s.state.PairedHosts)
	for i := range out {
		out[i].KnownHosts = slices.Clone(out[i].KnownHosts)
		out[i].Token = ""
	}
	return out
}

func (s *Service) DiscoveredHosts() []model.DiscoveredHost {
	s.mu.RLock()
	defer s.mu.RUnlock()
	paired := map[string]model.PairedHost{}
	for _, h := range s.state.PairedHosts {
		paired[h.DeviceID] = h
	}
	out := make([]model.DiscoveredHost, len(s.discovered))
	copy(out, s.discovered)
	for i := range out {
		h, ok := paired[out[i].DeviceID]
		out[i].Paired = ok && (h.Host == out[i].Host || slices.Contains(h.KnownHosts, out[i].Host))
	}
	return out
}

func (s *Service) Scanning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.scanning
}

func (s *Service) AuthOverview() *model.AuthOverview {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.state.ActiveDeviceID == "" {
		return nil
	}
	return s.state.AuthCache[s.state.ActiveDeviceID]
}

func (s *Service) UsageOverview(rng model.UsageRangePreset, appType string) *model.UsageOverview {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.state.ActiveDeviceID == "" {
		return nil
	}
	return s.usageCache[usageKey(s.state.ActiveDeviceID, rng, appType)]
}

func (s *Service) Settings() model.AppSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.Settings
}

func (s *Service) SaveSettings(next model.AppSettings) error {
	s.mu.Lock()
	if next.ClientID == "" {
		next.ClientID = s.state.Settings.ClientID
	}
	previous := s.state.Settings
	s.state.Settings = next
	if err := s.saveLocked(); err != nil {
		s.state.Settings = previous
		s.mu.Unlock()
		return err
	}
	widgetChanged := previous.NormalizedWidget() != next.NormalizedWidget()
	s.mu.Unlock()
	s.emit(TopicSettings)
	s.pushWidgetSnapshot()
	if widgetChanged {
		s.mu.RLock()
		deviceID, c, err := s.activeClientLocked()
		session := s.session
		s.mu.RUnlock()
		if err == nil {
			go s.fetchWidgetUsage(session, deviceID, c)
		}
	}
	return nil
}

func (s *Service) activeHostLocked() *model.PairedHost {
	for i := range s.state.PairedHosts {
		if s.state.PairedHosts[i].DeviceID == s.state.ActiveDeviceID {
			return &s.state.PairedHosts[i]
		}
	}
	if len(s.state.PairedHosts) > 0 {
		s.state.ActiveDeviceID = s.state.PairedHosts[0].DeviceID
		return &s.state.PairedHosts[0]
	}
	return nil
}

func (s *Service) ScanLAN(ctx context.Context) ([]model.DiscoveredHost, error) {
	s.mu.Lock()
	if s.scanning || s.closed {
		s.mu.Unlock()
		return s.DiscoveredHosts(), nil
	}
	s.scanning = true
	hints := make([]string, 0, len(s.state.PairedHosts)*2)
	for _, h := range s.state.PairedHosts {
		if h.Host != "" {
			hints = append(hints, h.Host)
		}
		hints = append(hints, h.KnownHosts...)
	}
	s.mu.Unlock()
	s.emit(TopicHosts)

	var foundMu sync.Mutex
	foundByID := map[string]model.DiscoveredHost{}
	hosts, err := discovery.ScanLANStream(ctx, []int{discovery.DefaultPort}, hints, func(h model.DiscoveredHost) {
		foundMu.Lock()
		prev, exists := foundByID[h.DeviceID]
		if !exists || (!strings.HasPrefix(h.Host, "127.") && strings.HasPrefix(prev.Host, "127.")) {
			foundByID[h.DeviceID] = h
		}
		snapshot := make([]model.DiscoveredHost, 0, len(foundByID))
		for _, item := range foundByID {
			snapshot = append(snapshot, item)
		}
		foundMu.Unlock()

		slices.SortFunc(snapshot, func(a, b model.DiscoveredHost) int {
			if a.DeviceName != b.DeviceName {
				return strings.Compare(a.DeviceName, b.DeviceName)
			}
			return strings.Compare(a.Host, b.Host)
		})

		s.mu.Lock()
		if !s.closed {
			s.discovered = snapshot
		}
		s.mu.Unlock()
		s.emit(TopicHosts)
	})

	s.mu.Lock()
	s.scanning = false
	if err == nil && !s.closed {
		// Discovery is informational. Only pairing can authorize new addresses.
		s.discovered = hosts
	}
	s.mu.Unlock()
	s.emit(TopicHosts)
	return s.DiscoveredHosts(), err
}

func (s *Service) Pair(ctx context.Context, hosts []string, pin string) (model.PairedHost, error) {
	return s.pair(ctx, hosts, pin, "")
}

func (s *Service) pair(ctx context.Context, hosts []string, pin, expectedID string) (model.PairedHost, error) {
	if len(hosts) == 0 {
		return model.PairedHost{}, errors.New("no host address provided")
	}
	if len(pin) != 6 || strings.Trim(pin, "0123456789") != "" {
		return model.PairedHost{}, errors.New("expected a six-digit pairing code")
	}
	s.mu.RLock()
	if s.closed {
		s.mu.RUnlock()
		return model.PairedHost{}, context.Canceled
	}
	if s.stateReadErr != nil {
		s.mu.RUnlock()
		return model.PairedHost{}, s.stateReadErr
	}
	clientID := s.state.Settings.ClientID
	clientName := s.state.Settings.ClientName
	s.mu.RUnlock()

	var lastErr error
	for _, host := range hosts {
		if err := ctx.Err(); err != nil {
			return model.PairedHost{}, err
		}
		c := client.New(host, "")
		resp, err := c.Pair(ctx, model.PairRequest{
			PIN:        pin,
			ClientID:   clientID,
			ClientName: clientName,
			Platform:   runtime.GOOS,
		})
		if err != nil {
			lastErr = err
			continue
		}
		if strings.TrimSpace(resp.DeviceID) == "" || strings.TrimSpace(resp.Token) == "" ||
			(expectedID != "" && resp.DeviceID != expectedID) {
			lastErr = errors.New("invalid pairing response or device ID mismatch")
			continue
		}
		now := time.Now().UnixMilli()
		paired := model.PairedHost{
			DeviceID:   resp.DeviceID,
			DeviceName: resp.DeviceName,
			Platform:   resp.Platform,
			AppVersion: resp.AppVersion,
			Host:       host,
			KnownHosts: slices.Clone(hosts),
			Token:      resp.Token,
			PairedAt:   now,
			LastSeenAt: now,
		}
		session, err := s.savePair(ctx, paired)
		if err != nil {
			return model.PairedHost{}, err
		}
		s.emit(TopicHosts)
		_ = s.connect(ctx, paired.DeviceID, session)
		paired.KnownHosts = slices.Clone(paired.KnownHosts)
		paired.Token = ""
		return paired, nil
	}
	if lastErr == nil {
		lastErr = errors.New("pairing failed")
	}
	return model.PairedHost{}, lastErr
}

func (s *Service) savePair(ctx context.Context, paired model.PairedHost) (context.Context, error) {
	s.pairMu.Lock()
	defer s.pairMu.Unlock()
	id, token := paired.DeviceID, paired.Token
	key := "token:" + id
	s.mu.RLock()
	previousToken := s.tokens[id]
	closed := s.closed
	s.mu.RUnlock()
	if closed || ctx.Err() != nil {
		return nil, context.Canceled
	}
	if s.secretSet != nil {
		if s.secretGet == nil {
			return nil, errors.New("missing credential store reader")
		}
		if err := s.secretSet(key, token); err != nil {
			return nil, fmt.Errorf("save pairing credential: %w", err)
		}
		paired.Token = ""
	}

	s.mu.Lock()
	prev := s.state
	hosts := []model.PairedHost{paired}
	for _, h := range prev.PairedHosts {
		if h.DeviceID != id {
			hosts = append(hosts, h)
		}
	}
	s.state.PairedHosts, s.state.ActiveDeviceID = hosts, id
	var err error
	if s.closed || ctx.Err() != nil {
		err = context.Canceled
	} else {
		err = s.saveLocked()
	}
	if err != nil {
		s.state = prev
		s.mu.Unlock()
		if s.secretSet != nil {
			if previousToken != "" {
				err = errors.Join(err, s.secretSet(key, previousToken))
			} else if s.secretDelete != nil {
				err = errors.Join(err, s.secretDelete(key))
			}
		}
		return nil, err
	}
	if s.secretSet != nil {
		s.tokens[id] = token
	}
	session := s.newSessionLocked()
	s.mu.Unlock()
	return session, nil
}

// HandlePairingURI parses a DeepLink/QR URI. When it carries a 6-digit PIN it
// immediately attempts pairing and returns paired=true on success.
func (s *Service) HandlePairingURI(ctx context.Context, raw string) (model.PairingInvite, bool, error) {
	invite, err := discovery.ParsePairingURI(raw)
	if err != nil {
		return invite, false, err
	}
	if len(invite.PIN) == 6 {
		_, err := s.pair(ctx, invite.Hosts, invite.PIN, invite.DeviceID)
		return invite, err == nil, err
	}
	return invite, false, nil
}

// Every device selection gets a new lifetime, even when reconnecting to the
// same ID. A response from an earlier lifetime cannot update the new one.
func (s *Service) newSessionLocked() context.Context {
	s.cancel()
	s.session, s.cancel = context.WithCancel(context.Background())
	return s.session
}

func (s *Service) reconnectLocked() {
	if s.closed || s.background || s.state.ActiveDeviceID == "" {
		return
	}
	id, session := s.state.ActiveDeviceID, s.newSessionLocked()
	go func() { _ = s.connect(context.Background(), id, session) }()
}

func (s *Service) ConnectHost(ctx context.Context, deviceID string) error {
	return s.connect(ctx, deviceID, nil)
}

func (s *Service) connect(ctx context.Context, deviceID string, session context.Context) error {
	s.mu.Lock()
	if s.closed || s.background || (session != nil && session.Err() != nil) {
		s.mu.Unlock()
		return context.Canceled
	}
	var target *model.PairedHost
	for i := range s.state.PairedHosts {
		if s.state.PairedHosts[i].DeviceID == deviceID {
			cp := s.state.PairedHosts[i]
			cp.Token = s.tokenLocked(cp)
			target = &cp
			s.state.ActiveDeviceID = deviceID
			break
		}
	}
	if target == nil {
		s.mu.Unlock()
		return fmt.Errorf("host %s not found", deviceID)
	}
	if session == nil {
		session = s.newSessionLocked()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(session, cancel)
	defer stop()
	hasCache := s.state.AuthCache[deviceID] != nil
	s.conn = model.ConnectionState{
		Status:     "connecting",
		DeviceID:   target.DeviceID,
		DeviceName: target.DeviceName,
		Host:       target.Host,
		HasCache:   hasCache,
	}
	s.saveLocked()
	s.mu.Unlock()
	s.emit(TopicConnection, TopicAuth, TopicUsage)

	candidates := append([]string{target.Host}, target.KnownHosts...)
	seen := map[string]bool{}
	var chosenHost string
	var chosenClient *client.Client
	var info model.InfoResponse
	var lat int64
	lastErr := errors.New("no usable host address")
	if target.Token == "" {
		lastErr = errors.New("pairing credential unavailable")
		candidates = nil
	}

	for _, h := range candidates {
		if ctx.Err() != nil {
			lastErr = ctx.Err()
			break
		}
		if h == "" || seen[h] {
			continue
		}
		seen[h] = true
		c := client.New(h, target.Token)
		got, l, err := c.GetInfo(ctx)
		if err != nil {
			lastErr = err
			if errors.Is(err, client.ErrUnauthorized) {
				break
			}
			continue
		}
		if got.DeviceID != deviceID {
			lastErr = errors.New("connected device does not match paired device")
			continue
		}
		chosenHost = h
		chosenClient = c
		info = got
		lat = l
		break
	}

	s.mu.Lock()
	if session.Err() != nil {
		s.mu.Unlock()
		return context.Canceled
	}
	if chosenClient == nil {
		s.cancel()
		s.conn.Status = "offline"
		s.conn.LastError = lastErr.Error()
		s.mu.Unlock()
		s.emit(TopicConnection)
		s.pushWidgetSnapshot()
		return lastErr
	}

	now := time.Now().UnixMilli()
	for i := range s.state.PairedHosts {
		h := &s.state.PairedHosts[i]
		if h.DeviceID == deviceID {
			h.Host, h.DeviceName, h.AppVersion, h.LastSeenAt = chosenHost, info.DeviceName, info.AppVersion, now
		}
	}
	s.conn = model.ConnectionState{
		Status: "online", DeviceID: deviceID, DeviceName: info.DeviceName,
		Host: chosenHost, LatencyMs: lat, LastSyncAt: now, HasCache: s.state.AuthCache[deviceID] != nil,
	}
	ws := s.state.Settings.NormalizedWidget()
	needWidgetFetch := ws.Range != s.selectedRange || ws.AppType != s.selectedApp
	s.saveLocked()
	s.mu.Unlock()
	s.emit(TopicConnection, TopicHosts)
	s.pushWidgetSnapshot()

	go s.fetchAuth(session, deviceID, chosenClient)
	go s.fetchSelectedUsage(session, deviceID, chosenClient)
	if needWidgetFetch {
		go s.fetchWidgetUsage(session, deviceID, chosenClient)
	}
	go s.streamEvents(session, deviceID, chosenClient)
	return nil
}

func (s *Service) streamEvents(ctx context.Context, deviceID string, c *client.Client) {
	backoff := 2 * time.Second
	for ctx.Err() == nil {
		err := c.SubscribeEvents(ctx, func(evt model.PushEvent) {
			switch evt.Kind {
			case "auth_updated":
				s.fetchAuth(ctx, deviceID, c)
			case "usage_updated":
				s.fetchSelectedUsage(ctx, deviceID, c)
			}
		})
		s.mu.Lock()
		if ctx.Err() != nil {
			s.mu.Unlock()
			return
		}
		s.conn.Status = "offline"
		if err != nil {
			s.conn.LastError = err.Error()
		}
		s.mu.Unlock()
		s.emit(TopicConnection)
		s.pushWidgetSnapshot()
		if errors.Is(err, client.ErrUnauthorized) {
			return
		}

		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			info, lat, err := c.GetInfo(ctx)
			if errors.Is(err, client.ErrUnauthorized) || (err == nil && info.DeviceID != deviceID) {
				return
			}
			if err != nil {
				backoff = min(backoff*2, 20*time.Second)
				continue
			}
			backoff = 2 * time.Second
			s.mu.Lock()
			if ctx.Err() != nil {
				s.mu.Unlock()
				return
			}
			s.conn.Status = "online"
			s.conn.LatencyMs = lat
			s.conn.LastError = ""
			s.mu.Unlock()
			s.emit(TopicConnection)
			s.pushWidgetSnapshot()
			// Updates may have been missed while the stream was down.
			go s.fetchAuth(ctx, deviceID, c)
			go s.fetchSelectedUsage(ctx, deviceID, c)
			break
		}
	}
}

func (s *Service) UnpairHost(deviceID string) error {
	s.pairMu.Lock()
	s.mu.Lock()
	prev := s.state
	next := make([]model.PairedHost, 0, len(prev.PairedHosts))
	for _, h := range prev.PairedHosts {
		if h.DeviceID != deviceID {
			next = append(next, h)
		}
	}
	s.state.PairedHosts = next
	s.state.AuthCache = maps.Clone(prev.AuthCache)
	delete(s.state.AuthCache, deviceID)
	active := prev.ActiveDeviceID == deviceID
	if active {
		s.state.ActiveDeviceID = ""
		if len(next) > 0 {
			s.state.ActiveDeviceID = next[0].DeviceID
		}
	}
	if err := s.saveLocked(); err != nil {
		s.state = prev
		s.mu.Unlock()
		s.pairMu.Unlock()
		return err
	}
	delete(s.tokens, deviceID)
	s.purgeDeviceAvatarsLocked(deviceID)
	maps.DeleteFunc(s.usageCache, func(key usageFilter, _ *model.UsageOverview) bool { return key.deviceID == deviceID })
	if strings.HasPrefix(s.state.WidgetUsageKey, deviceID+"|") {
		s.state.WidgetUsage = nil
		s.state.WidgetUsageKey = ""
		_ = s.saveLocked()
	}
	if active {
		s.cancel()
		s.conn = model.ConnectionState{Status: "disconnected"}
		if len(next) > 0 {
			h := next[0]
			s.conn = model.ConnectionState{Status: "offline", DeviceID: h.DeviceID, DeviceName: h.DeviceName, Host: h.Host, HasCache: s.state.AuthCache[h.DeviceID] != nil}
			s.reconnectLocked()
		}
	}
	s.mu.Unlock()
	var err error
	if s.secretDelete != nil {
		err = s.secretDelete("token:" + deviceID)
	}
	s.pairMu.Unlock()
	s.emit(TopicHosts, TopicConnection, TopicAuth, TopicUsage)
	s.pushWidgetSnapshot()
	return err
}

func (s *Service) activeClientLocked() (string, *client.Client, error) {
	if s.closed || s.background {
		return "", nil, context.Canceled
	}
	if s.session.Err() != nil || s.conn.Status == "connecting" {
		return "", nil, errors.New("please reconnect to the paired device")
	}
	for _, h := range s.state.PairedHosts {
		if h.DeviceID == s.state.ActiveDeviceID {
			token := s.tokenLocked(h)
			if token == "" {
				return "", nil, errors.New("pairing credential unavailable")
			}
			return h.DeviceID, client.New(h.Host, token), nil
		}
	}
	return "", nil, errors.New("no paired host connected")
}

func (s *Service) fetchAuth(session context.Context, deviceID string, c *client.Client) {
	if ov, err := c.GetAuthOverview(session); err == nil {
		if err := s.storeAuth(session, deviceID, ov); err == nil {
			s.prefetchAvatars(session, deviceID, c, ov)
		}
	}
}

func (s *Service) RefreshAuth(ctx context.Context, target, accountID string) error {
	s.mu.RLock()
	deviceID, c, err := s.activeClientLocked()
	session := s.session
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	ov, err := c.RefreshAuth(ctx, target, accountID)
	if err != nil {
		return err
	}
	if err := s.storeAuth(session, deviceID, ov); err != nil {
		return err
	}
	s.prefetchAvatars(session, deviceID, c, ov)
	return nil
}

func (s *Service) storeAuth(session context.Context, deviceID string, ov model.AuthOverview) error {
	s.mu.Lock()
	if session.Err() != nil {
		s.mu.Unlock()
		return context.Canceled
	}
	if prev := s.state.AuthCache[deviceID]; prev != nil && prev.GeneratedAt > ov.GeneratedAt {
		s.mu.Unlock()
		return nil
	}
	s.state.AuthCache[deviceID] = &ov
	s.conn.LastSyncAt = time.Now().UnixMilli()
	s.conn.HasCache = true
	s.saveLocked()
	s.mu.Unlock()
	s.emit(TopicAuth, TopicConnection)
	return nil
}

func (s *Service) fetchSelectedUsage(session context.Context, deviceID string, c *client.Client) {
	s.mu.RLock()
	key := usageKey(deviceID, s.selectedRange, s.selectedApp)
	s.mu.RUnlock()
	_ = s.fetchUsage(session, session, c, key)
}

func (s *Service) LoadUsage(ctx context.Context, rng model.UsageRangePreset, appType string) error {
	s.mu.Lock()
	deviceID, c, err := s.activeClientLocked()
	session := s.session
	if err == nil {
		s.selectedRange, s.selectedApp = rng, appType
	}
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return s.fetchUsage(ctx, session, c, usageKey(deviceID, rng, appType))
}

func (s *Service) fetchUsage(ctx, session context.Context, c *client.Client, key usageFilter) error {
	start, end := ResolveRange(key.rng)
	ov, err := c.GetUsageOverview(ctx, start, end, key.appType)
	if err != nil {
		return err
	}
	s.mu.Lock()
	if session.Err() != nil {
		s.mu.Unlock()
		return context.Canceled
	}
	if prev := s.usageCache[key]; prev != nil && prev.GeneratedAt > ov.GeneratedAt {
		s.mu.Unlock()
		return nil
	}
	s.usageCache[key] = &ov
	s.conn.LastSyncAt = time.Now().UnixMilli()
	ws := s.state.Settings.NormalizedWidget()
	if key.rng == ws.Range && key.appType == ws.AppType {
		cp := ov
		s.state.WidgetUsage = &cp
		s.state.WidgetUsageKey = widgetCacheKey(key.deviceID, ws)
		_ = s.saveLocked()
	}
	s.mu.Unlock()
	s.emit(TopicUsage, TopicConnection)
	s.pushWidgetSnapshot()
	return nil
}

func (s *Service) SetBackground(bg bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.background = bg
	if bg {
		s.cancel()
	}
}

func (s *Service) Resumed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reconnectLocked()
}

func (s *Service) NetworkChanged() {
	s.Resumed()
}

func (s *Service) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.cancel()
}

type usageFilter struct {
	deviceID string
	rng      model.UsageRangePreset
	appType  string
}

func usageKey(deviceID string, rng model.UsageRangePreset, appType string) usageFilter {
	if appType == "" {
		appType = "all"
	}
	return usageFilter{deviceID, rng, appType}
}

// ResolveRange converts a UsageRangePreset into unix timestamp bounds (seconds).
func ResolveRange(rng model.UsageRangePreset) (int64, int64) {
	now := time.Now()
	end := now.Unix()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch rng {
	case model.RangeToday:
		return today.Unix(), end
	case model.Range24h:
		return now.Add(-24 * time.Hour).Unix(), end
	case model.Range7d:
		return today.AddDate(0, 0, -6).Unix(), end
	case model.Range14d:
		return today.AddDate(0, 0, -13).Unix(), end
	case model.Range30d:
		return today.AddDate(0, 0, -29).Unix(), end
	case model.RangeAll:
		return 0, end
	default:
		return today.AddDate(0, 0, -6).Unix(), end
	}
}
