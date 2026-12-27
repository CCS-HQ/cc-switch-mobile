package devices

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"ccswitch-mobile/internal/app"
	"ccswitch-mobile/internal/discovery"
	"ccswitch-mobile/internal/i18n"
	"ccswitch-mobile/internal/model"
	"ccswitch-mobile/internal/scanner"
	"ccswitch-mobile/internal/view/kit"
	"ccswitch-mobile/internal/view/theme"
)

type sheetKind uint8

const (
	sheetNone sheetKind = iota
	sheetPIN
	sheetURI
	sheetManual
	sheetConfirmUnpair
)

// Page renders Tab 3: LAN discovery, 6-digit PIN pairing, QR/URI pairing, and paired hosts.
type Page struct {
	api         app.API
	onPaired    func()
	onToast     func(string, bool)
	sheet       sheetKind
	targetName  string
	targetID    string
	targetHosts []string
	pinText     string
	uriText     string
	manualHost  string
	sheetErr    string
	busy        bool
	cancelPair  context.CancelFunc
}

func New(api app.API, onPaired func(), onToast func(string, bool)) *Page {
	return &Page{
		api:      api,
		onPaired: onPaired,
		onToast:  onToast,
	}
}

func (p *Page) OpenPINFor(name string, hosts []string) {
	p.closePair()
	p.sheet = sheetPIN
	p.targetName = name
	p.targetHosts = hosts
	p.pinText = ""
	p.sheetErr = ""
}

func (p *Page) Scan(run kit.Runner) {
	run(func() error {
		_, err := p.api.ScanLAN(context.Background())
		return err
	}, nil)
}

func (p *Page) View(c *ui.Context, run kit.Runner) {
	k := theme.Tokens(c)
	paired := p.api.PairedHosts()
	discovered := p.api.DiscoveredHosts()
	conn := p.api.Connection()
	scanning := p.api.Scanning()

	// Action bar
	ui.Row(c).Gap(8).Wrap().Children(func() {
		scanLabel := i18n.T("重新扫描")
		if scanning {
			scanLabel = i18n.T("扫描中…")
		}
		kit.SecondaryButton(c, scanLabel, "radar", func() {
			p.Scan(run)
		})
		kit.SecondaryButton(c, i18n.T("扫码配对"), "qr", func() {
			p.openScanOrURI(run)
		})
		kit.SecondaryButton(c, i18n.T("手动添加"), "plus", func() {
			p.sheet = sheetManual
			p.manualHost = ""
			p.sheetErr = ""
		})
	})

	// Paired devices section
	ui.Column(c).Gap(8).Children(func() {
		theme.Text(c, theme.TextSection, i18n.T("已配对设备")).Padding(0, 4)
		if len(paired) == 0 {
			kit.Card(c).Children(func() {
				theme.Text(c, theme.TextCaption, i18n.T("尚未配对桌面端")).TextColor(k.Muted)
			})
		} else {
			for _, h := range paired {
				active := conn.DeviceID == h.DeviceID
				p.pairedCard(c, h, active, conn, run)
			}
		}
	})

	// Discovered hosts section
	ui.Column(c).Gap(8).Children(func() {
		theme.Text(c, theme.TextSection, i18n.T("局域网发现")).Padding(0, 4)
		if len(discovered) == 0 {
			kit.Card(c).AlignItems(ui.Center).Padding(24, 16).Gap(8).Children(func() {
				theme.Text(c, theme.TextBodyStrong, i18n.T("未发现运行中的 CC Switch"))
				theme.Text(c, theme.TextCaption, i18n.T("请确认手机与电脑在同一局域网，且电脑端已开启「连接手机端」。")).
					TextColor(k.Muted).TextAlign(ui.Center)
			})
		} else {
			for _, d := range discovered {
				p.discoveredCard(c, d)
			}
		}
	})
}

