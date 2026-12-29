package ccswitch_mobile.internal.widget

import android.app.PendingIntent
import android.content.Context
import android.content.res.Configuration
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.RectF
import android.view.View
import android.widget.RemoteViews
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

internal object WidgetRenderer {
    enum class LayoutTier {
        UNPAIRED,
        STRIP,
        COMPACT,
        TALL,
        WIDE,
        EXPANDED,
    }

    private data class Palette(
        val cardRes: Int,
        val pillRes: Int,
        val btnRes: Int,
        val track: Int,
        val hair: Int,
        val text: Int,
        val muted: Int,
        val accent: Int,
        val accentText: Int,
        val ok: Int,
        val warn: Int,
        val chartAlt: Int,
        val chartCache: Int,
    )

    private val lightPalette = Palette(
        cardRes = R.drawable.ccswitch_widget_card_light,
        pillRes = R.drawable.ccswitch_widget_pill_light,
        btnRes = R.drawable.ccswitch_widget_btn_light,
        track = Color.parseColor("#EFECE6"),
        hair = Color.parseColor("#E7E3DC"),
        text = Color.parseColor("#18181B"),
        muted = Color.parseColor("#5F5C56"),
        accent = Color.parseColor("#BF4A20"),
        accentText = Color.parseColor("#9E3915"),
        ok = Color.parseColor("#1D8A56"),
        warn = Color.parseColor("#C87812"),
        chartAlt = Color.parseColor("#1E7A8A"),
        chartCache = Color.parseColor("#5658A8"),
    )

    private val darkPalette = Palette(
        cardRes = R.drawable.ccswitch_widget_card_dark,
        pillRes = R.drawable.ccswitch_widget_pill_dark,
        btnRes = R.drawable.ccswitch_widget_btn_dark,
        track = Color.parseColor("#21242C"),
        hair = Color.parseColor("#252832"),
        text = Color.parseColor("#F4F3EF"),
        muted = Color.parseColor("#9D9A92"),
        accent = Color.parseColor("#EA774E"),
        accentText = Color.parseColor("#F7A181"),
        ok = Color.parseColor("#39C87E"),
        warn = Color.parseColor("#F2A93B"),
        chartAlt = Color.parseColor("#4CC0D0"),
        chartCache = Color.parseColor("#9296E8"),
    )

    fun selectTier(paired: Boolean, widthDp: Float, heightDp: Float): LayoutTier {
        if (!paired) return LayoutTier.UNPAIRED
        if (heightDp < 108f || widthDp < 132f) return LayoutTier.STRIP
        if (widthDp < 236f && heightDp < 210f) return LayoutTier.COMPACT
        if (widthDp < 236f) return LayoutTier.TALL
        if (heightDp < 210f) return LayoutTier.WIDE
        return LayoutTier.EXPANDED
    }

    fun buildRemoteViews(
        context: Context,
        snap: Snapshot,
        widthDp: Float,
        heightDp: Float,
        openPI: PendingIntent,
        refreshPI: PendingIntent,
    ): RemoteViews {
        val dark = isDark(context, snap.appearance)
        val p = if (dark) darkPalette else lightPalette
        val density = context.resources.displayMetrics.density.coerceIn(1f, 3.5f)
        val tier = selectTier(snap.paired, widthDp, heightDp)

        val layoutRes = when (tier) {
            LayoutTier.UNPAIRED -> R.layout.ccswitch_widget_unpaired
            LayoutTier.STRIP -> R.layout.ccswitch_widget_strip
            LayoutTier.COMPACT -> R.layout.ccswitch_widget_compact
            LayoutTier.TALL -> R.layout.ccswitch_widget_tall
            LayoutTier.WIDE -> R.layout.ccswitch_widget_wide
            LayoutTier.EXPANDED -> R.layout.ccswitch_widget_expanded
        }

        val views = RemoteViews(context.packageName, layoutRes)
        views.setInt(R.id.ccswitch_widget_root, "setBackgroundResource", p.cardRes)
        views.setInt(R.id.ccswitch_widget_refresh_bg, "setImageResource", p.btnRes)
        views.setInt(R.id.ccswitch_widget_refresh_icon, "setColorFilter", p.muted)
        views.setOnClickPendingIntent(R.id.ccswitch_widget_tap_open, openPI)
        views.setOnClickPendingIntent(R.id.ccswitch_widget_tap_refresh, refreshPI)

        when (tier) {
            LayoutTier.UNPAIRED -> bindUnpaired(views, p, snap, heightDp)
            LayoutTier.STRIP -> bindStrip(views, p, snap, widthDp, density)
            LayoutTier.COMPACT -> bindCompact(views, p, snap, widthDp, heightDp, density)
            LayoutTier.TALL -> bindTall(views, p, snap, widthDp, heightDp, density)
            LayoutTier.WIDE -> bindWide(views, p, snap, widthDp, heightDp, density)
            LayoutTier.EXPANDED -> bindExpanded(views, p, snap, widthDp, heightDp, density)
        }
        return views
    }

