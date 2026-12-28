package ccswitch_mobile.internal.widget

import android.content.Context
import java.io.BufferedReader
import java.io.InputStreamReader
import java.net.HttpURLConnection
import java.net.Proxy
import java.net.URL
import java.net.URLEncoder
import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Date
import java.util.Locale
import org.json.JSONObject

internal object WidgetNetwork {
    fun refreshFromLanIfConfigured(context: Context): Snapshot {
        val current = WidgetStore.load(context)
        if (!current.paired || current.authToken.isEmpty()) {
            return current
        }
        val candidates = ArrayList<String>()
        if (current.endpointHost.isNotEmpty()) {
            candidates.add(current.endpointHost)
        }
        for (h in current.knownHosts) {
            if (h.isNotEmpty() && !candidates.contains(h)) {
                candidates.add(h)
            }
        }
        if (candidates.isEmpty()) {
            return current
        }

        val (startSec, endSec) = resolveRange(current.rangePreset)
        val appParam = if (current.appType.isNotEmpty() && current.appType != "all") {
            "&appType=" + URLEncoder.encode(current.appType, "UTF-8")
        } else {
            ""
        }

        for (rawHost in candidates) {
            val baseUrl = if (rawHost.startsWith("http://") || rawHost.startsWith("https://")) {
                rawHost.trimEnd('/')
            } else {
                "http://$rawHost"
            }
            val rangeParams = if (startSec > 0L) "startDate=$startSec&endDate=$endSec" else "endDate=$endSec"
            val urlStr = "$baseUrl/api/v1/usage/overview?$rangeParams$appParam"
            val updated = fetchOnce(urlStr, current, rawHost)
            if (updated != null) {
                WidgetStore.save(context, updated)
                return updated
            }
        }

        val offline = current.copy(online = false)
        WidgetStore.save(context, offline)
        return offline
    }

    private fun fetchOnce(urlStr: String, base: Snapshot, endpoint: String): Snapshot? {
        var conn: HttpURLConnection? = null
        return try {
            val url = URL(urlStr)
            conn = (url.openConnection(Proxy.NO_PROXY) as HttpURLConnection).apply {
                requestMethod = "GET"
                connectTimeout = 1500
                readTimeout = 2500
                useCaches = false
                setRequestProperty("Authorization", "Bearer ${base.authToken}")
                setRequestProperty("Accept", "application/json")
            }
            if (conn.responseCode != HttpURLConnection.HTTP_OK) {
                return null
            }
            val body = BufferedReader(InputStreamReader(conn.inputStream, Charsets.UTF_8)).use { it.readText() }
            parseOverview(JSONObject(body), base, endpoint)
        } catch (_: Throwable) {
            null
        } finally {
            conn?.disconnect()
        }
    }

