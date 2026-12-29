# CC Switch Mobile 视觉与组件规范

> 参考 Lanflow 的「单一令牌源 + 静态样式门禁 + 对比度校验 + 离屏快照」工程规范，
> 并借助 Stitch（`Warm Alabaster & Terracotta Studio`）协同打磨，
> 专为 **纯手机竖屏 AI 编码伴侣** 打造温暖、通透、高信息密度且具备流畅弹簧交互的视觉系统。

## 1. 原则

1. **纯竖屏单手友好**：底栏固定三个一级页签（`额度` · `用量` · `设备`），采用居中胶囊指示器（`56×28`），触控热区不小于 `44×44`。
2. **单一令牌源**：所有颜色、渐变、字号、间距、圆角、阴影与动效只定义在 `internal/view/theme/tokens.go` 与 `internal/view/theme/motion.go`，页面禁止硬编码颜色值，由 `theme.CheckDesign` 静态检查。
3. **等宽数字**：额度百分比、重置倒计时、Token 数、费用金额、延迟统一使用等宽数字（Tabular Numerals），刷新不跳动。
4. **状态配文字**：充裕 / 预警 / 耗尽 / 离线等状态色旁边必须配有文字或图标说明。
5. **只读伴侣语义**：界面不提供账号增删改或切号操作；聚焦「看清额度、追踪用量、快速发现与连接」。

## 2. 颜色（暖雪花石浅色 / 深曜石深色 + 陶土琥珀品牌色）

| 令牌 | 用途 | 浅色 | 深色 |
| --- | --- | --- | --- |
| `Bg` | 页面底色 | `#F7F6F3` | `#0D0E12` |
| `Card` | 数据卡片、底栏、弹层 | `#FFFFFF` | `#16181E` |
| `CardBorder` | 卡片/弹层描边 | `#E7E3DC` | `#252832` |
| `Track` | 凹槽、分段轨道、次按钮、输入框 | `#EFECE6` | `#21242C` |
| `Hair` | 卡片内分隔线 | `#EAE6DF` | `#242730` |
| `Line` | 强调结构线 | `#D8D3C9` | `#333744` |
| `Text` | 主正文与关键数字 | `#18181B` | `#F4F3EF` |
| `Muted` | 说明、标签、单位、表头 | `#5F5C56` | `#9D9A92` |
| `Accent` / `AccentEnd` | 主按钮、选中态、主图柱（陶土琥珀渐变） | `#BF4A20` → `#DC6437` | `#EA774E` → `#F5986E` |
| `OnAccent` | 强调底上的文字 | `#FFFFFF` | `#161210` |
| `AccentText` / `AccentSoft` | 强调文字与浅底标签 | `#9E3915` / `#FDF0EA` | `#F7A181` / `#2E1E19` |
| `Ok` / `OkEnd` / `OkText` / `OkSoft` | 充裕 / 在线 | `#1D8A56` / `#2CA86D` / `#13683E` / `#E7F6EE` | `#39C87E` / `#62DB9C` / `#7CE5AC` / `#152D22` |
| `Warn` / `WarnEnd` / `WarnText` / `WarnSoft` | `<20%` 预警 / 离线快照 | `#C87812` / `#E3962B` / `#864D06` / `#FCF1DF` | `#F2A93B` / `#F7C26B` / `#F7C77C` / `#2F2516` |
| `Bad` / `BadEnd` / `BadText` / `BadSoft` | 耗尽 / 异常 / 需重登 | `#C93632` / `#E25550` / `#9E211E` / `#FDECEB` | `#F26661` / `#F78B87` / `#F9A19D` / `#341C1D` |
| `ChartAlt` / `ChartAltEnd` / `ChartAltText` / `ChartAltSoft` | 费用/辅助曲线色（矿物青绿） | `#1E7A8A` / `#2F9CAE` / `#146370` / `#E6F4F6` | `#4CC0D0` / `#77D5E2` / `#6ED5E3` / `#152A30` |
| `ChartCache` / `ChartCacheEnd` / `ChartCacheText` / `ChartCacheSoft` | 缓存/请求辅助色（柔和靛紫） | `#5658A8` / `#7375C7` / `#45478F` / `#ECECFA` | `#9296E8` / `#B0B3F2` / `#A8ACF2` / `#1F2036` |
| `PaceTick` / `PaceHalo` | 进度节奏游标与反差光晕 | `#18181B` / `#FFFFFF(92%)` | `#F4F3EF` / `#16181E(92%)` |

