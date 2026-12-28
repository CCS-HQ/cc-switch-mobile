package devices

import (
	"context"
	"fmt"
	"strings"
	"time"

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
	sheetNetwork
)

// Page renders Tab 3: LAN discovery, 6-digit PIN pairing, QR/URI pairing,
// remote P2P / built-in Tailscale fallback settings, and paired hosts.
type Page struct {
	api            app.API
	onPaired       func()
	onToast        func(string, bool)
	sheet          sheetKind
	targetName     string
	targetID       string
	targetInvite   model.PairingInvite
	pinText        string
	uriText        string
	manualHost     string
	tsEnabledDraft bool
	tsKeyDraft     string
	tsCtrlDraft    string
	sheetErr       string
	busy           bool
	cancelPair     context.CancelFunc
}

func New(api app.API, onPaired func(), onToast func(string, bool)) *Page {
	return &Page{
		api:      api,
		onPaired: onPaired,
		onToast:  onToast,
	}
}

func (p *Page) OpenPINFor(name string, hosts []string) {
	p.OpenPINForInvite(model.PairingInvite{
		DeviceName: name,
		Hosts:      hosts,
	})
}

func (p *Page) OpenPINForInvite(inv model.PairingInvite) {
	p.closePair()
	p.sheet = sheetPIN
	p.targetName = inv.DeviceName
	if p.targetName == "" && len(inv.Hosts) > 0 {
		p.targetName = inv.Hosts[0]
	}
	p.targetInvite = inv
	p.pinText = ""
	p.sheetErr = ""
}