// Overlay renders active bottom sheets above the tab bar.
func (p *Page) Overlay(c *ui.Context, run kit.Runner) {
	switch p.sheet {
	case sheetPIN:
		p.pinSheet(c, run)
	case sheetURI:
		p.uriSheet(c, run)
	case sheetManual:
		p.manualSheet(c, run)
	case sheetConfirmUnpair:
		p.confirmUnpairSheet(c, run)
	}
}

func (p *Page) pairedCard(c *ui.Context, h model.PairedHost, active bool, conn model.ConnectionState, run kit.Runner) {
	k := theme.Tokens(c)
	kit.Card(c.Key("paired:" + h.DeviceID)).Gap(10).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Shrink(1).MinWidth(0).Children(func() {
				ui.Box(c).Size(36, 36).Radius(theme.RadiusInner).Background(k.Track).Center().Shrink(0).Children(func() {
					ui.Icon(c, kit.IconSVG("laptop")).Size(18, 18).TextColor(k.Nav)
				})
				ui.Column(c).Gap(2).Shrink(1).MinWidth(0).Children(func() {
					theme.Text(c, theme.TextBodyStrong, h.DeviceName).SingleLine()
					theme.Num(c, theme.TextMini, fmt.Sprintf("%s · %s", h.Host, strings.ToUpper(h.Platform))).TextColor(k.Muted).SingleLine()
				})
			})
			if active && conn.Status == "online" {
				kit.Badge(c, i18n.T("当前连接"), kit.BadgeOk)
			} else if active && conn.Status == "offline" {
				kit.Badge(c, i18n.T("离线快照"), kit.BadgeWarn)
			}
		})
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			theme.Num(c, theme.TextMini, kit.FormatRelativeMs(h.LastSeenAt)).TextColor(k.Muted)
			ui.Row(c).Gap(8).Children(func() {
				if !active || conn.Status != "online" {
					id := h.DeviceID
					kit.SecondaryButton(c, i18n.T("连接"), "", func() {
						run(func() error {
							return p.api.ConnectHost(context.Background(), id)
						}, nil)
					})
				}
				id, name := h.DeviceID, h.DeviceName
				kit.IconButton(c, "trash", i18n.T("取消配对"), func() {
					p.sheet = sheetConfirmUnpair
					p.targetID = id
					p.targetName = name
				})
			})
		})
	})
}

func (p *Page) discoveredCard(c *ui.Context, d model.DiscoveredHost) {
	k := theme.Tokens(c)
	kit.Card(c.Key("disc:" + d.DeviceID)).Gap(10).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Shrink(1).MinWidth(0).Children(func() {
				ui.Box(c).Size(36, 36).Radius(theme.RadiusInner).Background(k.AccentSoft).Center().Shrink(0).Children(func() {
					ui.Icon(c, kit.IconSVG("laptop")).Size(18, 18).TextColor(k.AccentText)
				})
				ui.Column(c).Gap(2).Shrink(1).MinWidth(0).Children(func() {
					theme.Text(c, theme.TextBodyStrong, d.DeviceName).SingleLine()
					theme.Num(c, theme.TextMini, fmt.Sprintf("%s · %dms · v%s", d.Host, d.LatencyMs, d.AppVersion)).TextColor(k.Muted).SingleLine()
				})
			})
			if d.Paired {
				kit.Badge(c, i18n.T("已配对"), kit.BadgeOk)
			} else if d.PairingOpen {
				kit.Badge(c, i18n.T("可配对"), kit.BadgeAccent)
			} else {
				kit.Badge(c, i18n.T("需在桌面打开配对码"), kit.BadgeNeutral)
			}
		})
		if !d.Paired {
			ui.Row(c).Justify(ui.End).Children(func() {
				name, host := d.DeviceName, d.Host
				kit.PrimaryButton(c, i18n.T("配对"), func() {
					p.OpenPINFor(name, []string{host})
				})
			})
		}
	})
}

