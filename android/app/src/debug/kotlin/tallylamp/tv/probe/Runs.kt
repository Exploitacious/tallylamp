package tallylamp.tv.probe

import android.os.Handler
import android.os.HandlerThread
import android.os.SystemClock
import android.view.KeyEvent
import android.view.SurfaceView
import kotlinx.coroutines.TimeoutCancellationException
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.withTimeout
import kotlinx.coroutines.withTimeoutOrNull
import org.json.JSONObject
import tallylamp.player.Abilities
import tallylamp.player.Between
import tallylamp.player.Form
import tallylamp.player.Matching
import tallylamp.player.Phase
import tallylamp.player.Play
import tallylamp.player.PlayerState
import tallylamp.player.Settings
import tallylamp.player.TvPlayer
import tallylamp.tv.probe.ProbeActivity.Scene

/** What is asked of the box, one after the other. Each says a line for the table and leaves its numbers in the report. */
class Runs(private val activity: ProbeActivity, private val player: TvPlayer, private val ask: Ask) {

    /** What was said on the command line. */
    data class Ask(
        val server: String, val cookie: String, val runs: List<String>, val channels: List<String>, val interlaced: String,
        val film: String, val addresses: List<Pair<String, String>>, val rounds: Int, val keySeconds: Int,
    )

    private val able by lazy { Abilities.of(activity) }
    private val house = House(ask.server, ask.cookie)
    private val frames = Frames(activity)
    private val eyes = HandlerThread("eyes").apply { start() }
    private val eye = Handler(eyes.looper)
    private var entered: Throwable? = null

    private val all = mapOf<String, suspend (JSONObject) -> String>(
        "facts" to { facts(it) }, "keys" to { keys(it) }, "zaps" to { zaps(it) }, "film" to { film(it) }, "modes" to { modes(it) },
        "interlaced" to { interlaced(it) }, "guide" to { guide(it) }, "shelf" to { shelf(it) }, "decoders" to { decoders(it) },
    )

    suspend fun go(report: Report) {
        report.json.put("began", System.currentTimeMillis()).put("server", ask.server.isNotEmpty())
        if (ask.server.isNotEmpty()) {
            try {
                house.enter(report::say)
                activity.keep(house.cookie)
            } catch (e: Exception) {
                entered = e
                report.json.put("signIn", e.toString())
            }
        }
        for ((name, run) in all) {
            if (ask.runs.isNotEmpty() && name !in ask.runs) continue
            report.say(name)
            report.begin(name)
            val data = JSONObject()
            try {
                val line = withTimeout(LONGEST) { run(data) }
                report.end(name, Report.State.DONE, line, data)
            } catch (e: Skip) {
                report.end(name, Report.State.SKIPPED, e.message.orEmpty(), data)
            } catch (e: TimeoutCancellationException) {
                report.end(name, Report.State.FAILED, "took longer than ${LONGEST / 1000} s", data.put("player", player.state.value.toString()))
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                report.end(name, Report.State.FAILED, e.toString(), data.put("player", player.state.value.toString()))
            }
            activity.scene.value = Scene.PICTURE
        }
        player.stop()
        if (ask.server.isNotEmpty() && entered == null) house.stop()
        frames.close()
        eyes.quitSafely()
        report.json.put("ended", System.currentTimeMillis())
        report.save()
        report.say("Done: ${report.open ?: report.file.parent}/${report.file.name}")
    }

    // ---- the box ----

    private fun facts(o: JSONObject): String {
        val f = boxFacts(activity, able)
        for (k in f.keys()) o.put(k, f.get(k))
        return "${f.getString("model")}, ${f.getJSONObject("screen").getJSONArray("modes").length()} modes, HDR ${able.ranges.joinToString(" ")}, passes ${able.passes.joinToString(" ").ifEmpty { "nothing" }}"
    }

    /** What each button of the remote is called, for as long as somebody presses them. */
    private suspend fun keys(o: JSONObject): String {
        if (ask.keySeconds <= 0) throw Skip("nobody at the remote (extra keySeconds)")
        activity.keys.clear()
        activity.scene.value = Scene.KEYS
        delay(ask.keySeconds * 1000L)
        o.put("pressed", activity.keys.toList().json())
        return "${activity.keys.map { it.getInt("code") }.distinct().size} different buttons"
    }

