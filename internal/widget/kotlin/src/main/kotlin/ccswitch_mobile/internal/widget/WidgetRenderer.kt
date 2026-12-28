package ccswitch_mobile.internal.widget

import android.content.Context
import android.content.res.Configuration
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.RectF
import android.graphics.Typeface
import android.text.TextPaint
import android.text.TextUtils
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

internal object WidgetRenderer {
    private data class Palette(
        val card: Int,
        val track: Int,
        val hair: Int,
        val line: Int,
        val text: Int,
        val muted: Int,
        val accent: Int,
        val accentText: Int,
        val accentSoft: Int,
        val ok: Int,
        val warn: Int,
        val chartAlt: Int,
        val chartCache: Int,
    )

    private val lightPalette = Palette(
        card = Color.parseColor("#FFFFFF"),
        track = Color.parseColor("#EFECE6"),
        hair = Color.parseColor("#E7E3DC"),
        line = Color.parseColor("#D8D3C9"),
        text = Color.parseColor("#18181B"),
        muted = Color.parseColor("#5F5C56"),
        accent = Color.parseColor("#BF4A20"),
        accentText = Color.parseColor("#9E3915"),
        accentSoft = Color.parseColor("#FDF0EA"),
        ok = Color.parseColor("#1D8A56"),
        warn = Color.parseColor("#C87812"),
        chartAlt = Color.parseColor("#1E7A8A"),
        chartCache = Color.parseColor("#5658A8"),
    )

    private val darkPalette = Palette(
        card = Color.parseColor("#16181E"),
        track = Color.parseColor("#21242C"),
        hair = Color.parseColor("#252832"),
        line = Color.parseColor("#333744"),
        text = Color.parseColor("#F4F3EF"),
        muted = Color.parseColor("#9D9A92"),
        accent = Color.parseColor("#EA774E"),
        accentText = Color.parseColor("#F7A181"),
        accentSoft = Color.parseColor("#2E1E19"),
        ok = Color.parseColor("#39C87E"),
        warn = Color.parseColor("#F2A93B"),
        chartAlt = Color.parseColor("#4CC0D0"),
        chartCache = Color.parseColor("#9296E8"),
    )

    fun render(context: Context, snap: Snapshot, wide: Boolean, widthDp: Int, heightDp: Int): Bitmap {
        val density = context.resources.displayMetrics.density.coerceIn(1.5f, 3.0f)
        val targetW = (widthDp.coerceIn(if (wide) 248 else 140, if (wide) 460 else 280) * density).roundToInt()
            .coerceAtMost(960)
        val targetH = (heightDp.coerceIn(132, 260) * density).roundToInt()
            .coerceAtMost(560)

        val bmp = Bitmap.createBitmap(targetW, targetH, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bmp)
        val dark = isDark(context, snap.appearance)
        val p = if (dark) darkPalette else lightPalette

        val dp = targetH / 160f
        val w = targetW.toFloat()
        val h = targetH.toFloat()

        // Outer rounded card + subtle border
        val borderInset = 1f * dp
        val cardRect = RectF(borderInset, borderInset, w - borderInset, h - borderInset)
        val radius = 22f * dp
        val paint = Paint(Paint.ANTI_ALIAS_FLAG)
        paint.color = p.card
        paint.style = Paint.Style.FILL
        canvas.drawRoundRect(cardRect, radius, radius, paint)

        paint.color = p.hair
        paint.style = Paint.Style.STROKE
        paint.strokeWidth = max(1.2f, 1.1f * dp)
        canvas.drawRoundRect(cardRect, radius, radius, paint)
        paint.style = Paint.Style.FILL

        val pad = 14f * dp
        if (!snap.paired) {
            drawUnpaired(canvas, p, snap, w, h, pad, dp)
            return bmp
        }

        if (wide) {
            drawWide(canvas, p, snap, w, h, pad, dp)
        } else {
            drawCompact(canvas, p, snap, w, h, pad, dp)
        }
        return bmp
    }