    private fun bindUnpaired(views: RemoteViews, p: Palette, snap: Snapshot, heightDp: Float) {
        val en = snap.lang == "en"
        views.setInt(R.id.ccswitch_widget_dot, "setColorFilter", p.accent)
        views.setTextColor(R.id.ccswitch_widget_unpaired_title, p.text)
        views.setTextColor(R.id.ccswitch_widget_unpaired_sub, p.muted)
        views.setTextViewText(R.id.ccswitch_widget_unpaired_sub, if (en) "Tap to pair desktop" else "轻触打开配对")
        views.setViewVisibility(R.id.ccswitch_widget_unpaired_sub, if (heightDp < 88f) View.GONE else View.VISIBLE)
    }

    private fun bindStrip(views: RemoteViews, p: Palette, snap: Snapshot, widthDp: Float, density: Float) {
        val en = snap.lang == "en"
        val costPrimary = snap.metric == "cost"
        views.setInt(R.id.ccswitch_widget_dot, "setColorFilter", if (snap.online) p.ok else p.warn)

        val heroLabel = if (costPrimary) (if (en) "Est. Cost" else "预估费用") else (if (en) "Tokens" else "总 Token")
        val heroVal = if (costPrimary) snap.costText else snap.tokensText
        views.setTextViewText(R.id.ccswitch_widget_hero_label, heroLabel)
        views.setTextColor(R.id.ccswitch_widget_hero_label, p.accentText)
        views.setTextViewText(R.id.ccswitch_widget_hero_value, heroVal)
        views.setTextColor(R.id.ccswitch_widget_hero_value, p.text)

        val showSec = widthDp >= 220f
        views.setViewVisibility(R.id.ccswitch_widget_strip_secondary, if (showSec) View.VISIBLE else View.GONE)
        if (showSec) {
            val secLabel = if (costPrimary) (if (en) "Tokens" else "总 Token") else (if (en) "Est. Cost" else "预估费用")
            val secVal = if (costPrimary) snap.tokensText else snap.costText
            views.setTextViewText(R.id.ccswitch_widget_sec_label, secLabel)
            views.setTextColor(R.id.ccswitch_widget_sec_label, p.muted)
            views.setTextViewText(R.id.ccswitch_widget_sec_value, secVal)
            views.setTextColor(R.id.ccswitch_widget_sec_value, if (costPrimary) p.text else p.chartAlt)
        }

        val showChart = widthDp >= 290f && snap.trends.isNotEmpty()
        views.setViewVisibility(R.id.ccswitch_widget_chart, if (showChart) View.VISIBLE else View.GONE)
        if (showChart) {
            views.setImageViewBitmap(
                R.id.ccswitch_widget_chart,
                renderSparklineBitmap(snap.trends, costPrimary, p, 56f, 28f, density),
            )
        }

        val showPill = widthDp >= 155f
        views.setViewVisibility(R.id.ccswitch_widget_pill, if (showPill) View.VISIBLE else View.GONE)
        if (showPill) {
            bindPill(views, p, snap.rangeLabel.ifEmpty { if (en) "7d" else "7天" })
        }
    }