    // ---- channels ----

    private class Source(val name: String, val open: suspend () -> Play)

    private fun direct() = ask.addresses.map { (name, url) ->
        val list = url.substringBefore('?').endsWith(".m3u8")
        Source(name) { Play(url, if (list) Form.HLS else Form.FILE, live = true, title = name, tag = "$name ${SystemClock.elapsedRealtime()}") }
    }

    private fun needHouse() {
        if (ask.server.isEmpty()) throw Skip("no server given (extra server)")
        entered?.let { throw Skip("not signed in: ${it.message}") }
    }

    private suspend fun sources(): List<Source> {
        val given = direct()
        if (given.isNotEmpty() && ask.channels.isEmpty()) return given
        needHouse()
        val found = if (ask.channels.isEmpty()) house.channels(5) else ask.channels.mapNotNull { house.channel(it) }
        return given + found.map { c -> Source(c.name) { house.play(c.key, able).play } }
    }

    /** Presses a channel and watches what happens until its picture is there. */
    private suspend fun zap(s: Source): JSONObject = coroutineScope {
        val o = JSONObject().put("channel", s.name)
        val pressed = SystemClock.elapsedRealtime()
        val before = player.state.value.picture.starts
        val dark = async { darkness(pressed) }
        try {
            val p = s.open()
            o.put("answer", SystemClock.elapsedRealtime() - pressed)
            player.play(p, pressed)
            val end = withTimeoutOrNull(ZAP) { player.state.first { it.tag == p.tag && it.phase in setOf(Phase.PLAYING, Phase.FAILED, Phase.ENDED) } } ?: player.state.value
            withTimeoutOrNull(3000) { player.state.first { it.times.sound >= 0 || it.sound.unheard } }
            put(o, player.state.value.takeIf { it.tag == p.tag } ?: end).put("newDecoder", player.state.value.picture.starts > before)
        } catch (e: java.io.IOException) {
            o.put("failed", e.message)
        } finally {
            dark.cancel()
        }
        o.put("black", blackMs)
    }

    private fun put(o: JSONObject, s: PlayerState): JSONObject = o
        .put("phase", s.phase.name).put("playlist", s.times.playlist).put("segment", s.times.segment).put("handed", s.times.handed)
        .put("picture", s.times.picture).put("sound", s.times.sound)
        .put("shows", "${s.picture.width}x${s.picture.height} ${s.picture.codec} ${s.picture.range} ${s.picture.fps}").put("decoder", s.picture.decoder)
        .put("hears", "${s.sound.codec} ${s.sound.channels} ${if (s.sound.passed) "passed on" else s.sound.decoder}${if (s.sound.unheard) "not heard" else ""}")
        .put("trouble", s.trouble?.toString())

    private fun JSONObject.came() = optLong("picture", -1) >= 0 && optString("phase") != Phase.FAILED.name

    private var blackMs = 0L

    /** Looks at the surface every 40 ms and counts how long it was black before the new picture. What the television itself does is not seen here. */
    private suspend fun darkness(since: Long) {
        blackMs = 0
        val view = surface() ?: return
        var last = since
        while (true) {
            val light = view.brightness(eye)
            val now = SystemClock.elapsedRealtime()
            if (light != null && light < 24) blackMs += now - last
            last = now
            delay(40)
        }
    }

    private fun surface(): SurfaceView? = (0 until player.frame.childCount).firstNotNullOfOrNull { player.frame.getChildAt(it) as? SurfaceView }

    private suspend fun zaps(o: JSONObject): String {
        val list = sources()
        if (list.isEmpty()) throw Skip("no channels")
        val rounds = JSONObject()
        val times = ArrayList<Long>()
        for (between in listOf(Between.PLAY_ON, Between.HOLD)) {
            player.settings = Settings(between = between)
            val done = ArrayList<JSONObject>()
            repeat(ask.rounds) {
                for (s in list) {
                    done += zap(s)
                    delay(2500)
                }
            }
            rounds.put(between.name, done.json())
            times += done.filter { it.came() }.map { it.getLong("picture") }
        }
        val count = 2 * ask.rounds * list.size
        o.put("rounds", rounds).put("picture", times.spread()).put("came", times.size).put("of", count)
        if (times.isEmpty()) throw IllegalStateException("no channel came")
        return "${times.size} of $count came, middle ${times.sorted()[times.size / 2]} ms, worst ${times.max()} ms"
    }

