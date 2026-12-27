package tallylamp.tv

import android.graphics.Bitmap
import android.os.SystemClock
import android.view.KeyEvent
import android.view.View
import android.view.ViewGroup
import android.view.accessibility.AccessibilityNodeInfo
import androidx.compose.ui.node.RootForTest
import androidx.compose.ui.semantics.SemanticsNode
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getAllSemanticsNodes
import androidx.compose.ui.semantics.getOrNull
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry
import androidx.test.runner.lifecycle.Stage
import java.io.File
import org.junit.Assert.assertTrue

/** The hands and eyes of a test: keys as a remote sends them, and pictures of all that is on the screen, the video included. */
object Hands {
    private val runner = InstrumentationRegistry.getInstrumentation()
    @Suppress("DEPRECATION") // the one place a test may write that adb may read, on every Android there is
    private val shots by lazy { File(runner.targetContext.externalMediaDirs.first(), "shots").apply { mkdirs() } }

    /** No finger is faster than this, and what comes sooner after a release is taken for a bouncing switch (KeyEngine). */
    fun press(vararg codes: Int) = codes.forEach { code ->
        runner.sendKeyDownUpSync(code)
        runner.waitForIdleSync()
        SystemClock.sleep(60)
    }

    /** As a finger that stays on the button: the system repeats it, first after 400 ms and then every 50. */
    fun hold(code: Int, ms: Long = 800, after: Long = Long.MAX_VALUE, does: () -> Unit = {}) {
        val at = SystemClock.uptimeMillis()
        fun send(action: Int, repeat: Int = 0) = runner.sendKeySync(KeyEvent(at, SystemClock.uptimeMillis(), action, code, repeat))
        send(KeyEvent.ACTION_DOWN)
        SystemClock.sleep(400)
        var n = 0
        var done = false
        while (SystemClock.uptimeMillis() - at < ms) {
            if (!done && SystemClock.uptimeMillis() - at >= after) { // something happens under the finger
                done = true
                onMain(does)
            }
            send(KeyEvent.ACTION_DOWN, ++n)
            SystemClock.sleep(50)
        }
        send(KeyEvent.ACTION_UP)
        runner.waitForIdleSync()
    }

    /** What is on the screen, as somebody hears it who cannot see it: the text of all there is, in our window. */
    private fun nodes(): List<AccessibilityNodeInfo> = buildList {
        fun walk(n: AccessibilityNodeInfo?) {
            if (n == null || !n.refresh()) return // what Android has kept of it may be a second old
            add(n)
            for (i in 0 until n.childCount) walk(n.getChild(i))
        }
        walk(runner.uiAutomation.rootInActiveWindow)
    }

    private fun AccessibilityNodeInfo.says(): String = listOfNotNull(contentDescription, text).joinToString(" ") + (0 until childCount).joinToString("") { i -> getChild(i)?.also { it.refresh() }?.says()?.let { " $it" }.orEmpty() }

    val words: String get() = nodes().mapNotNull { it.text ?: it.contentDescription }.joinToString(" | ")

    /** What has focus says this, with everything in it. */
    val focused: String get() = nodes().lastOrNull { it.isFocused }?.says().orEmpty()

    /** Something has the keys. The guide says nothing of what it draws, so this is all one can ask there. */
    val anything: Boolean get() = nodes().any { it.isFocused }

