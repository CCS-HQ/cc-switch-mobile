package view

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"ccswitch-mobile/internal/app"
	"ccswitch-mobile/internal/i18n"
	"ccswitch-mobile/internal/model"
	"ccswitch-mobile/internal/view/devices"
	"ccswitch-mobile/internal/view/kit"
	"ccswitch-mobile/internal/view/quotas"
	"ccswitch-mobile/internal/view/theme"
	"ccswitch-mobile/internal/view/usage"
)

type Tab uint8

const (
	TabQuotas Tab = iota
	TabUsage
	TabDevices
)

// Shell is the pure-phone portrait application shell.
type Shell struct {
	api         app.API
	win         *mygo.Window
	tab         Tab
	tabDir      float32
	quotasPage  *quotas.Page
	usagePage   *usage.Page
	devicesPage *devices.Page
	scrolls     map[Tab]*ui.ScrollState
	refreshes   map[Tab]*ui.RefreshState
	showHosts   bool
	unsub       func()

	mu         sync.Mutex
	pending    []func()
	closed     bool
	toastTimer *time.Timer
	toastMsg   string
	toastErr   bool
	toastUntil time.Time
	appearance string
}

// NormalizeAppearance normalizes any persisted appearance value to "light", "dark", or "system".
func NormalizeAppearance(mode string) string {
	switch mode {
	case "light":
		return "light"
	case "dark":
		return "dark"
	default:
		return "system"
	}
}