    private fun bindCompact(
        views: RemoteViews,
        p: Palette,
        snap: Snapshot,
        widthDp: Float,
        heightDp: Float,
        density: Float,
    ) {
        val en = snap.lang == "en"
        val costPrimary = snap.metric == "cost"
        val padPx = ((if (min(widthDp, heightDp) < 125f) 10f else 12f) * density).roundToInt()
        views.setViewPadding(R.id.ccswitch_widget_tap_open, padPx, padPx, padPx, padPx)

        views.setInt(R.id.ccswitch_widget_dot, "setColorFilter", if (snap.online) p.ok else p.warn)
        views.setTextViewText(R.id.ccswitch_widget_host, snap.deviceName.ifEmpty { "CC Switch" })
        views.setTextColor(R.id.ccswitch_widget_host, p.muted)
        bindPill(views, p, snap.rangeLabel.ifEmpty { if (en) "7d" else "7天" })

        val heroLabel = if (costPrimary) (if (en) "Est. Cost" else "预估费用") else (if (en) "Total Tokens" else "总 Token")
        val heroVal = if (costPrimary) snap.costText else snap.tokensText
        views.setTextViewText(R.id.ccswitch_widget_hero_label, heroLabel)
        views.setTextColor(R.id.ccswitch_widget_hero_label, p.muted)
        views.setTextViewText(R.id.ccswitch_widget_hero_value, heroVal)
        views.setTextColor(R.id.ccswitch_widget_hero_value, p.text)

        val showChart = heightDp >= 122f
        views.setViewVisibility(R.id.ccswitch_widget_chart, if (showChart) View.VISIBLE else View.GONE)
        if (showChart) {
            val cw = max(80f, widthDp - 24f)
            val ch = max(28f, heightDp - 102f)
            views.setImageViewBitmap(
                R.id.ccswitch_widget_chart,
                renderSparklineBitmap(snap.trends, costPrimary, p, cw, ch, density),
            )
        }

        val leftFooter = if (costPrimary) snap.tokensText else snap.costText
        val rightFooter = if (costPrimary) {
            "${if (en) "Req" else "请求"} ${snap.requestsText}"
        } else {
            "${if (en) "Hit" else "命中"} ${snap.cacheHitText}"
        }
        views.setTextViewText(R.id.ccswitch_widget_footer_left, leftFooter)
        views.setTextColor(R.id.ccswitch_widget_footer_left, p.muted)
        views.setTextViewText(R.id.ccswitch_widget_footer_right, rightFooter)
        views.setTextColor(R.id.ccswitch_widget_footer_right, if (costPrimary) p.accentText else p.chartAlt)
    }

    private fun bindTall(
        views: RemoteViews,
        p: Palette,
        snap: Snapshot,
        widthDp: Float,
        heightDp: Float,
        density: Float,
    ) {
        val en = snap.lang == "en"
        val costPrimary = snap.metric == "cost"
        views.setInt(R.id.ccswitch_widget_dot, "setColorFilter", if (snap.online) p.ok else p.warn)
        views.setTextViewText(R.id.ccswitch_widget_host, snap.deviceName.ifEmpty { "CC Switch" })
        views.setTextColor(R.id.ccswitch_widget_host, p.muted)
        bindPill(views, p, snap.rangeLabel.ifEmpty { if (en) "7d" else "7天" })

        val heroLabel = if (costPrimary) (if (en) "Est. Cost" else "预估费用") else (if (en) "Total Tokens" else "总 Token")
        val heroVal = if (costPrimary) snap.costText else snap.tokensText
        val heroSub = if (costPrimary) snap.successText.takeIf { it.isNotEmpty() }?.let { "${if (en) "OK" else "成功率"} $it" }.orEmpty() else snap.inOutText
        views.setTextViewText(R.id.ccswitch_widget_hero_label, heroLabel)
        views.setTextColor(R.id.ccswitch_widget_hero_label, p.accentText)
        views.setTextViewText(R.id.ccswitch_widget_hero_value, heroVal)
        views.setTextColor(R.id.ccswitch_widget_hero_value, p.text)
        views.setTextViewText(R.id.ccswitch_widget_hero_sub, heroSub)
        views.setTextColor(R.id.ccswitch_widget_hero_sub, p.muted)
        views.setViewVisibility(R.id.ccswitch_widget_hero_sub, if (heroSub.isEmpty()) View.GONE else View.VISIBLE)

        val secLabel = if (costPrimary) (if (en) "Tokens" else "总 Token") else (if (en) "Est. Cost" else "预估费用")
        val secVal = if (costPrimary) snap.tokensText else snap.costText
        views.setTextViewText(R.id.ccswitch_widget_m2_label, secLabel)
        views.setTextColor(R.id.ccswitch_widget_m2_label, p.muted)
        views.setTextViewText(R.id.ccswitch_widget_m2_value, secVal)
        views.setTextColor(R.id.ccswitch_widget_m2_value, if (costPrimary) p.text else p.chartAlt)

        val thirdLabel = if (costPrimary) (if (en) "Requests" else "请求次数") else (if (en) "Cache Hit" else "缓存命中")
        val thirdVal = if (costPrimary) snap.requestsText else snap.cacheHitText
        views.setTextViewText(R.id.ccswitch_widget_m4_label, thirdLabel)
        views.setTextColor(R.id.ccswitch_widget_m4_label, p.muted)
        views.setTextViewText(R.id.ccswitch_widget_m4_value, thirdVal)
        views.setTextColor(R.id.ccswitch_widget_m4_value, p.chartCache)

        views.setInt(R.id.ccswitch_widget_divider, "setBackgroundColor", p.hair)

        val cw = max(100f, widthDp - 28f)
        val ch = max(44f, heightDp - 196f)
        views.setImageViewBitmap(
            R.id.ccswitch_widget_chart,
            renderSparklineBitmap(snap.trends, costPrimary, p, cw, ch, density),
        )
        bindDateTicks(views, p, snap.trends, includeMid = false)
        bindModelBlock(views, p, snap, widthDp - 28f, 6f, density)
    }

