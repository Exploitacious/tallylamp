package tallylamp.tv.probe

import android.app.Activity
import android.graphics.Bitmap
import android.os.Handler
import android.os.HandlerThread
import android.os.SystemClock
import android.view.FrameMetrics
import android.view.KeyEvent
import android.view.PixelCopy
import android.view.SurfaceView
import android.view.Window
import kotlinx.coroutines.delay
import kotlinx.coroutines.suspendCancellableCoroutine
import org.json.JSONObject
import java.util.Collections
import kotlin.coroutines.resume

/** How long the app takes for each of its own frames, as the system counts it. The picture under it is not part of that. */
class Frames(private val activity: Activity) {
    private val thread = HandlerThread("frames").apply { start() }
    private val handler = Handler(thread.looper)

    class Seen(val total: List<Long>, val draw: List<Long>, val lost: Int) {
        /** Microseconds. */
        fun json(): JSONObject = JSONObject().put("totalUs", total.spread()).put("drawUs", draw.spread())
            .put("over16ms", total.count { it > 16_667 }).put("over33ms", total.count { it > 33_333 }).put("notCounted", lost)
    }

    suspend fun during(what: suspend () -> Unit): Seen {
        val total = Collections.synchronizedList(ArrayList<Long>())
        val draw = Collections.synchronizedList(ArrayList<Long>())
        var lost = 0
        val listener = Window.OnFrameMetricsAvailableListener { _, m, dropped ->
            val copy = FrameMetrics(m)
            total += copy.getMetric(FrameMetrics.TOTAL_DURATION) / 1000
            draw += copy.getMetric(FrameMetrics.DRAW_DURATION) / 1000
            lost += dropped
        }
        activity.window.addOnFrameMetricsAvailableListener(listener, handler)
        try {
            what()
        } finally {
            activity.window.removeOnFrameMetricsAvailableListener(listener)
        }
        return Seen(total.toList(), draw.toList(), lost)
    }

    fun close() {
        thread.quitSafely()
    }
}

/** A key that is held, as the system repeats it: once, after 400 ms again, and then every 50 ms. */
suspend fun Activity.hold(code: Int, forMs: Long) {
    val down = SystemClock.uptimeMillis()
    var n = 0
    while (SystemClock.uptimeMillis() - down < forMs) {
        dispatchKeyEvent(KeyEvent(down, SystemClock.uptimeMillis(), KeyEvent.ACTION_DOWN, code, n))
        delay(if (n++ == 0) 400 else 50)
    }
    dispatchKeyEvent(KeyEvent(down, SystemClock.uptimeMillis(), KeyEvent.ACTION_UP, code, 0))
}

/** How bright the picture on a surface is, 0 to 255; null when the surface has none. Black is what we want to catch. */
suspend fun SurfaceView.brightness(on: Handler): Int? {
    if (!holder.surface.isValid) return null
    val small = Bitmap.createBitmap(32, 18, Bitmap.Config.ARGB_8888)
    val ok = suspendCancellableCoroutine { go ->
        try {
            PixelCopy.request(this, small, { go.resume(it == PixelCopy.SUCCESS) }, on)
        } catch (_: IllegalArgumentException) {
            go.resume(false) // the surface went away between the question and here
        }
    }
    if (!ok) return null
    val dots = IntArray(32 * 18).also { small.getPixels(it, 0, 32, 0, 0, 32, 18) }
    return dots.maxOf { maxOf(it shr 16 and 255, it shr 8 and 255, it and 255) }
}