// ApplyMyGoThemeSource updates the process-wide MyGo appearance source.
func ApplyMyGoThemeSource(mode string) {
	switch NormalizeAppearance(mode) {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

func appearanceIcon(mode string) string {
	switch NormalizeAppearance(mode) {
	case "light":
		return "sun"
	case "dark":
		return "moon"
	default:
		return "theme-auto"
	}
}

func appearanceLabel(mode string) string {
	switch NormalizeAppearance(mode) {
	case "light":
		return i18n.T("日间")
	case "dark":
		return i18n.T("夜间")
	default:
		return i18n.T("跟随系统")
	}
}

func nextAppearance(mode string) string {
	switch NormalizeAppearance(mode) {
	case "system":
		return "light"
	case "light":
		return "dark"
	default:
		return "system"
	}
}

func New(api app.API) *Shell {
	s := &Shell{
		api:        api,
		tab:        TabQuotas,
		tabDir:     1,
		scrolls:    map[Tab]*ui.ScrollState{},
		refreshes:  map[Tab]*ui.RefreshState{},
		appearance: NormalizeAppearance(api.Settings().Appearance),
	}
	s.quotasPage = quotas.New(api, func() { s.setTab(TabDevices) }, s.ShowToast)
	s.usagePage = usage.New(api, func() { s.setTab(TabDevices) }, s.ShowToast)
	s.devicesPage = devices.New(api, func() { s.setTab(TabQuotas) }, s.ShowToast)
	s.unsub = api.Subscribe(func(app.Topic) {
		s.Redraw()
	})
	return s
}

func (s *Shell) Attach(win *mygo.Window) {
	s.mu.Lock()
	s.win = win
	s.mu.Unlock()
	s.Redraw()
}

func (s *Shell) Close() {
	s.mu.Lock()
	s.closed = true
	s.win = nil
	s.pending = nil
	if s.toastTimer != nil {
		s.toastTimer.Stop()
	}
	s.mu.Unlock()
	if s.unsub != nil {
		s.unsub()
	}
}

func (s *Shell) switchTab(next Tab) {
	if next != s.tab {
		if next > s.tab {
			s.tabDir = 1
		} else {
			s.tabDir = -1
		}
		s.tab = next
	}
}

func (s *Shell) SetTab(t Tab) {
	s.switchTab(t)
	s.Redraw()
}

func (s *Shell) setTab(t Tab) {
	s.switchTab(t)
	if t == TabDevices && !s.api.Scanning() && len(s.api.DiscoveredHosts()) == 0 {
		s.devicesPage.Scan(s.run)
	}
	s.Redraw()
}

func (s *Shell) SetForceDark(dark bool) {
	if dark {
		s.appearance = "dark"
	} else {
		s.appearance = "light"
	}
	s.Redraw()
}

func (s *Shell) Appearance() string {
	return NormalizeAppearance(s.appearance)
}

func (s *Shell) SetAppearance(mode string) {
	s.appearance = NormalizeAppearance(mode)
	if mygo.App.IsReady() {
		ApplyMyGoThemeSource(s.appearance)
	}
	s.Redraw()
}

func (s *Shell) cycleAppearance() {
	next := nextAppearance(s.appearance)
	st := s.api.Settings()
	st.Appearance = next
	if err := s.api.SaveSettings(st); err != nil {
		s.ShowToast(err.Error(), true)
		return
	}
	s.SetAppearance(next)
	s.ShowToast(i18n.Tf("外观：%s", appearanceLabel(next)), false)
}

func (s *Shell) DevicesPage() *devices.Page { return s.devicesPage }
func (s *Shell) UsagePage() *usage.Page     { return s.usagePage }

func (s *Shell) OpenPairingLink(raw string) {
	if u, err := url.Parse(strings.TrimSpace(raw)); err == nil &&
		strings.EqualFold(u.Scheme, "ccswitch-mobile") &&
		(strings.EqualFold(u.Host, "open") || strings.EqualFold(strings.Trim(u.Path, "/"), "open")) {
		switch strings.ToLower(u.Query().Get("tab")) {
		case "usage":
			s.setTab(TabUsage)
			s.usagePage.Reload(s.run)
		case "quotas":
			s.setTab(TabQuotas)
		case "devices":
			s.setTab(TabDevices)
		}
		return
	}
	var inv model.PairingInvite
	var paired bool
	s.run(func() error {
		var err error
		inv, paired, err = s.api.HandlePairingURI(context.Background(), raw)
		return err
	}, func(err error) {
		s.switchTab(TabDevices)
		switch {
		case err != nil:
			s.ShowToast(err.Error(), true)
		case paired:
			s.ShowToast(i18n.T("配对成功"), false)
			s.switchTab(TabQuotas)
		default:
			s.devicesPage.OpenPINForInvite(inv)
		}
	})
}

func (s *Shell) ShowToast(msg string, isErr bool) {
	s.mu.Lock()
	s.toastMsg = msg
	s.toastErr = isErr
	const duration = 2600 * time.Millisecond
	s.toastUntil = time.Now().Add(duration)
	if s.toastTimer != nil {
		s.toastTimer.Stop()
	}
	s.toastTimer = time.AfterFunc(duration, s.Redraw)
	s.mu.Unlock()
	s.Redraw()
}

func (s *Shell) Redraw() {
	s.mu.Lock()
	win := s.win
	s.mu.Unlock()
	if win != nil {
		win.Update(func() {})
	}
}

func (s *Shell) run(work func() error, done func(error)) {
	go func() {
		err := work()
		s.mu.Lock()
		if !s.closed {
			s.pending = append(s.pending, func() {
				if done != nil {
					done(err)
				} else if err != nil && !errors.Is(err, context.Canceled) {
					s.ShowToast(err.Error(), true)
				}
			})
		}
		s.mu.Unlock()
		s.Redraw()
	}()
}

func (s *Shell) scrollState(t Tab) *ui.ScrollState {
	st := s.scrolls[t]
	if st == nil {
		st = &ui.ScrollState{}
		s.scrolls[t] = st
	}
	return st
}

func (s *Shell) refreshState(t Tab) *ui.RefreshState {
	rs := s.refreshes[t]
	if rs == nil {
		rs = &ui.RefreshState{}
		s.refreshes[t] = rs
	}
	return rs
}

func (s *Shell) triggerTabRefresh(t Tab, rs *ui.RefreshState) {
	done := func(err error) {
		rs.Refreshing = false
		if err != nil && !errors.Is(err, context.Canceled) {
			s.ShowToast(err.Error(), true)
		} else if t == TabQuotas {
			s.ShowToast(i18n.T("已刷新额度"), false)
		}
	}
	switch t {
	case TabQuotas:
		s.run(func() error { return s.api.RefreshAuth(context.Background(), "", "") }, done)
	case TabUsage:
		rng, appType := s.usagePage.CurrentFilter()
		s.run(func() error {
			if appType != "all" {
				_ = s.api.LoadUsage(context.Background(), rng, "all")
			}
			return s.api.LoadUsage(context.Background(), rng, appType)
		}, done)
	case TabDevices:
		s.run(func() error {
			_, err := s.api.ScanLAN(context.Background())
			return err
		}, done)
	}
}

func (s *Shell) View(c *ui.Context) {
	// Apply completions before rendering, including links opened before Attach.
	s.mu.Lock()
	pending := s.pending
	s.pending = nil
	s.mu.Unlock()
	for _, fn := range pending {
		fn()
	}
	switch NormalizeAppearance(s.appearance) {
	case "dark":
		c.SetTheme(ui.DarkTheme()) // design-ok: test/user appearance override
	case "light":
		c.SetTheme(ui.LightTheme()) // design-ok: test/user appearance override
	}
	theme.ApplyTheme(c)
	k := theme.Tokens(c)
	_, _, bottom, _ := c.SafeArea()

	root := ui.Column(c.Key("root")).
		Fill().
		Background(k.Bg)

	root.Children(func() {
		st := s.scrollState(s.tab)
		rs := s.refreshState(s.tab)

		// Top safe-area header with scroll-aware bottom divider
		s.header(c, st.Y > 2)

		// Direction-aware sliding portrait content stage with pull-to-refresh
		stage := ui.Box(c.Key("stage")).
			Grow(1).
			MinHeight(0).
			Clip().
			ChildExit(ui.Motion{X: -20 * s.tabDir, Opacity: 0})
		stage.Children(func() {
			activeTab := s.tab
			scroll := ui.Scroll(c.Key("scroll:" + tabName(activeTab))).
				TrackScroll(st).
				Absolute().
				Fill().
				Scrollbars(false).
				Transition(theme.PageStageTransition(s.tabDir))
			if scroll.PullToRefresh(rs) {
				s.triggerTabRefresh(activeTab, rs)
			}
			scroll.Children(func() {
				ui.Column(c).Padding(4, theme.PagePad, 24, theme.PagePad).Gap(theme.CardGap).Children(func() {
					switch activeTab {
					case TabQuotas:
						s.quotasPage.View(c, s.run)
					case TabUsage:
						s.usagePage.View(c, s.run)
					case TabDevices:
						s.devicesPage.View(c, s.run)
					}
				})
			})
		})

		// Bottom 3-tab navigation bar with centered sliding capsule indicator
		s.bottomBar(c, bottom)

		// Overlays
		if s.showHosts {
			s.hostSwitcherSheet(c)
		}
		s.usagePage.Overlay(c, s.run)
		s.devicesPage.Overlay(c, s.run)
		s.toastOverlay(c)
	})
}

func (s *Shell) header(c *ui.Context, scrolled bool) {
	k := theme.Tokens(c)
	title := i18n.T("额度")
	switch s.tab {
	case TabUsage:
		title = i18n.T("用量")
	case TabDevices:
		title = i18n.T("设备")
	}

	bar := ui.Row(c.Key("topbar")).
		Padding(2, theme.PagePad, 4, theme.PagePad).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Gap(8).
		Shrink(0)
	if scrolled {
		bar.InsetShadow(0, -1, 0, 0, k.Hair)
	}
	bar.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
			ui.Box(c).
				Size(8, 8).
				Radius(theme.RadiusFull).
				LinearGradient(theme.LinearGrad(k.Accent, k.AccentEnd, 135)).
				Shrink(0)
			theme.Text(c, theme.TextTitle, title).
				SingleLine().
				Role(ui.RoleHeading).
				Level(1).
				ContentTransition(ui.ContentTransition{Animation: &theme.FastColor})
		})
		ui.Row(c).AlignItems(ui.Center).Gap(0).Shrink(1).MinWidth(0).Children(func() {
			kit.HostPill(c, s.api.Connection(), func() {
				if len(s.api.PairedHosts()) > 0 {
					s.showHosts = true
				} else {
					s.setTab(TabDevices)
				}
			}).Margin(0, 4, 0, 0)
			switch s.tab {
			case TabQuotas:
				kit.SurfaceIconButton(c, "refresh", i18n.T("刷新"), func() {
					s.quotasPage.RefreshAll(s.run)
				})
			case TabUsage:
				kit.SurfaceIconButton(c, "widget", i18n.T("桌面小组件"), func() {
					s.usagePage.OpenWidgetStudio()
				})
				kit.SurfaceIconButton(c, "refresh", i18n.T("刷新"), func() {
					s.usagePage.Reload(s.run)
				})
			}
			kit.SurfaceIconButton(c, appearanceIcon(s.appearance), i18n.T("外观"), s.cycleAppearance)
		})
	})
}