    private fun drawUnpaired(canvas: Canvas, p: Palette, snap: Snapshot, w: Float, h: Float, pad: Float, dp: Float) {
        val en = snap.lang == "en"
        val titlePaint = makeTextPaint(p.text, 15f * dp, bold = true, tnum = false)
        val subPaint = makeTextPaint(p.muted, 11.5f * dp, bold = false, tnum = false)
        val dotPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = p.accent }

        val cx = w / 2f
        canvas.drawCircle(cx, h * 0.34f, 6f * dp, dotPaint)
        val title = "CC Switch"
        canvas.drawText(title, cx - titlePaint.measureText(title) / 2f, h * 0.54f, titlePaint)
        val sub = if (en) "Tap to pair desktop" else "轻触打开配对"
        canvas.drawText(sub, cx - subPaint.measureText(sub) / 2f, h * 0.70f, subPaint)
        drawRefreshGlyph(canvas, p, w - pad - 11f * dp, pad + 11f * dp, 10f * dp, dp)
    }

    private fun drawCompact(canvas: Canvas, p: Palette, snap: Snapshot, w: Float, h: Float, pad: Float, dp: Float) {
        val en = snap.lang == "en"
        val costPrimary = snap.metric == "cost"
        val accentBar = if (costPrimary) p.chartAlt else p.accent
        val refreshCx = w - pad - 10f * dp
        val refreshCy = pad + 10f * dp

        // Header: dot + host name + range pill + refresh glyph
        val dotColor = if (snap.online) p.ok else p.warn
        val dotPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = dotColor }
        canvas.drawCircle(pad + 3.5f * dp, refreshCy, 3.5f * dp, dotPaint)

        val pillText = snap.rangeLabel.ifEmpty { if (en) "7d" else "7天" }
        val pillPaint = makeTextPaint(p.accentText, 9.5f * dp, bold = true, tnum = true)
        val pillW = pillPaint.measureText(pillText) + 12f * dp
        val pillH = 17f * dp
        val pillRight = refreshCx - 16f * dp
        val pillLeft = pillRight - pillW
        val pillRect = RectF(pillLeft, refreshCy - pillH / 2f, pillRight, refreshCy + pillH / 2f)
        val bgPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = p.accentSoft }
        canvas.drawRoundRect(pillRect, pillH / 2f, pillH / 2f, bgPaint)
        canvas.drawText(pillText, pillLeft + 6f * dp, baselineCenter(pillPaint, refreshCy), pillPaint)

        val hostPaint = makeTextPaint(p.muted, 10.5f * dp, bold = false, tnum = false)
        val hostX = pad + 11f * dp
        val hostMax = max(16f, pillLeft - hostX - 5f * dp)
        val hostLabel = ellipsize(snap.deviceName.ifEmpty { "CC Switch" }, hostPaint, hostMax)
        canvas.drawText(hostLabel, hostX, baselineCenter(hostPaint, refreshCy), hostPaint)

        drawRefreshGlyph(canvas, p, refreshCx, refreshCy, 9.5f * dp, dp)

        // Hero metric label + tabular value
        val labelPaint = makeTextPaint(p.muted, 10f * dp, bold = false, tnum = false)
        val heroLabel = if (costPrimary) (if (en) "Est. Cost" else "预估费用") else (if (en) "Total Tokens" else "总 Token")
        val heroVal = if (costPrimary) snap.costText else snap.tokensText
        canvas.drawText(heroLabel, pad, pad + 35f * dp, labelPaint)

        val heroPaint = makeTextPaint(p.text, 24f * dp, bold = true, tnum = true)
        val maxHeroW = w - pad * 2f
        if (heroPaint.measureText(heroVal) > maxHeroW) {
            heroPaint.textSize = 20f * dp
        }
        canvas.drawText(ellipsize(heroVal, heroPaint, maxHeroW), pad, pad + 61f * dp, heroPaint)

        // 7-bar sparkline
        val chartTop = pad + 72f * dp
        val chartBottom = h - pad - 20f * dp
        drawBarChart(canvas, p, snap.trends, costPrimary, accentBar, pad, chartTop, w - pad, chartBottom, dp)

        // Footer secondary metrics
        val footerPaint = makeTextPaint(p.muted, 9.8f * dp, bold = false, tnum = true)
        val footerY = h - pad - 3f * dp
        val leftFooter = if (costPrimary) snap.tokensText else snap.costText
        val rightFooter = if (costPrimary) {
            "${if (en) "Req" else "请求"} ${snap.requestsText}"
        } else {
            "${if (en) "Hit" else "命中"} ${snap.cacheHitText}"
        }
        canvas.drawText(leftFooter, pad, footerY, footerPaint)
        val rw = footerPaint.measureText(rightFooter)
        val rightPaint = makeTextPaint(if (costPrimary) p.accentText else p.chartAlt, 9.8f * dp, bold = true, tnum = true)
        canvas.drawText(rightFooter, w - pad - rightPaint.measureText(rightFooter).coerceAtLeast(rw * 0.5f), footerY, rightPaint)
    }

    private fun drawWide(canvas: Canvas, p: Palette, snap: Snapshot, w: Float, h: Float, pad: Float, dp: Float) {
        val en = snap.lang == "en"
        val costPrimary = snap.metric == "cost"
        val accentBar = if (costPrimary) p.chartAlt else p.accent
        val headerCy = pad + 10f * dp
        val refreshCx = w - pad - 10f * dp

        // Header
        val dotPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = if (snap.online) p.ok else p.warn }
        canvas.drawCircle(pad + 3.5f * dp, headerCy, 3.5f * dp, dotPaint)

        val hostPaint = makeTextPaint(p.text, 12f * dp, bold = true, tnum = false)
        val hostX = pad + 12f * dp
        val hostStr = ellipsize(snap.deviceName.ifEmpty { "CC Switch" }, hostPaint, w * 0.34f)
        canvas.drawText(hostStr, hostX, baselineCenter(hostPaint, headerCy), hostPaint)

        val pillLabel = buildString {
            append(snap.rangeLabel.ifEmpty { if (en) "7d" else "7天" })
            if (snap.appType.isNotEmpty() && snap.appType != "all") {
                append(" · ")
                append(snap.appLabel)
            }
        }
        val pillPaint = makeTextPaint(p.accentText, 9.5f * dp, bold = true, tnum = true)
        val pillLeft = hostX + hostPaint.measureText(hostStr) + 8f * dp
        val pillW = pillPaint.measureText(pillLabel) + 12f * dp
        val pillH = 17f * dp
        val pillBg = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = p.accentSoft }
        canvas.drawRoundRect(RectF(pillLeft, headerCy - pillH / 2f, pillLeft + pillW, headerCy + pillH / 2f), pillH / 2f, pillH / 2f, pillBg)
        canvas.drawText(pillLabel, pillLeft + 6f * dp, baselineCenter(pillPaint, headerCy), pillPaint)

        val timePaint = makeTextPaint(p.muted, 9.5f * dp, bold = false, tnum = true)
        val statusSuffix = if (snap.online) snap.updatedText else (if (en) "Offline" else "离线")
        val timeText = if (snap.updatedText.isNotEmpty() && snap.updatedText != "—") statusSuffix else ""
        if (timeText.isNotEmpty()) {
            canvas.drawText(timeText, refreshCx - 16f * dp - timePaint.measureText(timeText), baselineCenter(timePaint, headerCy), timePaint)
        }
        drawRefreshGlyph(canvas, p, refreshCx, headerCy, 9.5f * dp, dp)

        // Content split
        val bodyTop = pad + 28f * dp
        val dividerX = w * 0.48f
        val linePaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = p.hair
            strokeWidth = max(1f, 1f * dp)
        }
        canvas.drawLine(dividerX, bodyTop + 2f * dp, dividerX, h - pad - 2f * dp, linePaint)

        // Left 2x2 metrics grid
        val leftW = dividerX - pad - 10f * dp
        val colW = leftW / 2f
        val rowH = (h - pad - bodyTop) / 2f

        drawMetricCell(canvas, p, pad, bodyTop, colW, if (en) "Tokens" else "总 Token", snap.tokensText, p.text, dp, highlight = !costPrimary)
        drawMetricCell(canvas, p, pad + colW, bodyTop, colW, if (en) "Est. Cost" else "预估费用", snap.costText, p.chartAlt, dp, highlight = costPrimary)
        drawMetricCell(canvas, p, pad, bodyTop + rowH, colW, if (en) "Requests" else "请求次数", snap.requestsText, p.text, dp, highlight = false)
        drawMetricCell(canvas, p, pad + colW, bodyTop + rowH, colW, if (en) "Cache Hit" else "缓存命中", snap.cacheHitText, p.chartCache, dp, highlight = false)

        // Right trend chart + top model share bar
        val rx = dividerX + 12f * dp
        val rr = w - pad
        val chartBottom = h - pad - 34f * dp
        drawBarChart(canvas, p, snap.trends, costPrimary, accentBar, rx, bodyTop + 2f * dp, rr, chartBottom, dp)

        // Start / end ticks
        if (snap.trends.isNotEmpty()) {
            val tickPaint = makeTextPaint(p.muted, 8.5f * dp, bold = false, tnum = true)
            val tickY = chartBottom + 11f * dp
            val first = snap.trends.first().label
            val last = snap.trends.last().label
            canvas.drawText(first, rx, tickY, tickPaint)
            if (snap.trends.size > 1) {
                canvas.drawText(last, rr - tickPaint.measureText(last), tickY, tickPaint)
            }
        }

        // Top model progress bar
        if (snap.topModel.isNotEmpty()) {
            val barY = h - pad - 6f * dp
            val barH = 5f * dp
            val pct = "${(snap.topModelShare * 100).roundToInt()}%"
            val modelLabelPaint = makeTextPaint(p.muted, 8.8f * dp, bold = false, tnum = false)
            val pctPaint = makeTextPaint(p.text, 8.8f * dp, bold = true, tnum = true)
            val pctW = pctPaint.measureText(pct)
            val modelName = ellipsize(snap.topModel, modelLabelPaint, max(20f, rr - rx - pctW - 6f * dp))
            canvas.drawText(modelName, rx, barY - 4f * dp, modelLabelPaint)
            canvas.drawText(pct, rr - pctW, barY - 4f * dp, pctPaint)

            val trackPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = p.track }
            val fillPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = p.chartAlt }
            canvas.drawRoundRect(RectF(rx, barY, rr, barY + barH), barH / 2f, barH / 2f, trackPaint)
            val fw = ((rr - rx) * snap.topModelShare.toFloat().coerceIn(0f, 1f)).coerceAtLeast(if (snap.topModelShare > 0) barH else 0f)
            if (fw > 0f) {
                canvas.drawRoundRect(RectF(rx, barY, rx + fw, barY + barH), barH / 2f, barH / 2f, fillPaint)
            }
        }
    }

    private fun drawMetricCell(
        canvas: Canvas,
        p: Palette,
        x: Float,
        y: Float,
        maxW: Float,
        label: String,
        value: String,
        valueColor: Int,
        dp: Float,
        highlight: Boolean,
    ) {
        val labelPaint = makeTextPaint(if (highlight) p.accentText else p.muted, 9.5f * dp, bold = highlight, tnum = false)
        val valPaint = makeTextPaint(valueColor, 17f * dp, bold = true, tnum = true)
        canvas.drawText(ellipsize(label, labelPaint, maxW - 6f * dp), x, y + 12f * dp, labelPaint)
        val fitted = ellipsize(value, valPaint, maxW - 6f * dp)
        if (valPaint.measureText(value) > maxW - 6f * dp) {
            valPaint.textSize = 14f * dp
        }
        canvas.drawText(fitted, x, y + 34f * dp, valPaint)
    }

    private fun drawBarChart(
        canvas: Canvas,
        p: Palette,
        trends: List<TrendBar>,
        costMode: Boolean,
        barColor: Int,
        left: Float,
        top: Float,
        right: Float,
        bottom: Float,
        dp: Float,
    ) {
        val baselinePaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = p.hair
            strokeWidth = max(1f, 1f * dp)
        }
        canvas.drawLine(left, bottom, right, bottom, baselinePaint)
        if (trends.isEmpty() || right <= left || bottom <= top) return

        val values = trends.map { if (costMode) it.costVal else it.tokens.toDouble() }
        val maxVal = values.maxOrNull()?.takeIf { it > 0.0 } ?: 1.0
        val count = values.size
        val slotW = (right - left) / count.toFloat()
        val barW = min(20f * dp, max(4f * dp, slotW * 0.62f))
        val plotH = max(8f * dp, bottom - top - 3f * dp)
        val barPaint = Paint(Paint.ANTI_ALIAS_FLAG)

        values.forEachIndexed { i, v ->
            val ratio = (v / maxVal).coerceIn(0.0, 1.0).toFloat()
            val bh = if (v > 0.0) max(3.5f * dp, ratio * plotH) else 2f * dp
            val bx = left + i * slotW + (slotW - barW) / 2f
            val by = bottom - bh
            barPaint.color = if (v <= 0.0) p.track else barColor
            val cr = barW / 3f
            canvas.drawRoundRect(RectF(bx, by, bx + barW, bottom), cr, cr, barPaint)
        }
    }

    private fun drawRefreshGlyph(canvas: Canvas, p: Palette, cx: Float, cy: Float, r: Float, dp: Float) {
        val bgPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = p.track }
        canvas.drawCircle(cx, cy, r, bgPaint)

        val arcR = r * 0.48f
        val stroke = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = p.muted
            style = Paint.Style.STROKE
            strokeWidth = max(1.3f, 1.35f * dp)
            strokeCap = Paint.Cap.ROUND
        }
        canvas.drawArc(RectF(cx - arcR, cy - arcR, cx + arcR, cy + arcR), -40f, 275f, false, stroke)
        // Small arrowhead tip
        val tipX = cx + arcR * 0.72f
        val tipY = cy - arcR * 0.65f
        canvas.drawLine(tipX, tipY, tipX - 2.6f * dp, tipY + 0.4f * dp, stroke)
        canvas.drawLine(tipX, tipY, tipX - 0.5f * dp, tipY - 2.5f * dp, stroke)
    }

    private fun isDark(context: Context, appearance: String): Boolean = when (appearance) {
        "dark" -> true
        "light" -> false
        else -> (context.resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES
    }

    private fun makeTextPaint(color: Int, sizePx: Float, bold: Boolean, tnum: Boolean): TextPaint =
        TextPaint(Paint.ANTI_ALIAS_FLAG).apply {
            this.color = color
            textSize = sizePx
            typeface = if (bold) Typeface.create(Typeface.DEFAULT, Typeface.BOLD) else Typeface.DEFAULT
            if (tnum) {
                fontFeatureSettings = "tnum"
            }
        }

    private fun baselineCenter(paint: TextPaint, cy: Float): Float {
        val fm = paint.fontMetrics
        return cy - (fm.ascent + fm.descent) / 2f
    }

    private fun ellipsize(text: String, paint: TextPaint, maxW: Float): String {
        if (maxW <= 0f) return ""
        return TextUtils.ellipsize(text, paint, maxW, TextUtils.TruncateAt.END).toString()
    }
}
