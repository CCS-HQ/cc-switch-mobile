package ccswitch_mobile.internal.widget

import android.content.Context
import org.json.JSONArray
import org.json.JSONObject

internal object WidgetStore {
    private const val PREFS_NAME = "ccswitch.widget"
    private const val KEY_SNAPSHOT = "snapshot_v1"

    fun save(context: Context, snap: Snapshot) {
        val root = JSONObject().apply {
            put("paired", snap.paired)
            put("online", snap.online)
            put("deviceName", snap.deviceName)
            put("rangePreset", snap.rangePreset)
            put("rangeLabel", snap.rangeLabel)
            put("appType", snap.appType)
            put("appLabel", snap.appLabel)
            put("metric", snap.metric)
            put("appearance", snap.appearance)
            put("lang", snap.lang)
            put("tokensText", snap.tokensText)
            put("inOutText", snap.inOutText)
            put("costText", snap.costText)
            put("requestsText", snap.requestsText)
            put("cacheHitText", snap.cacheHitText)
            put("successText", snap.successText)
            put("topModel", snap.topModel)
            put("topModelShare", snap.topModelShare)
            put("topModelMeta", snap.topModelMeta)
            put("updatedText", snap.updatedText)
            put("updatedAtMs", snap.updatedAtMs)
            put("currency", snap.currency)
            put("rateCNY", snap.rateCNY)
            put("rateEUR", snap.rateEUR)
            put("rateJPY", snap.rateJPY)
            put("endpointHost", snap.endpointHost)
            put("knownHosts", JSONArray(snap.knownHosts))
            put("authToken", snap.authToken)
            val arr = JSONArray()
            for (t in snap.trends) {
                arr.put(
                    JSONObject().apply {
                        put("label", t.label)
                        put("tokens", t.tokens)
                        put("costVal", t.costVal)
                        put("requests", t.requests)
                    },
                )
            }
            put("trends", arr)
        }
        context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
            .edit()
            .putString(KEY_SNAPSHOT, root.toString())
            .apply()
    }

    fun load(context: Context): Snapshot {
        val raw = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
            .getString(KEY_SNAPSHOT, null)
            ?: return emptySnapshot()
        return try {
            val obj = JSONObject(raw)
            val knownArr = obj.optJSONArray("knownHosts") ?: JSONArray()
            val known = ArrayList<String>(knownArr.length())
            for (i in 0 until knownArr.length()) {
                val h = knownArr.optString(i)
                if (h.isNotEmpty()) known.add(h)
            }
            val trendArr = obj.optJSONArray("trends") ?: JSONArray()
            val trends = ArrayList<TrendBar>(trendArr.length())
            for (i in 0 until trendArr.length()) {
                val o = trendArr.optJSONObject(i) ?: continue
                trends.add(
                    TrendBar(
                        label = o.optString("label"),
                        tokens = o.optLong("tokens"),
                        costVal = o.optDouble("costVal", 0.0),
                        requests = o.optLong("requests"),
                    ),
                )
            }
            Snapshot(
                paired = obj.optBoolean("paired", false),
                online = obj.optBoolean("online", false),
                deviceName = obj.optString("deviceName"),
                rangePreset = obj.optString("rangePreset", "7d"),
                rangeLabel = obj.optString("rangeLabel", "7天"),
                appType = obj.optString("appType", "all"),
                appLabel = obj.optString("appLabel", "全部"),
                metric = obj.optString("metric", "tokens"),
                appearance = obj.optString("appearance", "system"),
                lang = obj.optString("lang", "zh"),
                tokensText = obj.optString("tokensText", "—"),
                inOutText = obj.optString("inOutText"),
                costText = obj.optString("costText", "—"),
                requestsText = obj.optString("requestsText", "—"),
                cacheHitText = obj.optString("cacheHitText", "—"),
                successText = obj.optString("successText"),
                topModel = obj.optString("topModel"),
                topModelShare = obj.optDouble("topModelShare", 0.0),
                topModelMeta = obj.optString("topModelMeta"),
                updatedText = obj.optString("updatedText", "—"),
                updatedAtMs = obj.optLong("updatedAtMs", 0L),
                currency = obj.optString("currency", "USD"),
                rateCNY = obj.optDouble("rateCNY", 7.2),
                rateEUR = obj.optDouble("rateEUR", 0.92),
                rateJPY = obj.optDouble("rateJPY", 152.0),
                endpointHost = obj.optString("endpointHost"),
                knownHosts = known,
                authToken = obj.optString("authToken"),
                trends = trends,
            )
        } catch (_: Throwable) {
            emptySnapshot()
        }
    }

    private fun emptySnapshot() = Snapshot(
        paired = false,
        online = false,
        deviceName = "",
        rangePreset = "7d",
        rangeLabel = "7天",
        appType = "all",
        appLabel = "全部",
        metric = "tokens",
        appearance = "system",
        lang = "zh",
        tokensText = "—",
        inOutText = "",
        costText = "—",
        requestsText = "—",
        cacheHitText = "—",
        successText = "",
        topModel = "",
        topModelShare = 0.0,
        topModelMeta = "",
        updatedText = "—",
        updatedAtMs = 0L,
        currency = "USD",
        rateCNY = 7.2,
        rateEUR = 0.92,
        rateJPY = 152.0,
        endpointHost = "",
        knownHosts = emptyList(),
        authToken = "",
        trends = emptyList(),
    )
}