func (s *Shell) bottomBar(c *ui.Context, safeBottom float32) {
	k := theme.Tokens(c)
	navBottom := safeBottom
	if navBottom > 120 {
		navBottom = 0
	}
	bar := ui.Row(c.Key("tabbar")).
		Background(k.Card).
		Padding(8, 12, 8+navBottom, 12).
		Margin(0, 0, -navBottom, 0).
		AlignItems(ui.Center).
		Shrink(0).
		Role(ui.RoleTabList)
	theme.ElevateBottomBar(c, bar)
	bar.Children(func() {
		items := []struct {
			tab   Tab
			label string
			icon  string
		}{
			{TabQuotas, i18n.T("额度"), "gauge"},
			{TabUsage, i18n.T("用量"), "chart"},
			{TabDevices, i18n.T("设备"), "radar"},
		}
		for _, it := range items {
			active := s.tab == it.tab
			fg := k.Muted
			weight := 500
			target := float32(0)
			if active {
				fg = k.AccentText
				weight = 600
				target = 1
			}
			btn := ui.ButtonBase(c.Key("tab:" + it.icon)).
				Grow(1).
				Basis(0).
				Height(52).
				Column().
				AlignItems(ui.Center).
				Justify(ui.Center).
				Gap(3).
				Cursor(ui.CursorPointer).
				Role(ui.RoleTab).
				Label(it.label)
			actAnim := btn.AnimateTo("tab-act", target, theme.SpringSnappy)
			pressed := btn.Pressed()
			theme.PressScale(btn, pressed, 0.94)
			btn.Children(func() {
				// Centered 56x28 capsule indicator drawn behind the active icon.
				pillWrap := ui.Box(c).Size(56, 28).Center()
				if actAnim > 0.01 {
					a := actAnim
					if a > 1 {
						a = 1
					}
					pillWrap.Draw(func(pt *ui.Painter, r ui.Rect) {
						w := r.W * (0.72 + 0.28*a)
						x := r.X + (r.W-w)/2
						col := k.AccentSoft
						col.A = uint8(float32(col.A) * a)
						pt.Fill(ui.Rect{X: x, Y: r.Y, W: w, H: r.H}, col, r.H/2)
					})
				}
				pillWrap.Children(func() {
					ui.Icon(c, kit.IconSVG(it.icon)).Size(theme.BarIconSize, theme.BarIconSize).TextColor(fg)
				})
				theme.Text(c, theme.TextTabBar, it.label).TextColor(fg).FontWeight(weight).SingleLine()
			})
			if btn.Clicked() {
				s.setTab(it.tab)
			}
		}
	})
}

