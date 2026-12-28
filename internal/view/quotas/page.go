package quotas

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/ui"

	"ccswitch-mobile/internal/app"
	"ccswitch-mobile/internal/i18n"
	"ccswitch-mobile/internal/model"
	"ccswitch-mobile/internal/view/kit"
	"ccswitch-mobile/internal/view/theme"
)

// Page renders Tab 1: read-only Auth Center accounts and quota bars.
type Page struct {
	api         app.API
	filter      string // "all" | "warn"
	refreshing  map[string]bool
	onGoDevices func()
	onToast     func(msg string, isErr bool)
}

func New(api app.API, onGoDevices func(), onToast func(string, bool)) *Page {
	return &Page{
		api:         api,
		filter:      "all",
		refreshing:  map[string]bool{},
		onGoDevices: onGoDevices,
		onToast:     onToast,
	}
}

func (p *Page) RefreshAll(run kit.Runner) {
	p.refreshSection("", run)
}

func (p *Page) refreshSection(target string, run kit.Runner) {
	if p.refreshing[target] {
		return
	}
	p.refreshing[target] = true
	run(func() error {
		return p.api.RefreshAuth(context.Background(), target, "")
	}, func(err error) {
		delete(p.refreshing, target)
		if p.onToast != nil {
			if err != nil {
				p.onToast(err.Error(), true)
			} else if target == "" {
				p.onToast(i18n.T("已刷新额度"), false)
			}
		}
	})
}

func (p *Page) View(c *ui.Context, run kit.Runner) {
	k := theme.Tokens(c)
	conn := p.api.Connection()
	if conn.Status == "disconnected" {
		kit.Card(c).AlignItems(ui.Center).Padding(36, 22).Gap(12).Children(func() {
			ui.Box(c).Size(68, 68).Radius(theme.RadiusFull).Background(k.AccentSoft).Center().Children(func() {
				kit.IconBox(c, "radar", 48, 24, theme.RadiusFull, k.Card, k.AccentText).Border(1, k.CardBorder)
			})
			theme.Text(c, theme.TextSection, i18n.T("尚未配对桌面端"))
			theme.Text(c, theme.TextCaption, i18n.T("请先在电脑端 CC Switch「设置 › 网络」开启「连接手机端」，然后在此探测或扫码配对。")).
				TextColor(k.Muted).TextAlign(ui.Center)
			kit.PrimaryButton(c, i18n.T("探测局域网设备"), p.onGoDevices)
		})
		return
	}

	ov := p.api.AuthOverview()
	if ov == nil || len(ov.Sections) == 0 {
		kit.Card(c).AlignItems(ui.Center).Padding(30, 20).Gap(10).Children(func() {
			ui.Box(c).Size(60, 60).Radius(theme.RadiusFull).Background(k.Track).Center().Children(func() {
				kit.IconBox(c, "gauge", 42, 20, theme.RadiusFull, k.Card, k.Muted).Border(1, k.CardBorder)
			})
			theme.Text(c, theme.TextSection, i18n.T("暂无可显示的授权账号"))
			theme.Text(c, theme.TextCaption, i18n.T("桌面端授权中心暂未收录账号，或全部账号组已被隐藏。")).
				TextColor(k.Muted).TextAlign(ui.Center)
			kit.SecondaryButton(c, i18n.T("刷新"), "refresh", func() { p.RefreshAll(run) })
		})
		return
	}

	// Count total services, accounts, and warnings.
	serviceCount := 0
	accountCount := 0
	warnCount := 0
	for _, s := range ov.Sections {
		if len(s.Accounts) == 0 {
			continue
		}
		serviceCount++
		accountCount += len(s.Accounts)
		for _, acc := range s.Accounts {
			if accountHasWarning(acc) {
				warnCount++
			}
		}
	}

	// Filter segmented control + concise summary bar.
	ui.Column(c).Gap(8).Children(func() {
		kit.Segmented(c, p.filter, []kit.SegmentOption{
			{Value: "all", Label: i18n.T("全部")},
			{Value: "warn", Label: i18n.T("预警")},
		}, func(v string) {
			p.filter = v
		})
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Padding(0, 4).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				theme.Num(c, theme.TextCaption, i18n.Tf("%d 个服务 · %d 个账号", serviceCount, accountCount)).TextColor(k.Muted)
				if warnCount > 0 {
					kit.Badge(c, fmt.Sprintf("! %d", warnCount), kit.BadgeWarn)
				}
			})
			theme.Num(c, theme.TextCaption, i18n.Tf("更新于 %s", kit.FormatRelativeMs(ov.GeneratedAt))).TextColor(k.Muted)
		})
	})

	ui.Column(c.Key("qlist:" + p.filter)).Gap(theme.CardGap).Transition(theme.SubTabTransition()).Children(func() {
		shownAny := false
		for _, sec := range ov.Sections {
			var accounts []model.AuthAccount
			for _, acc := range sec.Accounts {
				if p.filter == "warn" && !accountHasWarning(acc) {
					continue
				}
				accounts = append(accounts, acc)
			}
			if len(accounts) == 0 {
				continue
			}
			shownAny = true
			p.sectionCard(c, sec, accounts, ov.QuotaDisplay, ov.ShowQuotaPace, run)
		}

		if !shownAny {
			kit.Card(c).AlignItems(ui.Center).Padding(26, 16).Gap(6).Children(func() {
				theme.Text(c, theme.TextBody, i18n.T("暂无可显示的授权账号")).TextColor(k.Muted)
			})
		}
	})
}