    private fun bindWide(
        views: RemoteViews,
        p: Palette,
        snap: Snapshot,
        widthDp: Float,
        heightDp: Float,
        density: Float,
    ) {
        val en = snap.lang == "en"
        val costPrimary = snap.metric == "cost"
        val padPx = ((if (heightDp < 125f) 10f else 13f) * density).roundToInt()
        views.setViewPadding(R.id.ccswitch_widget_tap_open, padPx, padPx, padPx, padPx)

        bindWideHeader(views, p, snap, en)
        bindFourMetrics(views, p, snap, en, costPrimary, includeSubs = false)
        views.setInt(R.id.ccswitch_widget_divider, "setBackgroundColor", p.hair)

        val showModel = heightDp >= 138f && snap.topModel.isNotEmpty()
        val rightW = max(90f, (widthDp - 44f) * 0.52f)
        val chartH = max(34f, heightDp - (if (showModel) 96f else 68f))
        views.setImageViewBitmap(
            R.id.ccswitch_widget_chart,
            renderSparklineBitmap(snap.trends, costPrimary, p, rightW, chartH, density),
        )
        bindDateTicks(views, p, snap.trends, includeMid = false)

        if (showModel) {
            bindModelBlock(views, p, snap, rightW, 5f, density)
        } else {
            views.setViewVisibility(R.id.ccswitch_widget_model_block, View.GONE)
        }
    }

    private fun bindExpanded(
        views: RemoteViews,
        p: Palette,
        snap: Snapshot,
        widthDp: Float,
        heightDp: Float,
        density: Float,
    ) {
        val en = snap.lang == "en"
        val costPrimary = snap.metric == "cost"

        bindWideHeader(views, p, snap, en)
        bindFourMetrics(views, p, snap, en, costPrimary, includeSubs = true)
        views.setInt(R.id.ccswitch_widget_divider, "setBackgroundColor", p.hair)

        val innerW = max(140f, widthDp - 28f)
        val chartH = max(56f, heightDp - 168f)
        views.setImageViewBitmap(
            R.id.ccswitch_widget_chart,
            renderSparklineBitmap(snap.trends, costPrimary, p, innerW, chartH, density),
        )
        bindDateTicks(views, p, snap.trends, includeMid = true)
        bindModelBlock(views, p, snap, innerW, 6f, density, showMeta = true)
    }

    private fun bindWideHeader(views: RemoteViews, p: Palette, snap: Snapshot, en: Boolean) {
        views.setInt(R.id.ccswitch_widget_dot, "setColorFilter", if (snap.online) p.ok else p.warn)
        views.setTextViewText(R.id.ccswitch_widget_host, snap.deviceName.ifEmpty { "CC Switch" })
        views.setTextColor(R.id.ccswitch_widget_host, p.text)

        val pillLabel = buildString {
            append(snap.rangeLabel.ifEmpty { if (en) "7d" else "7天" })
            if (snap.appType.isNotEmpty() && snap.appType != "all") {
                append(" · ")
                append(snap.appLabel)
            }
        }
        bindPill(views, p, pillLabel)

        val statusSuffix = if (snap.online) snap.updatedText else (if (en) "Offline" else "离线")
        val timeText = if (snap.updatedText.isNotEmpty() && snap.updatedText != "—") statusSuffix else ""
        views.setTextViewText(R.id.ccswitch_widget_time, timeText)
        views.setTextColor(R.id.ccswitch_widget_time, p.muted)
    }

