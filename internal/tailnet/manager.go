package tailnet

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"tailscale.com/tsnet"

	"ccswitch-mobile/internal/model"
)

// Manager owns an embedded userspace Tailscale (`tsnet`) node used purely as a
// fallback transport when both LAN and custom UDP P2P hole-punching fail.
type Manager struct {
	mu      sync.Mutex
	dataDir string
	srv     *tsnet.Server
	cfgKey  string
	status  model.TailnetStatus
	onState func(model.TailnetStatus)
	closed  bool
}

func NewManager(dataDir string, onState func(model.TailnetStatus)) *Manager {
	return &Manager{
		dataDir: dataDir,
		onState: onState,
		status: model.TailnetStatus{
			Status: "disabled",
		},
	}
}

func (m *Manager) Status() model.TailnetStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

func (m *Manager) setStatus(next model.TailnetStatus) {
	m.mu.Lock()
	m.status = next
	cb := m.onState
	m.mu.Unlock()
	if cb != nil {
		cb(next)
	}
}

func sanitizeHostname(name string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
		if b.Len() >= 48 {
			break
		}
	}
	out := strings.TrimRight(b.String(), "-")
	if out == "" {
		return "cc-switch-mobile"
	}
	return out
}

// EnsureStarted lazily brings up the embedded tsnet node with the given configuration.
func (m *Manager) EnsureStarted(ctx context.Context, hostname, controlURL, authKey string) (*tsnet.Server, error) {
	key := strings.TrimSpace(hostname) + "|" + strings.TrimSpace(controlURL) + "|" + strings.TrimSpace(authKey)

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, context.Canceled
	}
	if m.srv != nil && m.cfgKey == key {
		srv := m.srv
		m.mu.Unlock()
		return srv, nil
	}
	prev := m.srv
	m.srv = nil
	m.cfgKey = ""
	m.mu.Unlock()

	if prev != nil {
		_ = prev.Close()
	}

	dir := filepath.Join(m.dataDir, "tsnet")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		st := model.TailnetStatus{
			Status:     "error",
			HasAuthKey: strings.TrimSpace(authKey) != "",
			LastError:  err.Error(),
		}
		m.setStatus(st)
		return nil, err
	}

	logf := func(string, ...any) {}
	if os.Getenv("CCSWITCH_TSNET_DEBUG") == "1" {
		logf = nil // tsnet uses default log.Printf when nil
	}

	srv := &tsnet.Server{
		Dir:        dir,
		Hostname:   sanitizeHostname(hostname),
		ControlURL: strings.TrimSpace(controlURL),
		AuthKey:    strings.TrimSpace(authKey),
		Ephemeral:  false,
		Logf:       logf,
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		_ = srv.Close()
		return nil, context.Canceled
	}
	m.srv = srv
	m.cfgKey = key
	m.status = model.TailnetStatus{
		Status:     "starting",
		HasAuthKey: strings.TrimSpace(authKey) != "",
	}
	cb := m.onState
	stSnap := m.status
	m.mu.Unlock()
	if cb != nil {
		cb(stSnap)
	}

	if err := srv.Start(); err != nil {
		m.setStatus(model.TailnetStatus{
			Status:     "error",
			HasAuthKey: strings.TrimSpace(authKey) != "",
			LastError:  err.Error(),
		})
		return nil, err
	}

	go m.pollStatus(srv, strings.TrimSpace(authKey) != "")
	return srv, nil
}

func (m *Manager) pollStatus(srv *tsnet.Server, hasAuthKey bool) {
	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()
	for range 40 {
		m.mu.Lock()
		stillActive := !m.closed && m.srv == srv
		m.mu.Unlock()
		if !stillActive {
			return
		}
		lc, err := srv.LocalClient()
		if err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		st, err := lc.StatusWithoutPeers(ctx)
		cancel()
		if err != nil {
			continue
		}
		var ip string
		if len(st.TailscaleIPs) > 0 {
			ip = st.TailscaleIPs[0].String()
		}
		switch st.BackendState {
		case "Running":
			m.setStatus(model.TailnetStatus{
				Status:     "running",
				IP:         ip,
				HasAuthKey: hasAuthKey,
			})
			return
		case "NeedsLogin":
			m.setStatus(model.TailnetStatus{
				Status:     "needs_login",
				IP:         ip,
				LoginURL:   st.AuthURL,
				HasAuthKey: hasAuthKey,
			})
		default:
			m.setStatus(model.TailnetStatus{
				Status:     "starting",
				IP:         ip,
				LoginURL:   st.AuthURL,
				HasAuthKey: hasAuthKey,
			})
		}
		<-ticker.C
	}
}

// Connect starts the node and waits up to ctx for it to reach Running state.
func (m *Manager) Connect(ctx context.Context, hostname, controlURL, authKey string) error {
	srv, err := m.EnsureStarted(ctx, hostname, controlURL, authKey)
	if err != nil {
		return err
	}
	st, err := srv.Up(ctx)
	if err != nil {
		// Check if interactive login URL is available.
		if lc, lerr := srv.LocalClient(); lerr == nil {
			sctx, scancel := context.WithTimeout(context.Background(), 2*time.Second)
			if cur, serr := lc.StatusWithoutPeers(sctx); serr == nil && cur.AuthURL != "" {
				m.setStatus(model.TailnetStatus{
					Status:     "needs_login",
					LoginURL:   cur.AuthURL,
					HasAuthKey: strings.TrimSpace(authKey) != "",
				})
				scancel()
				return err
			}
			scancel()
		}
		m.setStatus(model.TailnetStatus{
			Status:     "error",
			HasAuthKey: strings.TrimSpace(authKey) != "",
			LastError:  err.Error(),
		})
		return err
	}
	var ip string
	if len(st.TailscaleIPs) > 0 {
		ip = st.TailscaleIPs[0].String()
	}
	m.setStatus(model.TailnetStatus{
		Status:     "running",
		IP:         ip,
		HasAuthKey: strings.TrimSpace(authKey) != "",
	})
	return nil
}

// DialContext dials addr through the embedded userspace Tailscale netstack.
func (m *Manager) DialContext(ctx context.Context, hostname, controlURL, authKey, network, addr string) (net.Conn, error) {
	srv, err := m.EnsureStarted(ctx, hostname, controlURL, authKey)
	if err != nil {
		return nil, err
	}
	if _, err := srv.Up(ctx); err != nil {
		return nil, err
	}
	return srv.Dial(ctx, network, addr)
}

// Logout stops the embedded node, logs out if active, and wipes saved node state.
func (m *Manager) Logout(ctx context.Context) error {
	m.mu.Lock()
	srv := m.srv
	m.srv = nil
	m.cfgKey = ""
	m.mu.Unlock()

	if srv != nil {
		if lc, err := srv.LocalClient(); err == nil {
			lctx, cancel := context.WithTimeout(ctx, 4*time.Second)
			_ = lc.Logout(lctx)
			cancel()
		}
		_ = srv.Close()
	}
	_ = os.RemoveAll(filepath.Join(m.dataDir, "tsnet"))
	m.setStatus(model.TailnetStatus{Status: "disabled"})
	return nil
}

// Close shuts down the embedded node without deleting persisted node identity.
func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	srv := m.srv
	m.srv = nil
	m.cfgKey = ""
	m.mu.Unlock()
	if srv != nil {
		_ = srv.Close()
	}
}

// RequireEnabled returns a consistent error when tailnet fallback is disabled.
var ErrDisabled = errors.New("built-in Tailscale fallback is disabled")
