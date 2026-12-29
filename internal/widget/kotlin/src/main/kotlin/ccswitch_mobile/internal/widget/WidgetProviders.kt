package ccswitch_mobile.internal.widget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.util.SizeF
import android.widget.RemoteViews
import java.util.concurrent.Executors

internal object WidgetUpdater {
    const val ACTION_REFRESH = "com.ccswitch.mobile.widget.ACTION_REFRESH"
    val executor = Executors.newSingleThreadExecutor()

    fun renderAll(context: Context) {
        val snap = WidgetStore.load(context)
        val mgr = AppWidgetManager.getInstance(context)
        renderProvider(context, mgr, UsageCompactWidgetProvider::class.java, false, snap)
        renderProvider(context, mgr, UsageWideWidgetProvider::class.java, true, snap)
    }

    fun renderProvider(
        context: Context,
        mgr: AppWidgetManager,
        cls: Class<out AppWidgetProvider>,
        wide: Boolean,
        snap: Snapshot,
    ) {
        val ids = mgr.getAppWidgetIds(ComponentName(context, cls))
        if (ids.isEmpty()) return
        for (id in ids) {
            renderWidget(context, mgr, cls, id, wide, snap, null)
        }
    }

    fun renderWidget(
        context: Context,
        mgr: AppWidgetManager,
        cls: Class<out AppWidgetProvider>,
        id: Int,
        wide: Boolean,
        snap: Snapshot,
        optsOverride: Bundle? = null,
    ) {
        val openIntent = Intent(Intent.ACTION_VIEW, Uri.parse("ccswitch-mobile://open?tab=usage")).apply {
            setPackage(context.packageName)
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP)
        }
        val openPI = PendingIntent.getActivity(
            context,
            id * 10 + 1,
            openIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        val refreshIntent = Intent(context, cls).apply {
            action = ACTION_REFRESH
        }
        val refreshPI = PendingIntent.getBroadcast(
            context,
            id * 10 + 2,
            refreshIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        val opts = optsOverride ?: mgr.getAppWidgetOptions(id)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            @Suppress("DEPRECATION")
            val sizes = opts.getParcelableArrayList<SizeF>(AppWidgetManager.OPTION_APPWIDGET_SIZES)
            if (!sizes.isNullOrEmpty()) {
                val map = LinkedHashMap<SizeF, RemoteViews>()
                for (sz in sizes) {
                    if (sz.width <= 0f || sz.height <= 0f) continue
                    if (map.size >= 6) break
                    map[sz] = WidgetRenderer.buildRemoteViews(context, snap, sz.width, sz.height, openPI, refreshPI)
                }
                if (map.isNotEmpty()) {
                    mgr.updateAppWidget(id, RemoteViews(map))
                    return
                }
            }
        }

        val defaultW = if (wide) 300 else 160
        val defaultH = 156
        val minW = opts.getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_WIDTH, defaultW).let { if (it > 0) it else defaultW }.toFloat()
        val maxH = opts.getInt(AppWidgetManager.OPTION_APPWIDGET_MAX_HEIGHT, defaultH).let { if (it > 0) it else defaultH }.toFloat()
        val maxW = opts.getInt(AppWidgetManager.OPTION_APPWIDGET_MAX_WIDTH, minW.toInt()).let { if (it > 0) it else minW.toInt() }.toFloat()
        val minH = opts.getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_HEIGHT, defaultH).let { if (it > 0) it else defaultH }.toFloat()

        val landViews = WidgetRenderer.buildRemoteViews(context, snap, maxW, minH, openPI, refreshPI)
        val portViews = WidgetRenderer.buildRemoteViews(context, snap, minW, maxH, openPI, refreshPI)
        mgr.updateAppWidget(id, RemoteViews(landViews, portViews))
    }
}

abstract class BaseUsageWidgetProvider(private val wide: Boolean) : AppWidgetProvider() {
    override fun onReceive(context: Context, intent: Intent) {
        super.onReceive(context, intent)
        if (intent.action == WidgetUpdater.ACTION_REFRESH) {
            val pending = goAsync()
            val appCtx = context.applicationContext
            WidgetUpdater.executor.execute {
                try {
                    WidgetNetwork.refreshFromLanIfConfigured(appCtx)
                    WidgetUpdater.renderAll(appCtx)
                } finally {
                    pending.finish()
                }
            }
        }
    }

    override fun onUpdate(context: Context, appWidgetManager: AppWidgetManager, appWidgetIds: IntArray) {
        val snap = WidgetStore.load(context)
        for (id in appWidgetIds) {
            WidgetUpdater.renderWidget(context, appWidgetManager, this.javaClass, id, wide, snap, null)
        }
        if (snap.paired && snap.authToken.isNotEmpty()) {
            val pending = goAsync()
            val appCtx = context.applicationContext
            WidgetUpdater.executor.execute {
                try {
                    WidgetNetwork.refreshFromLanIfConfigured(appCtx)
                    WidgetUpdater.renderAll(appCtx)
                } finally {
                    pending.finish()
                }
            }
        }
    }

    override fun onAppWidgetOptionsChanged(
        context: Context,
        appWidgetManager: AppWidgetManager,
        appWidgetId: Int,
        newOptions: Bundle,
    ) {
        val snap = WidgetStore.load(context)
        WidgetUpdater.renderWidget(context, appWidgetManager, this.javaClass, appWidgetId, wide, snap, newOptions)
    }
}

class UsageCompactWidgetProvider : BaseUsageWidgetProvider(wide = false)
class UsageWideWidgetProvider : BaseUsageWidgetProvider(wide = true)