func (p *Page) sectionCard(c *ui.Context, sec model.AuthSection, accounts []model.AuthAccount, quotaDisplay string, showPace bool, run kit.Runner) {
	k := theme.Tokens(c)
	kit.Card(c.Key("sec:" + sec.Target)).Gap(12).Children(func() {
		// Section header with real cc-switch brand emblem
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(9).Shrink(1).MinWidth(0).Children(func() {
				kit.BrandIconBox(c, kit.ResolveAuthSectionIcon(sec), sec.Name, 32, theme.RadiusField)
				theme.Text(c, theme.TextSection, sec.Name).SingleLine()
				kit.Badge(c, fmt.Sprintf("%d", len(accounts)), kit.BadgeNeutral)
			})
			target := sec.Target
			kit.IconButton(c, "refresh", i18n.T("刷新"), func() {
				p.refreshSection(target, run)
			})
		})

		for i, acc := range accounts {
			if i > 0 {
				ui.Box(c).Height(1).Background(k.Hair)
			}
			p.accountBlock(c, sec.Target, acc, quotaDisplay, showPace)
		}
	})
}

func (p *Page) accountBlock(c *ui.Context, target string, acc model.AuthAccount, quotaDisplay string, showPace bool) {
	k := theme.Tokens(c)
	avatarBytes := p.api.AccountAvatar(target, acc.ID, acc.AvatarURL)
	avatarKey := target + "\x00" + acc.ID + "\x00" + acc.AvatarURL
	ui.Column(c.Key("acc:" + acc.ID)).Gap(10).Children(func() {
		// Account avatar + title + domain + semantic badges
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(9).Shrink(1).MinWidth(0).Children(func() {
				kit.AccountAvatar(c, acc.Login, avatarKey, avatarBytes, 28)
				ui.Column(c).Gap(1).Shrink(1).MinWidth(0).Children(func() {
					theme.Text(c, theme.TextBodyStrong, acc.Login).SingleLine()
					if acc.Domain != "" {
						theme.Text(c, theme.TextMini, acc.Domain).TextColor(k.Muted).SingleLine()
					}
				})
			})
			ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
				if acc.Badge != "" {
					kit.Badge(c, acc.Badge, kit.BadgeAccent)
				}
				if acc.RequiresReauth {
					kit.Badge(c, i18n.T("需重新登录"), kit.BadgeBad)
				} else if acc.IsDefault {
					kit.Badge(c, i18n.T("当前使用"), kit.BadgeOk)
				}
			})
		})

		// Full-width quota bars or status note
		switch {
		case len(acc.Rows) > 0:
			ui.Column(c).Gap(9).Children(func() {
				for _, r := range acc.Rows {
					kit.QuotaBar(c, r, quotaDisplay, showPace)
				}
			})
		case acc.QuotaStatus == "failed" && acc.Error != "":
			ui.Box(c).Background(k.BadSoft).Radius(theme.RadiusSm).Padding(7, 10).Children(func() {
				theme.Text(c, theme.TextCaption, i18n.T("查询失败")+": "+acc.Error).TextColor(k.BadText)
			})
		case acc.Note != "":
			theme.Text(c, theme.TextCaption, acc.Note).TextColor(k.Muted)
		default:
			theme.Text(c, theme.TextCaption, i18n.T("点刷新查询额度")).TextColor(k.Muted)
		}

		if len(acc.Extras) > 0 || acc.QueriedAt > 0 {
			ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
				ui.Row(c).Gap(6).Wrap().Children(func() {
					for _, ex := range acc.Extras {
						kit.Badge(c, ex, kit.BadgeNeutral)
					}
				})
				if acc.QueriedAt > 0 {
					theme.Num(c, theme.TextMini, kit.FormatRelativeMs(acc.QueriedAt)).TextColor(k.Muted).Shrink(0)
				}
			})
		}
	})
}

func accountHasWarning(acc model.AuthAccount) bool {
	if acc.RequiresReauth || acc.QuotaStatus == "failed" {
		return true
	}
	for _, r := range acc.Rows {
		if r.Warn || r.Exhausted {
			return true
		}
	}
	return false
}