func (s *Shell) hostSwitcherSheet(c *ui.Context) {
	k := theme.Tokens(c)
	conn := s.api.Connection()
	kit.BottomSheet(c, i18n.T("选择连接设备"), func() {
		s.showHosts = false
	}, func() {
		for _, h := range s.api.PairedHosts() {
			active := h.DeviceID == conn.DeviceID
			bg := k.Track
			border := k.Hair
			if active {
				bg = k.AccentSoft
				border = k.Accent
			}
			row := ui.ButtonBase(c.Key("sw:" + h.DeviceID)).
				Row().
				AlignItems(ui.Center).
				Justify(ui.SpaceBetween).
				Padding(12).
				Radius(theme.RadiusInner).
				Background(bg).
				Border(1, border).
				Cursor(ui.CursorPointer).
				Label(h.DeviceName)
			theme.PressScale(row, row.Pressed(), 0.98)
			id := h.DeviceID
			row.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(10).Shrink(1).MinWidth(0).Children(func() {
					iconBg, iconFg := k.Card, k.Nav
					if active {
						iconBg, iconFg = k.Card, k.AccentText
					}
					kit.IconBox(c, "laptop", 34, 17, theme.RadiusField, iconBg, iconFg)
					ui.Column(c).Gap(2).Shrink(1).MinWidth(0).Children(func() {
						theme.Text(c, theme.TextBodyStrong, h.DeviceName).SingleLine()
						theme.Num(c, theme.TextMini, h.Host).TextColor(k.Muted).SingleLine()
					})
				})
				if active {
					kit.Badge(c, i18n.T("当前连接"), kit.BadgeOk)
				}
			})
			if row.Clicked() {
				s.showHosts = false
				s.run(func() error {
					return s.api.ConnectHost(context.Background(), id)
				}, nil)
			}
		}
		kit.SecondaryButton(c, i18n.T("重新扫描"), "radar", func() {
			s.showHosts = false
			s.switchTab(TabDevices)
			s.devicesPage.Scan(s.run)
		})
	})
}

func (s *Shell) toastOverlay(c *ui.Context) {
	s.mu.Lock()
	msg, isErr, until := s.toastMsg, s.toastErr, s.toastUntil
	s.mu.Unlock()
	if msg == "" || time.Now().After(until) {
		return
	}
	k := theme.Tokens(c)
	bg, fg, icon := k.Toast, k.OnToast, "check"
	if isErr {
		bg, fg, icon = k.Bad, k.OnAccent, "alert"
	}
	ui.Row(c.Key("toast")).
		Absolute().
		Left(theme.PagePad).
		Right(theme.PagePad).
		Bottom(theme.BottomBarH + 16).
		Justify(ui.Center).
		IgnoreInput(true).
		Children(func() {
			box := ui.Row(c.Key("toast:pill")).
				Background(bg).
				Radius(theme.RadiusFull).
				Padding(9, 16).
				AlignItems(ui.Center).
				Gap(7).
				Transition(theme.ToastTransition())
			theme.Elevate(c, box, theme.ElevPopup)
			box.Children(func() {
				ui.Icon(c, kit.IconSVG(icon)).Size(14, 14).TextColor(fg)
				theme.Text(c, theme.TextCaption, msg).TextColor(fg).FontWeight(500).SingleLine()
			})
		})
}

func tabName(t Tab) string {
	switch t {
	case TabQuotas:
		return "quotas"
	case TabUsage:
		return "usage"
	default:
		return "devices"
	}
}
