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
import tallylamp.core.pages.Page
import tallylamp.core.tune.Phase
import tallylamp.core.watch.After
import tallylamp.core.watch.Shows
import tallylamp.tv.box.Tv
import tallylamp.tv.box.tv
import tallylamp.tv.guide.GuideDesk
import tallylamp.tv.guide.On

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
        get() = laidOut { t -> (0 until t.lineCount).any(t::isLineEllipsized) || t.getLineEnd(t.lineCount - 1) < t.layoutInput.text.length }

    /** Where words stand that have [what] in them, read from the app itself: in no time, for what is gone again before the services of a busy box have told of it. */
    fun stands(what: String): android.graphics.Rect? = onMain {
        ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).flatMap { roots(it.window.decorView) }.flatMap { it.semanticsOwner.getAllSemanticsNodes(mergingEnabled = false) }
            .firstOrNull { n -> n.config.getOrNull(SemanticsProperties.Text).orEmpty().any { what in it.text } }
            ?.boundsInRoot?.let { android.graphics.Rect(it.left.toInt(), it.top.toInt(), it.right.toInt(), it.bottom.toInt()) }
    }

    /** Where what is heard as [what] stands, read the same way: a button or a picture that is drawn and has no words. */
    fun heard(what: String): android.graphics.Rect? = onMain {
        ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).flatMap { roots(it.window.decorView) }.flatMap { it.semanticsOwner.getAllSemanticsNodes(mergingEnabled = false) }
            .firstOrNull { n -> n.config.getOrNull(SemanticsProperties.ContentDescription).orEmpty().any { what in it } }
            ?.boundsInRoot?.let { android.graphics.Rect(it.left.toInt(), it.top.toInt(), it.right.toInt(), it.bottom.toInt()) }
    }

    /** Where each line of these words begins, from the left edge of their own box. */
    fun begins(text: String): List<Float> = onMain {
        ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).flatMap { roots(it.window.decorView) }.flatMap { it.semanticsOwner.getAllSemanticsNodes(mergingEnabled = false) }.firstNotNullOfOrNull { n ->
            val laid = ArrayList<androidx.compose.ui.text.TextLayoutResult>()
            n.config.getOrNull(androidx.compose.ui.semantics.SemanticsActions.GetTextLayoutResult)?.action?.invoke(laid)
            laid.firstOrNull()?.takeIf { it.layoutInput.text.text == text }
        }?.let { t -> (0 until t.lineCount).map(t::getLineLeft) }.orEmpty()
    }

    /** Words of which a line ends inside a word. */
    val broken: Set<String>
        get() = laidOut { t -> (0 until t.lineCount - 1).any { t.layoutInput.text[t.getLineEnd(it) - 1].let { c -> !c.isWhitespace() && c != '-' } } }

    private fun laidOut(such: (androidx.compose.ui.text.TextLayoutResult) -> Boolean): Set<String> = onMain {
        ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).flatMap { roots(it.window.decorView) }.flatMap { it.semanticsOwner.getAllSemanticsNodes(mergingEnabled = false) }.mapNotNull { n ->
            val laid = ArrayList<androidx.compose.ui.text.TextLayoutResult>()
            n.config.getOrNull(androidx.compose.ui.semantics.SemanticsActions.GetTextLayoutResult)?.action?.invoke(laid)
            laid.firstOrNull()?.takeIf(such)?.layoutInput?.text?.text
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

    /** Where each thing stands whose own words are [what] and no more. */
    fun places(what: String): List<android.graphics.Rect> = nodes().filter { (it.text ?: it.contentDescription)?.toString() == what }.map { n -> android.graphics.Rect().also(n::getBoundsInScreen) }

    /** Where the words [what] stand on the screen, for a test that looks whether one thing lies over another. */
    fun where(what: String): android.graphics.Rect? = nodes().firstOrNull { what in (it.text ?: it.contentDescription ?: "") }?.let { n -> android.graphics.Rect().also(n::getBoundsInScreen) }

    /**
     * A rule, on every class that presses keys (RingRulesTest): what stood on the screen when a test came to grief, and that something was selected all the way through. While a page, a sheet or a row of the
     * bar is up, a remote whose keys lead nowhere looks dead, so more than a second of that fails the test whatever it was about.
     */
    class WhenItFails : org.junit.rules.TestWatcher() {
        private var watch: Ring? = null

        override fun starting(d: org.junit.runner.Description) {
            watch = Ring(d.methodName).also { it.start() }
        }

        override fun succeeded(d: org.junit.runner.Description) {
            watch?.ends()
            watch?.lost?.let { throw AssertionError(it) }
        }

        override fun failed(e: Throwable, d: org.junit.runner.Description) {
            watch?.ends()
            shot("fail-${d.methodName}")
        }

        override fun finished(d: org.junit.runner.Description) {
            watch?.ends()
        }
    }

    /** Looks a few times a second, by what the app itself knows of its screen. */
    private class Ring(private val test: String) : Thread("ring") {
        @Volatile
        private var on = true

        /** The first time that nothing was selected for too long, in words; null while that has not happened. */
        @Volatile
        var lost: String? = null
            private set

        override fun run() {
            var since = 0L
            var looks = 0
            while (on && lost == null) {
                SystemClock.sleep(150)
                val bare = runCatching { onMain { bare() } }.getOrNull()
                if (bare == null || !on) {
                    looks = 0
                    continue
                }
                if (looks++ == 0) since = SystemClock.uptimeMillis()
                // Looks as well as time: a look that came late on a busy machine says nothing about the time between, in which the app may only have been drawing a page for the first time.
                if (looks >= 6 && SystemClock.uptimeMillis() - since > 1000) {
                    lost = "nothing was selected for more than a second $bare"
                    android.util.Log.e("Ring", "$test: $lost")
                    runCatching { keep("ring-$test", now()) }
                }
            }
        }

        fun ends() {
            on = false
            join(5000)
        }

        /** Where the screen stands with nothing selected; null when something is, or when nothing has to be. */
        private fun bare(): String? {
            val tv = InstrumentationRegistry.getInstrumentation().targetContext.tv
            if (!tv.isShown) return null
            // Another window over ours has the keys, such as a page of Android's own that leaves a strip of us showing: nothing of ours has to be selected then.
            if (ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).none { it.window.decorView.hasWindowFocus() }) return null
            val page = tv.pages.top
            val state = tv.hub.value?.tuner?.state?.value
            val over = tv.sheets.any || tv.locks.asks != null || tv.corner.entered || tv.notices.held
            // Over the full picture there is only something to select while something lies there: the bar, a list, or a question.
            val watching = page == Page.Watching && state != null &&
                (tv.watch.over.shows == Shows.BAR || tv.watch.list != null || state.question != null || state.trouble != null || tv.watch.after is After.Over || state.card == null && state.phase == Phase.IDLE)
            if (!over && page == Page.Watching && !watching) return null
            if (ringOn.isNotEmpty() || drawn(tv)) return null
            return "on ${page.id}, sheets ${tv.sheets.all.map { it.id }}, bar ${tv.watch.over.row.takeIf { tv.watch.over.shows == Shows.BAR }}, list ${tv.watch.list}, notice ${tv.notices.now?.say}"
        }

        /** The guide and the lists draw their selection by hand. */
        private fun drawn(tv: Tv): Boolean {
            val desk = GuideDesk.now ?: return false
            if (tv.sheets.any || tv.locks.asks != null || tv.corner.entered || tv.pages.top != Page.Guide && tv.watch.list == null) return false
            return when (desk.on) {
                On.GRID -> desk.grid.channel != null
                On.GROUPS -> desk.groups.isNotEmpty() || desk.room.noGroups != null // or the lit "Try again" where there are none
                On.PROGRAMS -> desk.programs.days?.all?.isNotEmpty() == true
                else -> false
            }
        }
    }
}
