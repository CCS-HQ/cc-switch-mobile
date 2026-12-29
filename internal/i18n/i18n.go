package i18n

import (
	"fmt"
	"strings"
	"sync/atomic"
)

var currentLang atomic.Value

func init() {
	currentLang.Store("zh")
}

// SetLang switches active language ("zh" or "en").
func SetLang(lang string) {
	l := strings.ToLower(strings.TrimSpace(lang))
	if strings.HasPrefix(l, "en") {
		currentLang.Store("en")
	} else {
		currentLang.Store("zh")
	}
}

// Lang returns the current language code ("zh" or "en").
func Lang() string {
	if v, ok := currentLang.Load().(string); ok && v != "" {
		return v
	}
	return "zh"
}

// FromSystem maps OS locale tags to supported app languages.
func FromSystem(tags []string) string {
	for _, tag := range tags {
		l := strings.ToLower(strings.TrimSpace(tag))
		if strings.HasPrefix(l, "zh") {
			return "zh"
		}
		if strings.HasPrefix(l, "en") {
			return "en"
		}
	}
	return "zh"
}

// T translates a Chinese source string; returns English when Lang() == "en".
func T(zh string) string {
	if Lang() != "en" {
		return zh
	}
	if en, ok := enTable[zh]; ok {
		return en
	}
	return zh
}

// Tf formats a translated template.
func Tf(zh string, args ...any) string {
	return fmt.Sprintf(T(zh), args...)
}

