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
		kit.Card(c).AlignItems(ui.Center).Padding(32, 20).Gap(12).Children(func() {
			ui.Box(c).Size(52, 52).Radius(theme.RadiusFull).Background(k.AccentSoft).Center().Children(func() {
				ui.Icon(c, kit.IconSVG("radar")).Size(26, 26).TextColor(k.AccentText)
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
		kit.Card(c).AlignItems(ui.Center).Padding(28, 20).Gap(10).Children(func() {
			theme.Text(c, theme.TextSection, i18n.T("暂无可显示的授权账号"))
			theme.Text(c, theme.TextCaption, i18n.T("桌面端授权中心暂未收录账号，或全部账号组已被隐藏。")).
				TextColor(k.Muted).TextAlign(ui.Center)
			kit.SecondaryButton(c, i18n.T("刷新"), "refresh", func() { p.RefreshAll(run) })
		})
		return
	}

	// Count total accounts and visible services.
	serviceCount := 0
	accountCount := 0
	for _, s := range ov.Sections {
		if len(s.Accounts) == 0 {
			continue
		}
		serviceCount++
		accountCount += len(s.Accounts)
	}

	// Filter segmented control + summary line.
	ui.Column(c).Gap(8).Children(func() {
		kit.Segmented(c, p.filter, []kit.SegmentOption{
			{Value: "all", Label: i18n.T("全部")},
			{Value: "warn", Label: i18n.T("预警")},
		}, func(v string) {
			p.filter = v
		})
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Padding(0, 4).Children(func() {
			theme.Text(c, theme.TextCaption, i18n.Tf("%d 个服务 · %d 个账号", serviceCount, accountCount)).TextColor(k.Muted)
			theme.Num(c, theme.TextCaption, i18n.Tf("更新于 %s", kit.FormatRelativeMs(ov.GeneratedAt))).TextColor(k.Muted)
		})
	})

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
		kit.Card(c).AlignItems(ui.Center).Padding(24, 16).Gap(6).Children(func() {
			theme.Text(c, theme.TextBody, i18n.T("暂无可显示的授权账号")).TextColor(k.Muted)
		})
	}
}

func (p *Page) sectionCard(c *ui.Context, sec model.AuthSection, accounts []model.AuthAccount, quotaDisplay string, showPace bool, run kit.Runner) {
	k := theme.Tokens(c)
	kit.Card(c.Key("sec:" + sec.Target)).Gap(12).Children(func() {
		// Section header
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				theme.Text(c, theme.TextSection, sec.Name)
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
			p.accountBlock(c, acc, quotaDisplay, showPace)
		}
	})
}

func (p *Page) accountBlock(c *ui.Context, acc model.AuthAccount, quotaDisplay string, showPace bool) {
	k := theme.Tokens(c)
	ui.Column(c.Key("acc:" + acc.ID)).Gap(8).Children(func() {
		// Account title + badges
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			theme.Text(c, theme.TextBodyStrong, acc.Login).SingleLine().Shrink(1).MinWidth(0)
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

		// Quota rows or status note
		switch {
		case len(acc.Rows) > 0:
			ui.Column(c).Gap(6).Children(func() {
				for _, r := range acc.Rows {
					kit.QuotaBar(c, r, quotaDisplay, showPace)
				}
			})
		case acc.QuotaStatus == "failed" && acc.Error != "":
			theme.Text(c, theme.TextCaption, i18n.T("查询失败")+": "+acc.Error).TextColor(k.BadText)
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
