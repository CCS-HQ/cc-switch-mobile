package ccswitch_mobile.internal.widget

import android.appwidget.AppWidgetManager
import android.content.ComponentName
import android.content.Context
import android.os.Handler
import android.os.Looper
import dev.mygo.Native
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

fun makeBridge(): Bridge = AndroidWidgetBridge()

private class AndroidWidgetBridge : Bridge {
    private val context: Context get() = Native.context

    override fun sync(snap: Snapshot) {
        WidgetStore.save(context, snap)
        WidgetUpdater.renderAll(context)
    }

    override fun canPin(): Boolean {
        return try {
            val mgr = AppWidgetManager.getInstance(context)
            mgr.isRequestPinAppWidgetSupported
        } catch (_: Throwable) {
            false
        }
    }

    override fun requestPin(kind: String): Boolean {
        val ctx = context
        val mgr = AppWidgetManager.getInstance(ctx)
        if (!mgr.isRequestPinAppWidgetSupported) return false

        val cls = if (kind == "wide") {
            UsageWideWidgetProvider::class.java
        } else {
            UsageCompactWidgetProvider::class.java
        }
        val provider = ComponentName(ctx, cls)

        if (Looper.myLooper() == Looper.getMainLooper()) {
            return runCatching { mgr.requestPinAppWidget(provider, null, null) }.getOrDefault(false)
        }
        var ok = false
        val latch = CountDownLatch(1)
        Handler(Looper.getMainLooper()).post {
            ok = runCatching { mgr.requestPinAppWidget(provider, null, null) }.getOrDefault(false)
            latch.countDown()
        }
        latch.await(2, TimeUnit.SECONDS)
        return ok
    }
}
