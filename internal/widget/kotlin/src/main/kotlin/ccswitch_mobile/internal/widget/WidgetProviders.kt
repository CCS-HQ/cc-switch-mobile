package ccswitch_mobile.internal.widget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Bundle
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
            val opts = mgr.getAppWidgetOptions(id)
            val minW = opts.getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_WIDTH, if (wide) 300 else 160)
            val minH = opts.getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_HEIGHT, 160)
            val bmp = WidgetRenderer.render(context, snap, wide, minW, minH)

            val views = RemoteViews(context.packageName, R.layout.ccswitch_widget_canvas)
            views.setImageViewBitmap(R.id.ccswitch_widget_image, bmp)

            val openIntent = Intent(Intent.ACTION_VIEW, Uri.parse("ccswitch-mobile://open?tab=usage")).apply {
                setPackage(context.packageName)
                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP)
            }
            val openPI = PendingIntent.getActivity(
                context,
                if (wide) 2102 else 2101,
                openIntent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
            views.setOnClickPendingIntent(R.id.ccswitch_widget_tap_open, openPI)

            val refreshIntent = Intent(context, cls).apply {
                action = ACTION_REFRESH
            }
            val refreshPI = PendingIntent.getBroadcast(
                context,
                if (wide) 2202 else 2201,
                refreshIntent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
            views.setOnClickPendingIntent(R.id.ccswitch_widget_tap_refresh, refreshPI)

            mgr.updateAppWidget(id, views)
        }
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
        WidgetUpdater.renderProvider(context, appWidgetManager, this.javaClass, wide, snap)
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
        WidgetUpdater.renderProvider(context, appWidgetManager, this.javaClass, wide, snap)
    }
}

class UsageCompactWidgetProvider : BaseUsageWidgetProvider(wide = false)
class UsageWideWidgetProvider : BaseUsageWidgetProvider(wide = true)