    private fun bindFourMetrics(
        views: RemoteViews,
        p: Palette,
        snap: Snapshot,
        en: Boolean,
        costPrimary: Boolean,
        includeSubs: Boolean,
    ) {
        views.setTextViewText(R.id.ccswitch_widget_m1_label, if (en) "Tokens" else "总 Token")
        views.setTextColor(R.id.ccswitch_widget_m1_label, if (!costPrimary) p.accentText else p.muted)
        views.setTextViewText(R.id.ccswitch_widget_m1_value, snap.tokensText)
        views.setTextColor(R.id.ccswitch_widget_m1_value, p.text)

        views.setTextViewText(R.id.ccswitch_widget_m2_label, if (en) "Est. Cost" else "预估费用")
        views.setTextColor(R.id.ccswitch_widget_m2_label, if (costPrimary) p.accentText else p.muted)
        views.setTextViewText(R.id.ccswitch_widget_m2_value, snap.costText)
        views.setTextColor(R.id.ccswitch_widget_m2_value, p.chartAlt)

        views.setTextViewText(R.id.ccswitch_widget_m3_label, if (en) "Requests" else "请求次数")
        views.setTextColor(R.id.ccswitch_widget_m3_label, p.muted)
        views.setTextViewText(R.id.ccswitch_widget_m3_value, snap.requestsText)
        views.setTextColor(R.id.ccswitch_widget_m3_value, p.text)

        views.setTextViewText(R.id.ccswitch_widget_m4_label, if (en) "Cache Hit" else "缓存命中")
        views.setTextColor(R.id.ccswitch_widget_m4_label, p.muted)
        views.setTextViewText(R.id.ccswitch_widget_m4_value, snap.cacheHitText)
        views.setTextColor(R.id.ccswitch_widget_m4_value, p.chartCache)

        if (includeSubs) {
            views.setTextViewText(R.id.ccswitch_widget_m1_sub, snap.inOutText)
            views.setTextColor(R.id.ccswitch_widget_m1_sub, p.muted)
            views.setViewVisibility(R.id.ccswitch_widget_m1_sub, if (snap.inOutText.isEmpty()) View.GONE else View.VISIBLE)

            val okSub = snap.successText.takeIf { it.isNotEmpty() }?.let { "${if (en) "OK" else "成功率"} $it" }.orEmpty()
            views.setTextViewText(R.id.ccswitch_widget_m2_sub, okSub)
            views.setTextColor(R.id.ccswitch_widget_m2_sub, p.muted)
            views.setViewVisibility(R.id.ccswitch_widget_m2_sub, if (okSub.isEmpty()) View.GONE else View.VISIBLE)
        }
    }

    private fun bindPill(views: RemoteViews, p: Palette, label: String) {
        views.setInt(R.id.ccswitch_widget_pill, "setBackgroundResource", p.pillRes)
        views.setTextColor(R.id.ccswitch_widget_pill, p.accentText)
        views.setTextViewText(R.id.ccswitch_widget_pill, label)
    }

    private fun bindDateTicks(views: RemoteViews, p: Palette, trends: List<TrendBar>, includeMid: Boolean) {
        if (trends.isEmpty()) {
            views.setViewVisibility(R.id.ccswitch_widget_ticks, View.GONE)
            return
        }
        views.setViewVisibility(R.id.ccswitch_widget_ticks, View.VISIBLE)
        views.setTextViewText(R.id.ccswitch_widget_tick_start, trends.first().label)
        views.setTextColor(R.id.ccswitch_widget_tick_start, p.muted)
        if (includeMid) {
            views.setTextViewText(R.id.ccswitch_widget_tick_mid, if (trends.size > 2) trends[trends.size / 2].label else "")
            views.setTextColor(R.id.ccswitch_widget_tick_mid, p.muted)
        }
        views.setTextViewText(R.id.ccswitch_widget_tick_end, if (trends.size > 1) trends.last().label else "")
        views.setTextColor(R.id.ccswitch_widget_tick_end, p.muted)
    }

