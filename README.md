# CC Switch Mobile

基于 **Go + [MyGo](https://github.com/egoist/mygo)** 的纯手机竖屏伴侣应用，用于探测、配对并只读浏览局域网电脑上运行的 **CC Switch** 授权中心账号额度与用量统计。

## 主要功能

- **局域网发现与配对**：UDP + HTTP `/api/v1/ping` 双轨探测（兼容 Android 11+），支持 6 位数字配对码、二维码/链接与手动添加。
- **跨网 P2P 直连（免服务器/免中继）**：内置公共 STUN + BitTorrent Mainline DHT（BEP-05 + 加密 BEP-44）自动发现，搭配自研 `!CS1` UDP 打洞与 QUIC (TLS 1.3 EKM 双向鉴权) 实现零 VPS 端到端加密直连。
- **内置 Tailscale 兜底**：进程内集成用户态 `tsnet`（无需外部 Tailscale 客户端或 TUN），在对称 NAT 等 UDP 打洞失败时自动回退。
- **账号额度总览（只读）**：浏览授权中心各服务账号余量、重置倒计时与进度节奏刻度，支持离线缓存。
- **用量统计与趋势**：支持多时间范围与按应用筛选，查看总 Token、预估费用、请求数、缓存命中率、7 日趋势柱状图与供应商/模型/日志明细。
- **桌面小组件（Android）**：提供 `紧凑 2×2` 与 `概览 4×2` 两种主屏小组件，支持应用内实时预览、配置与独立后台刷新。

## 开发与预览

```bash
# 使用模拟数据快速预览（396×852 竖屏窗口，免联机）
CCSWITCH_FAKE=1 go tool mygo dev

# 连接真实局域网桌面端（需先在电脑端 CC Switch「设置 › 网络」开启「连接手机端」）
go tool mygo dev
```

模拟数据模式下，配对码固定为 `123456`。

## 配对和本地数据

应用将新配对的令牌保存到系统凭据存储。如果存储不可用，请解锁系统凭据存储后再配对。升级时，应用会在令牌迁移成功后从 `state.json` 中移除旧令牌。该文件仍包含设备信息和离线额度快照。

局域网发现只更新设备列表。如果电脑更换了地址，且新地址不在原配对记录中，请在电脑端重新打开配对码，并在手机端为新地址配对。未指定协议的地址默认使用 HTTP，请仅在可信局域网中使用。手动输入的 HTTPS 地址会保留该协议。

## 测试与检查

```bash
go vet ./...
go tool mygo vet .
go test -shuffle=on ./...
go test -race ./...

# 导出浅色/深色离屏快照（PNG）
CCSWITCH_SNAP_DIR=build/snaps go test ./internal/view -run TestPhoneSnapshots -count=1
```

Windows 上若竞态检测进程以 `0xc0000139` 退出，可在安装了 MinGW 的环境中使用外部链接。

```powershell
go test -race -ldflags="-linkmode=external -extldflags=-lsynchronization" -shuffle=on ./...
```

## 构建 Android APK

需要 Android SDK（API 36）、NDK 和 JDK 17：

```bash
scripts/build-android.sh
```

Windows PowerShell：

```powershell
.\scripts\build-android.ps1
```