所有 `*Text` / `Text` / `Muted` / `ChartAltText` / `ChartCacheText` 组合对比度由 `TestContrast` 验证 ≥ 4.5:1。

## 3. 组件语言

- **HostPill（顶部主机状态胶囊）**：圆角描边胶囊，左侧双层光晕状态圆点（`13×13` 柔底环 + `7×7` 实心点），展示当前主机与延迟（`Jason-Workstation · 8ms`），点击展开主机切换底部弹层；顶栏最右侧在所有页签固定显示三态外观切换按钮（`跟随系统` / `日间` / `夜间`）。
- **Segmented（滑动胶囊分段控件）**：内部滑块基于 `theme.SpringSnappy` 弹性平移，保留 `RoleRadioGroup` / `RoleRadio` 语义。
- **QuotaBar（双层全宽进度仪）**：第一行左侧档名与行内说明，右侧等宽状态着色百分比与重置倒计时；第二行铺满整张卡片宽度，绘制 `8.5pt` 按消耗量由绿 → 黄 → 红连续过渡且左浅右深的 Oklab 渐变圆角进度条，并叠加带 `PaceHalo` 衬底的竖直时间节奏刻度线；纯数值行采用 `Track` 凹槽键值胶囊。
- **AccountAvatar（账号圆形头像）**：额度页账号标题左侧展示 `28×28` 圆形头像（`1px CardBorder` 描边、`ui.Cover` 居中裁切），图像由桌面端 `/api/v1/auth/avatar` 局域网代理安全缓存下发；无头像或离线未命中时回退至首字符大写圆形徽章（与桌面端 `ManagedAccountsGroup` 一致）。
- **UsageRange & AppRail（用量时间范围与横向应用筛选栏）**：时间范围分段控件覆盖 `今日 / 24h / 7天 / 14天 / 30天 / 全部` 六档；应用筛选行始终以「全部」开头并支持横向滑动/滚轮浏览桌面端可见应用，选中边缘应用后弹性居中滚入视口。
- **MetricCard（2×2 可交互指标卡）**：右上配备 `26×26` 语义色微图标圆角块（`spark` / `wallet` / `bolt` / `layers`），数值接入 `NumericRoll` 数字滚动动画；点击前三张卡切换下方趋势图度量维度并高亮对应语义色边框。
- **QuickActionTile（设备页 3 等分快捷磁贴）**：等宽 `1fr 1fr 1fr` 网格展示「重新扫描」（扫描时雷达旋转）、「扫码配对」、「手动添加」。
- **PinSheet（6 位数字配对码弹层）**：单隐藏 `TextInputBase` 覆盖在 6 个大号等宽数字格之上，激活格带 `FocusGlow` 柔和光环与 `2px` 主色描边。
- **UsageWidgetResponsive（响应式自适应桌面小组件）**：Android 端提供原生 `RemoteViews` 多档自适应布局（`STRIP` / `COMPACT` / `TALL` / `WIDE` / `EXPANDED`），仅对柱状趋势图与占比条使用按真实密度渲染的位图；应用内预览支持 `横条 4×1`、`紧凑 2×2`、`概览 4×2`、`展开 4×3` 四档切换，点击直达「用量」页签。

## 4. 过渡动画

- 统一使用 `internal/view/theme/motion.go` 预设：`SpringSnappy`（260ms / bounce 0.12）、`SpringSmooth`（340ms / 无过冲）、`FastColor`（180ms）。
- 一级页签切换采用方向感知横向微滑入淡出（`PageStageTransition`）+ 原生 `PullToRefresh`；子页签与小组件预览采用 `SubTabTransition`；弹层采用 `SheetScrimTransition` + `SheetPanelTransition`（显式 `Colors: true` 确保动态高度即时生效）；Toast 采用 `ToastTransition`；按钮与卡片支持 `PressScale` 触控微缩放反馈。