var enTable = map[string]string{
	"额度":      "Quotas",
	"用量":      "Usage",
	"设备":      "Devices",
	"刷新":      "Refresh",
	"全部":      "All",
	"预警":      "Low (<20%)",
	"未连接设备":   "No host",
	"离线快照":    "Offline cache",
	"连接中…":    "Connecting…",
	"当前使用":    "Active",
	"需重新登录":   "Re-auth needed",
	"探测局域网设备": "Scan LAN devices",
	"尚未配对桌面端": "No desktop paired yet",
	"请先在电脑端 CC Switch「设置 › 网络」开启「连接手机端」，然后在此探测或扫码配对。": "Enable Connect Mobile in CC Switch Settings › Network on your computer, then discover or scan its QR code here.",
	"暂无可显示的授权账号":                "No auth accounts found",
	"桌面端授权中心暂未收录账号，或全部账号组已被隐藏。": "No accounts are signed in on desktop, or all sections are hidden.",
	"已配对设备":             "Paired devices",
	"局域网发现":             "Discovered on LAN",
	"重新扫描":              "Rescan",
	"扫描中…":              "Scanning…",
	"扫码配对":              "Scan / Link",
	"手动添加":              "Add manually",
	"已配对":               "Paired",
	"配对":                "Pair",
	"当前连接":              "Connected",
	"连接":                "Connect",
	"取消配对":              "Unpair",
	"未发现运行中的 CC Switch": "No CC Switch found on LAN",
	"请确认手机与电脑在同一局域网，且电脑端已开启「连接手机端」。": "Make sure your phone and computer share the same LAN and Connect Mobile is enabled.",
	"输入 6 位配对码":                              "Enter 6-digit pairing code",
	"查看电脑端「设置 › 网络 › 连接手机端」显示的 6 位数字。": "Check the 6-digit PIN shown under Settings › Network › Connect Mobile on your computer.",
	"扫码或粘贴配对链接": "Scan QR or paste pairing link",
	"从剪贴板粘贴":    "Paste from clipboard",
	"确认配对":      "Pair now",
	"取消":        "Cancel",
	"手动连接电脑":    "Connect manually",
	"输入电脑的局域网 IP 和端口（默认 15722）。": "Enter your desktop LAN IP and port (default 15722).",
	"连接并配对":   "Connect & pair",
	"今日":      "Today",
	"24h":     "24h",
	"7天":      "7d",
	"14天":     "14d",
	"30天":     "30d",
	"总 Token": "Total Tokens",
	"预估费用":    "Est. Cost",
	"请求次数":    "Requests",
	"缓存命中":    "Cache Hit",
	"供应商":     "Providers",
	"模型":      "Models",
	"最近请求":    "Recent",
	"暂无用量数据":  "No usage data yet",
	"当前筛选条件下尚未获取到用量数据。": "No usage data available for the current filters.",
	"趋势":            "Trend",
	"外观":            "Appearance",
	"外观：%s":         "Appearance: %s",
	"日间":            "Light",
	"夜间":            "Dark",
	"浅色":            "Light",
	"深色":            "Dark",
	"跟随系统":          "System",
	"刚刚":            "just now",
	"配对成功":          "Paired successfully",
	"已刷新额度":         "Quotas refreshed",
	"选择连接设备":        "Switch host",
	"关闭":            "Close",
	"可配对":           "Pairing open",
	"需在桌面打开配对码":     "Open PIN on desktop",
	"确认取消与 %s 的配对？": "Unpair from %s?",
	"移除后需要重新输入配对码或扫码才能连接。": "You will need to enter a PIN or scan the QR code again to reconnect.",
	"移除":              "Remove",
	"查询失败":            "Query failed",
	"点刷新查询额度":         "Tap refresh to query",
	"额度用尽":            "Exhausted",
	"余 %.0f%%":        "%.0f%% left",
	"用 %.0f%%":        "%.0f%% used",
	"成功率 %.1f%%":      "Success %.1f%%",
	"%d 个服务 · %d 个账号": "%d services · %d accounts",
	"更新于 %s":          "Updated %s",
	"桌面小组件":           "Home Widgets",
	"在手机主屏实时查看 Token、费用与 7 日趋势。":             "Glance at tokens, cost, and 7-day trends right from your home screen.",
	"配置与预览":                                  "Configure",
	"横条 4×1":                                 "Strip 4×1",
	"紧凑 2×2":                                 "Compact 2×2",
	"概览 4×2":                                 "Wide 4×2",
	"展开 4×3":                                 "Expanded 4×3",
	"统计周期":                                   "Time range",
	"主指标":                                    "Primary metric",
	"添加到桌面":                                  "Add to Home Screen",
	"同步小组件":                                  "Sync widget",
	"已同步小组件数据":                               "Widget data synced",
	"已请求添加到桌面，请在系统弹窗中确认":                     "Pin requested — confirm in your launcher prompt",
	"当前桌面启动器不支持一键添加，请长按桌面空白处从「小组件」添加":        "Launcher disabled direct pinning. Long-press your home screen › Widgets to add CC Switch.",
	"长按手机桌面空白处 › 小组件 › 选择 CC Switch 亦可手动添加。": "You can also long-press your home screen › Widgets › CC Switch to add manually.",
	"轻触打开配对":                                 "Tap to pair desktop",
	"命中":                                     "Hit",
	"请求":                                     "Req",
	"P2P 直连":                                 "P2P Direct",
	"Tailscale":                              "Tailscale",
	"内置 Tailscale":                           "Built-in Tailscale",
	"配置":                                     "Configure",
	"未启用":                                    "Disabled",
	"启用":                                     "Enabled",
	"已就绪":                                    "Ready",
	"待登录授权":                                  "Login required",
	"异常":                                     "Error",
	"Auth Key（可选，留空保留已保存密钥）":               "Auth Key (optional, blank keeps saved key)",
	"Control URL（Headscale 可选）":             "Control URL (Headscale optional)",
	"保存设置":                                   "Save settings",
	"发起登录授权":                                 "Start login auth",
	"复制授权链接":                                 "Copy auth URL",
	"注销节点":                                   "Log out node",
	"已保存网络设置":                                "Network settings saved",
	"已复制授权链接":                                "Auth URL copied",
	"P2P / 局域网":                              "P2P / LAN",
	"远程链接支持免服务器 P2P 打洞与 Tailscale 兜底。": "Pairing links support serverless P2P hole-punching and Tailscale fallback.",
}
