package tallylamp.tv.probe

import android.content.Intent
import android.graphics.Bitmap
import android.os.SystemClock
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/**
 * Lets the probe run to its end and keeps pictures of what was on the screen. Alone it does what needs no server; with
 * arguments (server, cookie, runs, channels, interlaced, film, urls, rounds) it does what they say:
 *
 *     adb shell am instrument -w -e server http://10.0.2.2:9292 -e cookie ... -e runs zaps \
 *       io.github.exploitacious.tallylamp.test/androidx.test.runner.AndroidJUnitRunner
 */
class ProbeTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    private val runner = InstrumentationRegistry.getInstrumentation()

    @Test
    fun theProbeRunsToItsEnd() {
        val args = InstrumentationRegistry.getArguments()
        val intent = Intent(runner.targetContext, ProbeActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        for (k in listOf("server", "cookie", "runs", "channels", "interlaced", "film", "urls", "rounds", "keySeconds")) args.getString(k)?.let { intent.putExtra(k, it) }
        if (args.getString("runs") == null) intent.putExtra("runs", "facts,guide,shelf")
        val every = args.getString("shots")?.toLong() ?: 2000L

        val probe = runner.startActivitySync(intent) as ProbeActivity
        val shots = File(probe.report.open, "shots").apply { deleteRecursively(); mkdirs() }
        var n = 0
        val end = SystemClock.elapsedRealtime() + 15 * 60_000
        while (!probe.report.now.value.startsWith("Done")) {
            assertTrue("the probe did not come to an end", SystemClock.elapsedRealtime() < end)
            SystemClock.sleep(every)
            val name = "%03d-%s-%s.png".format(n++, probe.report.now.value.filter { it.isLetterOrDigit() }.take(12), probe.player.state.value.phase)
            runner.uiAutomation.takeScreenshot()?.let { b -> File(shots, name).outputStream().use { b.compress(Bitmap.CompressFormat.PNG, 100, it) } }
        }
        val failed = probe.report.rows.filter { it.state == Report.State.FAILED }
        assertEquals("nothing failed", emptyList<Report.Row>(), failed)
        assertTrue(probe.report.file.length() > 0)
    }
}