    private suspend fun interlaced(o: JSONObject): String {
        val given = direct()
        val name = ask.interlaced
        if (name.isEmpty()) throw Skip("no interlaced channel named (extra interlaced)")
        val one = given.firstOrNull { it.name == name } ?: run {
            needHouse()
            val c = house.channel(name) ?: throw Skip("no channel called $name")
            Source(c.name) { house.play(c.key, able).play }
        }
        val other = (sources().filter { it.name != one.name }.ifEmpty { listOf(one) }).first()
        player.settings = Settings()
        val done = ArrayList<JSONObject>()
        repeat(20) {
            done += zap(one)
            delay(700) // short on purpose: a decoder that is flushed while it still puts two fields together has hung on this box before
            if (it < 19) zap(other)
        }
        o.put("zaps", done.json()).put("repairs", player.state.value.repairs)
        val came = done.count { it.came() }
        delay(4000)
        val p = player.state.value.picture
        o.put("fps", p.fps).put("dropped", p.dropped).put("shown", p.shown)
        return "$came of 20 came, ${p.width}x${p.height} at ${p.fps}, ${p.dropped} pictures dropped"
    }

    // ---- films ----

    private suspend fun film(o: JSONObject): String {
        needHouse()
        val key = ask.film.ifEmpty { house.films(1).firstOrNull()?.first ?: throw Skip("no films") }
        player.settings = Settings()
        val pressed = SystemClock.elapsedRealtime()
        val s = house.play(key, able, 0.0)
        o.put("title", s.play.title).put("what", s.line).put("path", s.path).put("form", s.play.form.name).put("answer", SystemClock.elapsedRealtime() - pressed)
        player.play(s.play, pressed)
        val on = withTimeoutOrNull(60_000) { player.state.first { it.phase == Phase.PLAYING || it.phase == Phase.FAILED } } ?: player.state.value
        put(o, on)
        if (on.phase != Phase.PLAYING) throw IllegalStateException("it did not start: ${on.trouble ?: on.phase}")
        delay(3000)
        o.put("tracks", player.state.value.tracks.map { "${it.kind} ${it.lang} ${it.codec} ${it.channels}${if (it.chosen) " chosen" else ""}${if (it.playable) "" else " not playable"}" }.json())
        val length = player.state.value.until
        val near = seek(player.state.value.at + 10)
        val far = seek(length * 0.6)
        val back = seek(length * 0.6 - 10)
        o.put("seek10", near).put("seekFar", far).put("seekBack10", back).put("length", length)
        return "picture after ${on.times.picture} ms, +10 s in $near ms, far in $far ms"
    }

    /** From the call until it runs again. */
    private suspend fun seek(to: Double): Long {
        val from = SystemClock.elapsedRealtime()
        if (!player.seek(to)) return -1
        withTimeoutOrNull(500) { player.state.first { it.phase != Phase.PLAYING } }
        withTimeoutOrNull(30_000) { player.state.first { it.phase == Phase.PLAYING } } ?: return -1
        return (SystemClock.elapsedRealtime() - from).also { delay(2000) }
    }

    // ---- the screen's rate ----