func (p *Page) openScanOrURI(run kit.Runner) {
	if p.busy {
		return
	}
	p.busy = true
	var uri string
	run(func() error {
		var err error
		uri, err = scanner.Scan(context.Background())
		return err
	}, func(err error) {
		p.busy = false
		p.sheet = sheetURI
		p.uriText = uri
		p.sheetErr = ""
		if err == nil && uri != "" {
			p.pairURI(uri, run)
		}
	})
}

func (p *Page) closePair() {
	if p.cancelPair != nil {
		p.cancelPair()
		p.cancelPair = nil
	}
	p.busy = false
	p.sheet = sheetNone
	p.pinText, p.uriText, p.sheetErr = "", "", ""
}

func (p *Page) startPair(run kit.Runner, work func(context.Context) error, done func(error)) {
	if p.busy {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.cancelPair = cancel
	p.busy = true
	p.sheetErr = ""
	run(func() error { return work(ctx) }, func(err error) {
		if ctx.Err() != nil {
			return
		}
		cancel()
		p.cancelPair = nil
		p.busy = false
		done(err)
	})
}

func (p *Page) pairURI(raw string, run kit.Runner) {
	var inv model.PairingInvite
	var paired bool
	p.startPair(run, func(ctx context.Context) error {
		var err error
		inv, paired, err = p.api.HandlePairingURI(ctx, raw)
		return err
	}, func(err error) {
		if err == nil && !paired {
			p.OpenPINFor(inv.DeviceName, inv.Hosts)
			return
		}
		p.finishPair(err)
	})
}

func (p *Page) finishPair(err error) {
	if err != nil {
		p.sheetErr = err.Error()
		return
	}
	p.closePair()
	if p.onToast != nil {
		p.onToast(i18n.T("配对成功"), false)
	}
	if p.onPaired != nil {
		p.onPaired()
	}
}

func (p *Page) pinSheet(c *ui.Context, run kit.Runner) {
	k := theme.Tokens(c)
	submit := func() {
		pin := digitsOnly(p.pinText)
		if len(pin) != 6 {
			p.sheetErr = i18n.T("输入 6 位配对码")
			return
		}
		hosts := append([]string(nil), p.targetHosts...)
		p.startPair(run, func(ctx context.Context) error {
			_, err := p.api.Pair(ctx, hosts, pin)
			return err
		}, p.finishPair)
	}
	kit.BottomSheet(c, i18n.T("输入 6 位配对码"), p.closePair, func() {
		if p.targetName != "" {
			theme.Text(c, theme.TextBodyStrong, p.targetName)
		}
		theme.Text(c, theme.TextCaption, i18n.T("查看电脑端「设置 › 网络 › 连接手机端」显示的 6 位数字。")).TextColor(k.Muted)

		// Single interactive 6-digit input overlaid directly on the 6 digit boxes.
		digits := digitsOnly(p.pinText)
		if len(digits) > 6 {
			digits = digits[:6]
		}
		sanitized := digits != p.pinText
		if sanitized {
			p.pinText = digits
		}
		activeIdx := len(digits)
		if activeIdx >= 6 {
			activeIdx = 5
		}

		var submitted bool
		slots := ui.Box(c.Key("pin:slots")).Height(54)
		slots.Children(func() {
			ui.Row(c).Fill().Gap(8).Justify(ui.SpaceBetween).Children(func() {
				for i := 0; i < 6; i++ {
					ch := ""
					if i < len(digits) {
						ch = string(digits[i])
					}
					box := ui.Box(c).Grow(1).Basis(0).Height(54).Radius(theme.RadiusInner).Center()
					if i == activeIdx {
						box.Background(k.Card).Border(2, k.Accent)
					} else {
						box.Background(k.Track).Border(1, k.Line)
					}
					box.Children(func() {
						theme.Num(c, theme.TextHeroNum, ch).TextColor(k.Text)
					})
				}
			})

			input := ui.TextInputBase(c.Key("pin:input"), &p.pinText).
				Absolute().Top(0).Left(0).Right(0).Bottom(0).
				Opacity(0).
				Keyboard(ui.KeyboardNumber).
				ReturnKey(ui.ReturnDone).
				Autocorrect(false).
				Autofill(ui.AutofillOneTimeCode).
				AutoFocus().
				Label(i18n.T("输入 6 位配对码"))
			if sanitized {
				input.SetTextSelection(len(p.pinText), len(p.pinText))
			}
			submitted = input.Submitted()
		})

		if clean := digitsOnly(p.pinText); clean != p.pinText || len(clean) > 6 {
			if len(clean) > 6 {
				clean = clean[:6]
			}
			p.pinText = clean
		}
		if submitted && len(p.pinText) == 6 {
			submit()
		}

		if p.sheetErr != "" {
			theme.Text(c, theme.TextCaption, p.sheetErr).TextColor(k.BadText)
		}

		ui.Row(c).Gap(8).Children(func() {
			kit.SecondaryButton(c, i18n.T("取消"), "", p.closePair).Grow(1)
			kit.PrimaryButton(c, i18n.T("确认配对"), submit).Grow(1)
		})
	})
}

func (p *Page) uriSheet(c *ui.Context, run kit.Runner) {
	k := theme.Tokens(c)
	kit.BottomSheet(c, i18n.T("扫码或粘贴配对链接"), p.closePair, func() {
		ui.TextInput(c.Key("uri:input"), &p.uriText).Placeholder("ccswitch-mobile://pair?...").Height(theme.ControlHigh)
		kit.SecondaryButton(c, i18n.T("从剪贴板粘贴"), "", func() {
			if raw, err := mygo.Clipboard.ReadFormat(transfer.Text); err == nil && len(raw) > 0 {
				p.uriText = strings.TrimSpace(string(raw))
			}
		})
		if p.sheetErr != "" {
			theme.Text(c, theme.TextCaption, p.sheetErr).TextColor(k.BadText)
		}
		kit.PrimaryButton(c, i18n.T("确认配对"), func() {
			p.pairURI(strings.TrimSpace(p.uriText), run)
		})
	})
}

func (p *Page) manualSheet(c *ui.Context, _ kit.Runner) {
	k := theme.Tokens(c)
	kit.BottomSheet(c, i18n.T("手动连接电脑"), func() {
		p.sheet = sheetNone
	}, func() {
		theme.Text(c, theme.TextCaption, i18n.T("输入电脑的局域网 IP 和端口（默认 15722）。")).TextColor(k.Muted)
		ui.TextInput(c.Key("manual:host"), &p.manualHost).Placeholder("192.168.1.42:15722").Height(theme.ControlHigh)
		if p.sheetErr != "" {
			theme.Text(c, theme.TextCaption, p.sheetErr).TextColor(k.BadText)
		}
		kit.PrimaryButton(c, i18n.T("连接并配对"), func() {
			inv, err := discovery.ParsePairingURI(p.manualHost)
			if err != nil {
				p.sheetErr = err.Error()
				return
			}
			p.OpenPINFor(inv.Hosts[0], inv.Hosts)
		})
	})
}

func (p *Page) confirmUnpairSheet(c *ui.Context, run kit.Runner) {
	k := theme.Tokens(c)
	kit.BottomSheet(c, i18n.Tf("确认取消与 %s 的配对？", p.targetName), func() {
		p.sheet = sheetNone
	}, func() {
		theme.Text(c, theme.TextCaption, i18n.T("移除后需要重新输入配对码或扫码才能连接。")).TextColor(k.Muted)
		ui.Row(c).Gap(8).Children(func() {
			kit.SecondaryButton(c, i18n.T("取消"), "", func() {
				p.sheet = sheetNone
			}).Grow(1)
			kit.PrimaryButton(c, i18n.T("移除"), func() {
				id := p.targetID
				run(func() error { return p.api.UnpairHost(id) }, nil)
				p.sheet = sheetNone
			}).Grow(1)
		})
	})
}

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