func (p *Page) OpenNetworkSheet() {
	st := p.api.Settings().Network
	p.sheet = sheetNetwork
	p.tsEnabledDraft = st.TailscaleEnabled
	p.tsCtrlDraft = st.TailscaleControlURL
	p.tsKeyDraft = ""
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
	ts := p.api.TailnetStatus()

	// 3-column quick-action tile grid
	ui.Grid(c).ColumnTracks(ui.Fr(1), ui.Fr(1), ui.Fr(1)).GapX(8).Children(func() {
		scanLabel := i18n.T("重新扫描")
		if scanning {
			scanLabel = i18n.T("扫描中…")
		}
		p.actionTile(c, "scan", scanLabel, "radar", k.AccentSoft, k.AccentText, scanning, func() {
			p.Scan(run)
		})
		p.actionTile(c, "qr", i18n.T("扫码配对"), "qr", k.ChartAltSoft, k.ChartAltText, false, func() {
			p.openScanOrURI(run)
		})
		p.actionTile(c, "manual", i18n.T("手动添加"), "plus", k.ChartCacheSoft, k.ChartCacheText, false, func() {
			p.sheet = sheetManual
			p.manualHost = ""
			p.sheetErr = ""
		})
	})

	// Built-in Tailscale fallback card
	kit.Card(c.Key("card:network")).Padding(12, theme.CardPad).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Shrink(1).MinWidth(0).Children(func() {
				kit.IconBox(c, "layers", 36, 18, theme.RadiusField, k.ChartAltSoft, k.ChartAltText)
				ui.Column(c).Gap(2).Shrink(1).MinWidth(0).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						theme.Text(c, theme.TextBodyStrong, i18n.T("内置 Tailscale")).SingleLine()
						if ts.Status != "disabled" {
							badgeText, badgeTone := tailnetBadge(ts)
							kit.Badge(c, badgeText, badgeTone)
						}
					})
					if ts.Status == "running" && ts.IP != "" {
						theme.Num(c, theme.TextMini, ts.IP).TextColor(k.Muted).SingleLine()
					}
				})
			})
			kit.SecondaryButton(c, i18n.T("配置"), "", func() {
				p.OpenNetworkSheet()
			}).Height(36)
		})
	})

	// Paired devices section
	ui.Column(c).Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Padding(2, 4, 0, 4).Children(func() {
			theme.Text(c, theme.TextSection, i18n.T("已配对设备"))
			if len(paired) > 0 {
				theme.Num(c, theme.TextMini, fmt.Sprintf("%d", len(paired))).TextColor(k.Muted)
			}
		})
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
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Padding(2, 4, 0, 4).Children(func() {
			theme.Text(c, theme.TextSection, i18n.T("局域网发现"))
			if len(discovered) > 0 {
				theme.Num(c, theme.TextMini, fmt.Sprintf("%d", len(discovered))).TextColor(k.Muted)
			}
		})
		if len(discovered) == 0 {
			kit.Card(c).AlignItems(ui.Center).Padding(26, 16).Gap(8).Children(func() {
				kit.IconBox(c, "radar", 44, 22, theme.RadiusFull, k.Track, k.Muted)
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

func tailnetBadge(ts model.TailnetStatus) (string, kit.BadgeTone) {
	switch ts.Status {
	case "running":
		return i18n.T("已就绪"), kit.BadgeOk
	case "starting":
		return i18n.T("连接中…"), kit.BadgeWarn
	case "needs_login":
		return i18n.T("待登录授权"), kit.BadgeWarn
	case "error":
		return i18n.T("异常"), kit.BadgeBad
	default:
		return i18n.T("未启用"), kit.BadgeNeutral
	}
}

func (p *Page) actionTile(c *ui.Context, key, label, icon string, soft, fg ui.Color, spinning bool, onClick func()) {
	k := theme.Tokens(c)
	tile := ui.ButtonBase(c.Key("act:"+key)).
		Column().
		AlignItems(ui.Center).
		Justify(ui.Center).
		Gap(8).
		Padding(12, 6).
		Radius(theme.RadiusCard).
		Background(k.Card).
		Cursor(ui.CursorPointer).
		Label(label)
	theme.Elevate(c, tile, theme.ElevCard)
	if spinning {
		tile.Border(1.5, k.Accent)
	}
	theme.PressScale(tile, tile.Pressed(), 0.96)
	tile.Children(func() {
		iconBox := kit.IconBox(c.Key("acticon:"+key), icon, 36, 18, theme.RadiusFull, soft, fg)
		if spinning {
			iconBox.Rotate(iconBox.Loop("scan", 1400*time.Millisecond, ui.Linear) * 360)
		}
		theme.Text(c, theme.TextCaption, label).TextColor(k.Text).FontWeight(500).SingleLine()
	})
	if tile.Clicked() && onClick != nil {
		onClick()
	}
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
	case sheetNetwork:
		p.networkSheet(c, run)
	}
}

func (p *Page) pairedCard(c *ui.Context, h model.PairedHost, active bool, conn model.ConnectionState, run kit.Runner) {
	k := theme.Tokens(c)
	card := kit.Card(c.Key("paired:" + h.DeviceID)).Gap(10)
	iconBg, iconFg := k.Track, k.Nav
	if active && conn.Status == "online" {
		card.Border(1.5, k.Ok)
		iconBg, iconFg = k.OkSoft, k.OkText
	} else if active && conn.Status == "offline" {
		card.Border(1.5, k.Warn)
		iconBg, iconFg = k.WarnSoft, k.WarnText
	}
	card.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Shrink(1).MinWidth(0).Children(func() {
				kit.IconBox(c, "laptop", 38, 19, theme.RadiusField, iconBg, iconFg)
				ui.Column(c).Gap(2).Shrink(1).MinWidth(0).Children(func() {
					theme.Text(c, theme.TextBodyStrong, h.DeviceName).SingleLine()
					sub := fmt.Sprintf("%s · %s", h.Host, strings.ToUpper(h.Platform))
					if h.Host == "" {
						sub = strings.ToUpper(h.Platform)
					}
					theme.Num(c, theme.TextMini, sub).TextColor(k.Muted).SingleLine()
				})
			})
			ui.Row(c).AlignItems(ui.Center).Gap(4).Shrink(0).Children(func() {
				if active && conn.Status == "online" {
					switch conn.Transport {
					case "p2p":
						kit.Badge(c, i18n.T("P2P 直连"), kit.BadgeTeal)
					case "tailscale":
						kit.Badge(c, i18n.T("Tailscale"), kit.BadgeIndigo)
					}
					kit.Badge(c, i18n.T("当前连接"), kit.BadgeOk)
				} else if active && conn.Status == "offline" {
					kit.Badge(c, i18n.T("离线快照"), kit.BadgeWarn)
				}
			})
		})
		ui.Box(c).Height(1).Background(k.Hair)
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			meta := kit.FormatRelativeMs(h.LastSeenAt)
			if active && conn.Status == "online" && conn.LatencyMs > 0 {
				meta = fmt.Sprintf("%s · %dms", meta, conn.LatencyMs)
			}
			theme.Num(c, theme.TextMini, meta).TextColor(k.Muted)
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				if !active || conn.Status != "online" {
					id := h.DeviceID
					kit.SecondaryButton(c, i18n.T("连接"), "", func() {
						run(func() error {
							return p.api.ConnectHost(context.Background(), id)
						}, nil)
					}).Height(36)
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
	kit.Card(c.Key("disc:" + d.DeviceID)).Padding(12, theme.CardPad).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(10).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Shrink(1).MinWidth(0).Children(func() {
				kit.IconBox(c, "laptop", 36, 18, theme.RadiusField, k.AccentSoft, k.AccentText)
				ui.Column(c).Gap(3).Shrink(1).MinWidth(0).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						theme.Text(c, theme.TextBodyStrong, d.DeviceName).SingleLine().Shrink(1).MinWidth(0)
						if !d.Paired {
							if d.PairingOpen {
								kit.Badge(c, i18n.T("可配对"), kit.BadgeAccent)
							} else {
								kit.Badge(c, i18n.T("需在桌面打开配对码"), kit.BadgeNeutral)
							}
						}
					})
					theme.Num(c, theme.TextMini, fmt.Sprintf("%s · %dms · v%s", d.Host, d.LatencyMs, d.AppVersion)).TextColor(k.Muted).SingleLine()
				})
			})
			if d.Paired {
				kit.Badge(c, i18n.T("已配对"), kit.BadgeOk)
			} else {
				name, host := d.DeviceName, d.Host
				kit.PrimaryButton(c, i18n.T("配对"), func() {
					p.OpenPINFor(name, []string{host})
				}).Height(38).Padding(0, 16).Shrink(0)
			}
		})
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
			p.OpenPINForInvite(inv)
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
		inv := p.targetInvite
		p.startPair(run, func(ctx context.Context) error {
			_, err := p.api.PairInvite(ctx, inv, pin)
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
		slots := ui.Box(c.Key("pin:slots")).Height(56)
		slots.Children(func() {
			ui.Row(c).Fill().Gap(8).Justify(ui.SpaceBetween).Children(func() {
				for i := 0; i < 6; i++ {
					ch := ""
					filled := i < len(digits)
					if filled {
						ch = string(digits[i])
					}
					box := ui.Box(c.Key(fmt.Sprintf("pin:box:%d", i))).
						Grow(1).
						Basis(0).
						Height(56).
						Radius(theme.RadiusInner).
						Center()
					switch {
					case i == activeIdx:
						box.Background(k.Card).Border(2, k.Accent)
						theme.FocusGlow(c, box)
					case filled:
						box.Background(k.Card).Border(1, k.Line)
					default:
						box.Background(k.Track).Border(1, k.Hair)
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
			ui.Box(c).Background(k.BadSoft).Radius(theme.RadiusSm).Padding(7, 10).Children(func() {
				theme.Text(c, theme.TextCaption, p.sheetErr).TextColor(k.BadText)
			})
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
		theme.Text(c, theme.TextCaption, i18n.T("远程链接支持免服务器 P2P 打洞与 Tailscale 兜底。")).TextColor(k.Muted)
		ui.TextInput(c.Key("uri:input"), &p.uriText).Placeholder("ccswitch-mobile://pair?...").Height(theme.ControlHigh)
		kit.SecondaryButton(c, i18n.T("从剪贴板粘贴"), "", func() {
			if raw, err := mygo.Clipboard.ReadFormat(transfer.Text); err == nil && len(raw) > 0 {
				p.uriText = strings.TrimSpace(string(raw))
			}
		})
		if p.sheetErr != "" {
			ui.Box(c).Background(k.BadSoft).Radius(theme.RadiusSm).Padding(7, 10).Children(func() {
				theme.Text(c, theme.TextCaption, p.sheetErr).TextColor(k.BadText)
			})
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
			ui.Box(c).Background(k.BadSoft).Radius(theme.RadiusSm).Padding(7, 10).Children(func() {
				theme.Text(c, theme.TextCaption, p.sheetErr).TextColor(k.BadText)
			})
		}
		kit.PrimaryButton(c, i18n.T("连接并配对"), func() {
			inv, err := discovery.ParsePairingURI(p.manualHost)
			if err != nil {
				p.sheetErr = err.Error()
				return
			}
			p.OpenPINForInvite(inv)
		})
	})
}

func (p *Page) networkSheet(c *ui.Context, run kit.Runner) {
	k := theme.Tokens(c)
	ts := p.api.TailnetStatus()
	kit.BottomSheet(c, i18n.T("内置 Tailscale"), func() {
		p.sheet = sheetNone
	}, func() {
		mode := "off"
		if p.tsEnabledDraft {
			mode = "on"
		}
		kit.Segmented(c, mode, []kit.SegmentOption{
			{Value: "off", Label: i18n.T("未启用")},
			{Value: "on", Label: i18n.T("启用")},
		}, func(v string) {
			p.tsEnabledDraft = v == "on"
		})

		if ts.Status != "disabled" {
			ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				bt, tone := tailnetBadge(ts)
				kit.Badge(c, bt, tone)
				if ts.IP != "" {
					theme.Num(c, theme.TextCaption, ts.IP).TextColor(k.OkText)
				}
			})
		}

		if p.tsEnabledDraft {
			ui.Column(c).Gap(6).Children(func() {
				theme.Text(c, theme.TextCaption, i18n.T("Auth Key（可选，留空保留已保存密钥）")).TextColor(k.Muted)
				ui.TextInput(c.Key("net:tskey"), &p.tsKeyDraft).Placeholder("tskey-auth-...").Height(theme.ControlHigh)
			})
			ui.Column(c).Gap(6).Children(func() {
				theme.Text(c, theme.TextCaption, i18n.T("Control URL（Headscale 可选）")).TextColor(k.Muted)
				ui.TextInput(c.Key("net:tsctrl"), &p.tsCtrlDraft).Placeholder("https://controlplane.tailscale.com").Height(theme.ControlHigh)
			})
		}
		if ts.LoginURL != "" {
			ui.Column(c).Background(k.WarnSoft).Radius(theme.RadiusSm).Padding(8, 10).Gap(6).Children(func() {
				theme.Text(c, theme.TextMini, ts.LoginURL).TextColor(k.WarnText)
				kit.SecondaryButton(c, i18n.T("复制授权链接"), "", func() {
					_ = mygo.Clipboard.Write(transfer.TextData(ts.LoginURL))
					if p.onToast != nil {
						p.onToast(i18n.T("已复制授权链接"), false)
					}
				}).Height(34)
			})
		}
		if ts.LastError != "" {
			ui.Box(c).Background(k.BadSoft).Radius(theme.RadiusSm).Padding(7, 10).Children(func() {
				theme.Text(c, theme.TextCaption, ts.LastError).TextColor(k.BadText)
			})
		}
		if p.sheetErr != "" {
			ui.Box(c).Background(k.BadSoft).Radius(theme.RadiusSm).Padding(7, 10).Children(func() {
				theme.Text(c, theme.TextCaption, p.sheetErr).TextColor(k.BadText)
			})
		}

		ui.Row(c).Gap(8).Children(func() {
			if ts.Status != "disabled" {
				kit.SecondaryButton(c, i18n.T("注销节点"), "", func() {
					run(func() error {
						return p.api.LogoutTailnet(context.Background())
					}, func(err error) {
						if err != nil {
							p.sheetErr = err.Error()
						} else {
							p.tsEnabledDraft = false
						}
					})
				}).Grow(1)
			}
			kit.PrimaryButton(c, i18n.T("保存设置"), func() {
				netCfg := model.NetworkSettings{
					TailscaleEnabled:    p.tsEnabledDraft,
					TailscaleControlURL: strings.TrimSpace(p.tsCtrlDraft),
				}
				var keyPtr *string
				if kTrim := strings.TrimSpace(p.tsKeyDraft); kTrim != "" {
					keyPtr = &kTrim
				}
				run(func() error {
					if err := p.api.SaveNetworkSettings(netCfg, keyPtr); err != nil {
						return err
					}
					if netCfg.TailscaleEnabled {
						go func() {
							ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
							defer cancel()
							_ = p.api.ConnectTailnet(ctx)
						}()
					}
					return nil
				}, func(err error) {
					if err != nil {
						p.sheetErr = err.Error()
						return
					}
					p.tsKeyDraft = ""
					p.sheet = sheetNone
					if p.onToast != nil {
						p.onToast(i18n.T("已保存网络设置"), false)
					}
				})
			}).Grow(1)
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