    private suspend fun modes(o: JSONObject): String {
        val now = player.rate.now
        val same = player.rate.all.filter { it.width == now.width && it.height == now.height && it.id != now.id }
        o.put("now", "$now").put("all", player.rate.all.map { "$it" }.json())
        if (same.isEmpty()) throw Skip("the screen has one rate at this size")
        val source = sources().firstOrNull() ?: throw Skip("no channel to look at")
        player.settings = Settings()
        zap(source)
        delay(3000)
        val done = ArrayList<JSONObject>()
        for (m in same + now) {
            val before = player.state.value
            val at = SystemClock.elapsedRealtime()
            activity.mode = m
            player.settings = Settings(matching = Matching(live = true, liveAfterMs = 0))
            withTimeoutOrNull(3000) { player.state.first { it.switching } }
            withTimeoutOrNull(15_000) { player.state.first { !it.switching && it.phase == Phase.PLAYING } }
            val again = SystemClock.elapsedRealtime() - at
            val place = player.state.value.at
            val moves = withTimeoutOrNull(10_000) { player.state.first { it.at > place + 0.5 } } != null
            delay(3000)
            val after = player.state.value
            val cost = player.rate.costs.lastOrNull()
            done += JSONObject().put("to", "$m").put("changedMs", cost?.changedMs).put("readyMs", cost?.readyMs).put("playsAgainMs", again).put("moves", moves)
                .put("soundBefore", "${before.sound}").put("soundAfter", "${after.sound}").put("repairs", after.repairs)
            player.settings = Settings(matching = Matching(live = true, liveAfterMs = 60_000)) // stays where it is until the next one
        }
        activity.mode = null
        player.settings = Settings()
        o.put("switches", done.json())
        val times = done.mapNotNull { d -> d.optLong("changedMs", -1).takeIf { it >= 0 } }
        return "${times.size} of ${done.size} changed, the slowest after ${times.maxOrNull() ?: -1} ms"
    }

    // ---- drawing ----

    private suspend fun behind(): String = try {
        val s = sources().firstOrNull()
        if (s == null) "nothing" else zap(s).optString("shows")
    } catch (e: Skip) {
        "nothing: ${e.message}"
    }

    private suspend fun guide(o: JSONObject): String {
        o.put("behind", behind())
        val dropped = player.state.value.picture.dropped
        activity.scene.value = Scene.GUIDE
        delay(1500)
        val parts = listOf("down" to KeyEvent.KEYCODE_DPAD_DOWN, "right" to KeyEvent.KEYCODE_DPAD_RIGHT, "up" to KeyEvent.KEYCODE_DPAD_UP, "left" to KeyEvent.KEYCODE_DPAD_LEFT)
        val seen = parts.map { (name, key) -> name to frames.during { activity.hold(key, 8000) } }
        for ((name, s) in seen) o.put(name, s.json())
        o.put("rows", ProbeActivity.ROWS).put("droppedPictures", player.state.value.picture.dropped - dropped)
        return line(seen.flatMap { it.second.total })
    }

    private suspend fun shelf(o: JSONObject): String {
        o.put("behind", behind())
        activity.scene.value = Scene.SHELVES
        delay(1500)
        val right = frames.during { activity.hold(KeyEvent.KEYCODE_DPAD_RIGHT, 6000) }
        val down = frames.during { activity.hold(KeyEvent.KEYCODE_DPAD_DOWN, 4000) }
        o.put("right", right.json()).put("down", down.json())
        return line(right.total + down.total)
    }

    private fun line(us: List<Long>): String {
        val s = us.spread()
        return "${us.size} frames, middle ${s.optLong("p50") / 1000.0} ms, one in twenty over ${s.optLong("p95") / 1000.0} ms, ${us.count { it > 16_667 }} too late"
    }

    // ---- several pictures ----

    private suspend fun decoders(o: JSONObject): String {
        val s = sources().firstOrNull() ?: throw Skip("no channel to look at")
        val p = s.open()
        player.stop() // its decoder must not count
        val lines = ArrayList<String>()
        for (n in listOf(2, 4)) {
            val panes = activity.panes(n)
            try {
                panes.first().loud = true
                panes.forEach { it.play(p) }
                delay(12_000)
                val seen = panes.map { it.state.value }
                o.put("$n", seen.map { put(JSONObject(), it).put("dropped", it.picture.dropped).put("count", it.picture.shown).put("repairs", it.repairs) }.json())
                lines += "$n: ${seen.count { it.times.picture >= 0 && it.phase != Phase.FAILED }} came, ${seen.sumOf { it.picture.dropped }} pictures dropped"
            } finally {
                activity.noPanes()
            }
        }
        return lines.joinToString("; ")
    }

    private companion object {
        const val LONGEST = 15 * 60_000L
        const val ZAP = 50_000L
    }
}