    private fun bindModelBlock(
        views: RemoteViews,
        p: Palette,
        snap: Snapshot,
        barWidthDp: Float,
        barHeightDp: Float,
        density: Float,
        showMeta: Boolean = false,
    ) {
        if (snap.topModel.isEmpty()) {
            views.setViewVisibility(R.id.ccswitch_widget_model_block, View.GONE)
            return
        }
        views.setViewVisibility(R.id.ccswitch_widget_model_block, View.VISIBLE)
        views.setTextViewText(R.id.ccswitch_widget_model_name, snap.topModel)
        views.setTextColor(R.id.ccswitch_widget_model_name, if (showMeta) p.text else p.muted)
        views.setTextViewText(R.id.ccswitch_widget_model_pct, "${(snap.topModelShare * 100).roundToInt()}%")
        views.setTextColor(R.id.ccswitch_widget_model_pct, if (showMeta) p.chartAlt else p.text)
        if (showMeta) {
            views.setTextViewText(R.id.ccswitch_widget_model_meta, snap.topModelMeta)
            views.setTextColor(R.id.ccswitch_widget_model_meta, p.muted)
            views.setViewVisibility(R.id.ccswitch_widget_model_meta, if (snap.topModelMeta.isEmpty()) View.GONE else View.VISIBLE)
        }
        views.setImageViewBitmap(
            R.id.ccswitch_widget_model_bar,
            renderProgressBitmap(snap.topModelShare, p, barWidthDp, barHeightDp, density),
        )
    }

    private fun renderSparklineBitmap(
        trends: List<TrendBar>,
        costMode: Boolean,
        p: Palette,
        widthDp: Float,
        heightDp: Float,
        density: Float,
    ): Bitmap {
        val w = (widthDp * density).roundToInt().coerceIn(48, 900)
        val h = (heightDp * density).roundToInt().coerceIn(24, 420)
        val bmp = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bmp)

        val baselineY = h - max(1f, 0.75f * density)
        val linePaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = p.hair
            strokeWidth = max(1f, 0.9f * density)
        }
        canvas.drawLine(0f, baselineY, w.toFloat(), baselineY, linePaint)
        if (trends.isEmpty()) return bmp

        val values = trends.map { if (costMode) it.costVal else it.tokens.toDouble() }
        val maxVal = values.maxOrNull()?.takeIf { it > 0.0 } ?: 1.0
        val count = values.size
        val slotW = w.toFloat() / count.toFloat()
        val barW = min(20f * density, max(3.5f * density, slotW * 0.62f))
        val plotH = max(6f * density, baselineY - 2.5f * density)
        val barPaint = Paint(Paint.ANTI_ALIAS_FLAG)
        val barColor = if (costMode) p.chartAlt else p.accent

        values.forEachIndexed { i, v ->
            val ratio = (v / maxVal).coerceIn(0.0, 1.0).toFloat()
            val bh = if (v > 0.0) max(3f * density, ratio * plotH) else 2f * density
            val bx = i * slotW + (slotW - barW) / 2f
            val by = baselineY - bh
            barPaint.color = if (v <= 0.0) p.track else barColor
            val cr = barW / 3f
            canvas.drawRoundRect(RectF(bx, by, bx + barW, baselineY), cr, cr, barPaint)
        }
        return bmp
    }

    private fun renderProgressBitmap(
        share: Double,
        p: Palette,
        widthDp: Float,
        heightDp: Float,
        density: Float,
    ): Bitmap {
        val w = (widthDp * density).roundToInt().coerceIn(48, 900)
        val h = (heightDp * density).roundToInt().coerceIn(4, 24)
        val bmp = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bmp)
        val radius = h / 2f

        val trackPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = p.track }
        canvas.drawRoundRect(RectF(0f, 0f, w.toFloat(), h.toFloat()), radius, radius, trackPaint)

        val clamped = share.toFloat().coerceIn(0f, 1f)
        if (clamped > 0f) {
            val fillPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = p.chartAlt }
            val fw = (w * clamped).coerceAtLeast(h.toFloat())
            canvas.drawRoundRect(RectF(0f, 0f, min(w.toFloat(), fw), h.toFloat()), radius, radius, fillPaint)
        }
        return bmp
    }

    private fun isDark(context: Context, appearance: String): Boolean = when (appearance) {
        "dark" -> true
        "light" -> false
        else -> (context.resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES
    }
}