    /**
     * The same in no time, for a test that looks after every press: read from what the app itself says of its screen, and not through the services of the box. Empty: nothing has the focus. A thing
     * without a word to it is "?".
     */
    val ringOn: String
        get() = onMain {
            val windows = ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).map { it.window.decorView }
            windows.firstNotNullOfOrNull { roots(it).firstNotNullOfOrNull { root -> root.semanticsOwner.getAllSemanticsNodes(mergingEnabled = true).lastOrNull { n -> n.config.getOrNull(SemanticsProperties.Focused) == true } } }
                ?.let { n -> says(n).trim().ifEmpty { "?" } }.orEmpty()
        }

    /** How high each thing on the screen stands that is heard as one of [names], in pixels. */
    fun heights(vararg names: String): Map<String, Int> = nodes().filter { it.contentDescription?.toString() in names }.associate { n -> "${n.contentDescription}" to android.graphics.Rect().also(n::getBoundsInScreen).height() }

    /** Words that do not fit where they stand, as the app itself laid them out: each whole. */
    val cut: Set<String>
        get() = onMain {
            ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).flatMap { roots(it.window.decorView) }.flatMap { it.semanticsOwner.getAllSemanticsNodes(mergingEnabled = false) }.mapNotNull { n ->
                val laid = ArrayList<androidx.compose.ui.text.TextLayoutResult>()
                n.config.getOrNull(androidx.compose.ui.semantics.SemanticsActions.GetTextLayoutResult)?.action?.invoke(laid)
                laid.firstOrNull()?.takeIf { t -> (0 until t.lineCount).any(t::isLineEllipsized) || t.getLineEnd(t.lineCount - 1) < t.layoutInput.text.length }?.layoutInput?.text?.text
            }.toSet()
        }

    private fun roots(v: View): List<RootForTest> = listOfNotNull(v as? RootForTest) + ((v as? ViewGroup)?.let { g -> (0 until g.childCount).flatMap { roots(g.getChildAt(it)) } }.orEmpty())
    private fun says(n: SemanticsNode): String =
        (n.config.getOrNull(SemanticsProperties.ContentDescription).orEmpty() + n.config.getOrNull(SemanticsProperties.Text).orEmpty().map { it.text }).joinToString(" ") + n.children.joinToString("") { " " + says(it) }

    fun sees(what: String, ms: Long = 20_000) = wait({ "\"$what\" on the screen, where there is: $words" }, ms) { what in words }
    fun find(what: Regex): String? = what.find(words)?.value
    fun focusOn(what: String, ms: Long = 5000) = wait({ "$what has focus, and not \"$focused\"" }, ms) { Regex("(^| )${Regex.escape(what)}( |$)").containsMatchIn(focused) }

    /** Down through a menu until this has focus. */
    fun walkTo(what: String, most: Int = 40) {
        for (n in 0 until most) {
            if (what in focused) return
            press(KeyEvent.KEYCODE_DPAD_DOWN)
        }
        throw AssertionError("$what is nowhere in this menu, where \"$focused\" has focus")
    }

    private fun wait(what: () -> String, ms: Long, ok: () -> Boolean) {
        val end = SystemClock.elapsedRealtime() + ms
        while (!ok()) {
            if (SystemClock.elapsedRealtime() > end) throw AssertionError("${what()}: not within ${ms / 1000} s")
            SystemClock.sleep(50)
        }
        runner.waitForIdleSync()
    }

    /** Presses until what has focus begins with [what], as somebody does who looks at the ring after each press. */
    fun walk(code: Int, what: String, most: Int = 12) {
        for (i in 0..most) {
            if (focused.trim().startsWith(what)) return
            if (i == most) break
            val was = focused
            press(code)
            val end = SystemClock.elapsedRealtime() + 1000
            while (focused.let { it == was || it.isBlank() } && SystemClock.elapsedRealtime() < end) SystemClock.sleep(30)
        }
        throw AssertionError("$what is not reached: the ring is on \"$focused\"")
    }

    fun shell(command: String) = runner.uiAutomation.executeShellCommand(command).use { android.os.ParcelFileDescriptor.AutoCloseInputStream(it).readBytes().decodeToString() }

    fun <T> onMain(what: () -> T): T {
        if (android.os.Looper.myLooper() == android.os.Looper.getMainLooper()) return what()
        var out: Result<T>? = null
        runner.runOnMainSync { out = runCatching(what) }
        return out!!.getOrThrow()
    }

    fun until(what: String, ms: Long = 30_000, ok: () -> Boolean) {
        val end = SystemClock.elapsedRealtime() + ms
        while (!onMain(ok)) {
            assertTrue("$what: not within ${ms / 1000} s", SystemClock.elapsedRealtime() < end)
            SystemClock.sleep(50)
        }
        runner.waitForIdleSync()
    }

    /** Something the house or its phone says, which is asked for here and not on the thread the app draws on. */
    fun eventually(what: String, ms: Long = 30_000, ok: () -> Boolean) {
        val end = SystemClock.elapsedRealtime() + ms
        while (!ok()) {
            assertTrue("$what: not within ${ms / 1000} s", SystemClock.elapsedRealtime() < end)
            SystemClock.sleep(150)
        }
    }

    /** The server is ended and started again, as with an update of it. app/evening.sh does that when it reads this. */
    fun anewTheHouse(answers: () -> Boolean) {
        android.util.Log.i("Evening", "the house starts anew")
        eventually("the house has gone") { !answers() }
        eventually("and is there again", 60_000) { answers() }
    }

    fun shot(name: String): Bitmap {
        SystemClock.sleep(250) // what moves has come to rest
        return keep(name, now())
    }

    /** The screen as it is at this moment. Writing it down takes a second on a busy machine, so whoever wants two of them in a row does that afterwards. */
    fun now(): Bitmap = checkNotNull(runner.uiAutomation.takeScreenshot()) { "no picture of the screen" }

    fun keep(name: String, it: Bitmap): Bitmap {
        File(shots, "$name.png").outputStream().use { out -> it.compress(Bitmap.CompressFormat.PNG, 100, out) }
        return it
    }

    /** The same once the screen has stopped changing but for a video, which a slow emulator needs longer for than what moves on it. */
    fun picture(name: String): Bitmap {
        SystemClock.sleep(900)
        return shot(name)
    }

    /** How many different colors a part of the screen has, in shares of it from 0 to 1: one for a flat page, many for a video. */
    fun colors(b: Bitmap, left: Double, top: Double, right: Double, bottom: Double): Int {
        val soft = b.copy(Bitmap.Config.ARGB_8888, false)
        val seen = HashSet<Int>()
        for (y in 0 until 40) for (x in 0 until 40) {
            val p = soft.getPixel(((left + (right - left) * x / 40) * b.width).toInt(), ((top + (bottom - top) * y / 40) * b.height).toInt())
            seen += p and 0xF0F0F0
        }
        return seen.size
    }

    /** A rule: what stood on the screen when a test came to grief. */
    class WhenItFails : org.junit.rules.TestWatcher() {
        override fun failed(e: Throwable, d: org.junit.runner.Description) {
            shot("fail-${d.methodName}")
        }
    }
}
