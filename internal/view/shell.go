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
	quotasPage  *quotas.Page
	usagePage   *usage.Page
	devicesPage *devices.Page
	scrolls     map[Tab]*ui.ScrollState
	showHosts   bool
	unsub       func()

	mu         sync.Mutex
	pending    []func()
	closed     bool
	toastTimer *time.Timer
	toastMsg   string
	toastErr   bool
	toastUntil time.Time
	forceDark  *bool
}

func New(api app.API) *Shell {
	s := &Shell{
		api:     api,
		tab:     TabQuotas,
		scrolls: map[Tab]*ui.ScrollState{},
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

func (s *Shell) SetTab(t Tab) {
	s.tab = t
	s.Redraw()
}

func (s *Shell) setTab(t Tab) {
	s.tab = t
	if t == TabDevices && !s.api.Scanning() && len(s.api.DiscoveredHosts()) == 0 {
		s.devicesPage.Scan(s.run)
	}
	s.Redraw()
}

func (s *Shell) SetForceDark(dark bool) {
	s.forceDark = &dark
	s.Redraw()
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
		s.tab = TabDevices
		switch {
		case err != nil:
			s.ShowToast(err.Error(), true)
		case paired:
			s.ShowToast(i18n.T("配对成功"), false)
			s.tab = TabQuotas
		default:
			s.devicesPage.OpenPINFor(inv.DeviceName, inv.Hosts)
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

func (s *Shell) View(c *ui.Context) {
	// Apply completions before rendering, including links opened before Attach.
	s.mu.Lock()
	pending := s.pending
	s.pending = nil
	s.mu.Unlock()
	for _, fn := range pending {
		fn()
	}
	if s.forceDark != nil {
		base := ui.LightTheme() // design-ok: test/user appearance override
		if *s.forceDark {
			base = ui.DarkTheme() // design-ok: test/user appearance override
		}
		c.SetTheme(base)
	}
	theme.ApplyTheme(c)
	k := theme.Tokens(c)
	top, right, bottom, left := c.SafeArea()

	root := ui.Column(c.Key("root")).
		Fill().
		Background(k.Bg).
		Padding(top, right, 0, left)

	root.Children(func() {
		// Top safe-area header
		s.header(c)

		// Scrollable portrait content
		st := s.scrolls[s.tab]
		if st == nil {
			st = &ui.ScrollState{}
			s.scrolls[s.tab] = st
		}
		ui.Scroll(c.Key("scroll:" + tabName(s.tab))).TrackScroll(st).
			Grow(1).
			MinHeight(0).
			Children(func() {
				ui.Column(c).Padding(4, theme.PagePad, 24, theme.PagePad).Gap(theme.CardGap).Children(func() {
					switch s.tab {
					case TabQuotas:
						s.quotasPage.View(c, s.run)
					case TabUsage:
						s.usagePage.View(c, s.run)
					case TabDevices:
						s.devicesPage.View(c, s.run)
					}
				})
			})

		// Bottom 3-tab navigation bar
		s.bottomBar(c, bottom)

		// Overlays
		if s.showHosts {
			s.hostSwitcherSheet(c)
		}
		s.usagePage.Overlay(c, s.run)
		s.devicesPage.Overlay(c, s.run)
		s.toastOverlay(c, bottom)
	})
}

func (s *Shell) header(c *ui.Context) {
	title := i18n.T("额度")
	switch s.tab {
	case TabUsage:
		title = i18n.T("用量")
	case TabDevices:
		title = i18n.T("设备")
	}

	ui.Row(c.Key("topbar")).
		Padding(10, theme.PagePad, 8, theme.PagePad).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Gap(8).
		Shrink(0).
		Children(func() {
			theme.Text(c, theme.TextTitle, title).SingleLine().Role(ui.RoleHeading).Level(1)
			ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
				kit.HostPill(c, s.api.Connection(), func() {
					if len(s.api.PairedHosts()) > 0 {
						s.showHosts = true
					} else {
						s.setTab(TabDevices)
					}
				})
				switch s.tab {
				case TabQuotas:
					kit.IconButton(c, "refresh", i18n.T("刷新"), func() {
						s.quotasPage.RefreshAll(s.run)
					})
				case TabUsage:
					kit.IconButton(c, "widget", i18n.T("桌面小组件"), func() {
						s.usagePage.OpenWidgetStudio()
					})
					kit.IconButton(c, "refresh", i18n.T("刷新"), func() {
						s.usagePage.Reload(s.run)
					})
				case TabDevices:
					icon := "moon"
					if theme.Tokens(c).Dark {
						icon = "sun"
					}
					kit.IconButton(c, icon, i18n.T("外观"), func() {
						next := !theme.Tokens(c).Dark
						st := s.api.Settings()
						if next {
							st.Appearance = "dark"
						} else {
							st.Appearance = "light"
						}
						if err := s.api.SaveSettings(st); err != nil {
							s.ShowToast(err.Error(), true)
							return
						}
						s.forceDark = &next
					})
				}
			})
		})
}

func (s *Shell) bottomBar(c *ui.Context, safeBottom float32) {
	k := theme.Tokens(c)
	bar := ui.Row(c.Key("tabbar")).
		Background(k.Card).
		InsetShadow(0, 1, 0, 0, k.Hair).
		Padding(6, 12, 8+safeBottom, 12).
		AlignItems(ui.Center).
		Shrink(0).
		Role(ui.RoleTabList)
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
			if active {
				fg = k.AccentText
			}
			btn := ui.ButtonBase(c.Key("tab:" + it.icon)).
				Grow(1).
				Basis(0).
				Height(50).
				Radius(theme.RadiusInner).
				Column().
				AlignItems(ui.Center).
				Justify(ui.Center).
				Gap(3).
				Cursor(ui.CursorPointer).
				Role(ui.RoleTab).
				Label(it.label)
			if active {
				btn.Background(k.AccentSoft)
			}
			btn.Children(func() {
				ui.Icon(c, kit.IconSVG(it.icon)).Size(theme.BarIconSize, theme.BarIconSize).TextColor(fg)
				theme.Text(c, theme.TextTabBar, it.label).TextColor(fg).SingleLine()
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
			row := ui.ButtonBase(c.Key("sw:" + h.DeviceID)).
				Row().
				AlignItems(ui.Center).
				Justify(ui.SpaceBetween).
				Padding(12).
				Radius(theme.RadiusInner).
				Background(k.Track).
				Cursor(ui.CursorPointer).
				Label(h.DeviceName)
			if active {
				row.Background(k.AccentSoft)
			}
			id := h.DeviceID
			row.Children(func() {
				ui.Column(c).Gap(2).Children(func() {
					theme.Text(c, theme.TextBodyStrong, h.DeviceName)
					theme.Num(c, theme.TextMini, h.Host).TextColor(k.Muted)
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
			s.tab = TabDevices
			s.devicesPage.Scan(s.run)
		})
	})
}

func (s *Shell) toastOverlay(c *ui.Context, safeBottom float32) {
	s.mu.Lock()
	msg, isErr, until := s.toastMsg, s.toastErr, s.toastUntil
	s.mu.Unlock()
	if msg == "" || time.Now().After(until) {
		return
	}
	k := theme.Tokens(c)
	bg, fg := k.Toast, k.OnToast
	if isErr {
		bg, fg = k.Bad, k.OnAccent
	}
	ui.Row(c.Key("toast")).
		Absolute().
		Left(theme.PagePad).
		Right(theme.PagePad).
		Bottom(theme.BottomBarH + safeBottom + 16).
		Justify(ui.Center).
		Children(func() {
			box := ui.Box(c).
				Background(bg).
				Radius(theme.RadiusFull).
				Padding(10, 18)
			theme.Elevate(c, box, theme.ElevPopup)
			box.Children(func() {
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