    private fun parseOverview(root: JSONObject, base: Snapshot, endpoint: String): Snapshot {
        val summary = root.optJSONObject("summary") ?: JSONObject()
        val currency = root.optString("currency").ifEmpty { base.currency.ifEmpty { "USD" } }
        val rates = root.optJSONObject("exchangeRates")
        val rateCNY = rates?.optDouble("CNY", base.rateCNY)?.takeIf { it > 0 } ?: base.rateCNY
        val rateEUR = rates?.optDouble("EUR", base.rateEUR)?.takeIf { it > 0 } ?: base.rateEUR
        val rateJPY = rates?.optDouble("JPY", base.rateJPY)?.takeIf { it > 0 } ?: base.rateJPY

        val realTotal = summary.optLong("realTotalTokens", 0L)
        val inTok = summary.optLong("totalInputTokens", 0L)
        val outTok = summary.optLong("totalOutputTokens", 0L)
        val totalReq = summary.optLong("totalRequests", 0L)
        val totalCost = summary.optString("totalCost", "0").toDoubleOrNull() ?: 0.0
        val cacheHit = summary.optDouble("cacheHitRate", 0.0)
        val successRate = summary.optDouble("successRate", 0.0)

        val models = root.optJSONArray("models")
        var topModel = ""
        var topShare = 0.0
        var topMeta = ""
        if (models != null && models.length() > 0) {
            val m = models.optJSONObject(0)
            if (m != null) {
                topModel = m.optString("model")
                val mTok = m.optLong("totalTokens", 0L)
                val mReq = m.optLong("requestCount", 0L)
                topShare = if (realTotal > 0) (mTok.toDouble() / realTotal.toDouble()).coerceIn(0.0, 1.0) else 0.0
                topMeta = "${fmtCompactTokens(mTok)} tok · $mReq req"
            }
        }

        val trendsJson = root.optJSONArray("trends")
        val allTrends = ArrayList<TrendBar>()
        if (trendsJson != null) {
            for (i in 0 until trendsJson.length()) {
                val pt = trendsJson.optJSONObject(i) ?: continue
                val date = pt.optString("date")
                val label = if (date.length >= 10) date.substring(5, 10) else date
                allTrends.add(
                    TrendBar(
                        label = label,
                        tokens = pt.optLong("totalTokens", 0L),
                        costVal = pt.optString("totalCost", "0").toDoubleOrNull() ?: 0.0,
                        requests = pt.optLong("requestCount", 0L),
                    ),
                )
            }
        }
        val trends = if (allTrends.size > 7) allTrends.subList(allTrends.size - 7, allTrends.size).toList() else allTrends
        val nowMs = System.currentTimeMillis()
        val clock = SimpleDateFormat("HH:mm", Locale.getDefault()).format(Date(nowMs))

        return base.copy(
            online = true,
            endpointHost = endpoint,
            currency = currency,
            rateCNY = rateCNY,
            rateEUR = rateEUR,
            rateJPY = rateJPY,
            tokensText = fmtCompactTokens(realTotal),
            inOutText = "In ${fmtCompactTokens(inTok)} · Out ${fmtCompactTokens(outTok)}",
            costText = fmtCost(totalCost, currency, rateCNY, rateEUR, rateJPY),
            requestsText = totalReq.toString(),
            cacheHitText = String.format(Locale.US, "%.1f%%", cacheHit * 100.0),
            successText = String.format(Locale.US, "%.1f%%", successRate),
            topModel = topModel,
            topModelShare = topShare,
            topModelMeta = topMeta,
            updatedAtMs = nowMs,
            updatedText = clock,
            trends = trends,
        )
    }

    private fun resolveRange(preset: String): Pair<Long, Long> {
        val nowMs = System.currentTimeMillis()
        val end = nowMs / 1000L
        val cal = Calendar.getInstance().apply {
            timeInMillis = nowMs
            set(Calendar.HOUR_OF_DAY, 0)
            set(Calendar.MINUTE, 0)
            set(Calendar.SECOND, 0)
            set(Calendar.MILLISECOND, 0)
        }
        val start = when (preset) {
            "today" -> cal.timeInMillis / 1000L
            "24h" -> end - 86400L
            "14d" -> {
                cal.add(Calendar.DAY_OF_YEAR, -13)
                cal.timeInMillis / 1000L
            }
            "30d" -> {
                cal.add(Calendar.DAY_OF_YEAR, -29)
                cal.timeInMillis / 1000L
            }
            "all" -> 0L
            else -> {
                cal.add(Calendar.DAY_OF_YEAR, -6)
                cal.timeInMillis / 1000L
            }
        }
        return start to end
    }

    private fun fmtCompactTokens(n: Long): String = when {
        n >= 1_000_000_000L -> String.format(Locale.US, "%.2fB", n / 1e9)
        n >= 1_000_000L -> String.format(Locale.US, "%.1fM", n / 1e6)
        n >= 10_000L -> String.format(Locale.US, "%.0fK", n / 1e3)
        n >= 1_000L -> String.format(Locale.US, "%.1fK", n / 1e3)
        else -> n.toString()
    }

    private fun fmtCost(usd: Double, currency: String, rCNY: Double, rEUR: Double, rJPY: Double): String {
        val (rate, sym) = when (currency) {
            "CNY" -> rCNY to "¥"
            "EUR" -> rEUR to "€"
            "JPY" -> rJPY to "¥"
            else -> 1.0 to "$"
        }
        val v = usd * rate
        return when {
            currency == "JPY" -> String.format(Locale.US, "%s%.0f", sym, v)
            v >= 100 -> String.format(Locale.US, "%s%.1f", sym, v)
            v >= 1 -> String.format(Locale.US, "%s%.2f", sym, v)
            v >= 0.01 -> String.format(Locale.US, "%s%.3f", sym, v)
            else -> String.format(Locale.US, "%s%.4f", sym, v)
        }
    }
}
