package tallylamp.core

import java.io.File
import java.nio.file.Files
import java.time.OffsetDateTime
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import kotlin.coroutines.ContinuationInterceptor
import kotlin.time.Duration
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.asCoroutineDispatcher
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeout
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.OkHttpClient
import okhttp3.Request
import org.junit.AfterClass
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.BeforeClass
import org.junit.Test
import tallylamp.core.house.Answer
import tallylamp.core.house.CookiesInMemory
import tallylamp.core.house.EventLink
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.HouseClient
import tallylamp.core.house.PairStep
import tallylamp.core.house.pairing
import tallylamp.core.tune.Broken
import tallylamp.core.tune.Media
import tallylamp.core.tune.Phase
import tallylamp.core.tune.PlayerPlace
import tallylamp.core.tune.PlayerReport
import tallylamp.core.tune.RingOf
import tallylamp.core.tune.TunePlayer
import tallylamp.core.tune.Tuner
import tallylamp.core.tune.TunerState
import tallylamp.core.wire.Caps
import tallylamp.core.wire.Card
import tallylamp.core.wire.Target

/**
 * An evening against the real thing: cmd/tallylamp over cmd/fakepanel, both built from this repo, with real connections and real
 * streams. Only the picture is not drawn: the player here fetches playlists and segments as one would, and keeps the time.
 */
class RealHouseTest {
    private val caps = Caps(nativeHls = false, mse = false, hevc = true, hevc10 = true, av1 = false, ac3 = true, eac3 = true, hdr = true, maxHeight = 2160, channels = 8, tallest = 2160)

    private fun <T> Answer<T>.good(): T = when (this) {
        is Good -> value
        is Failed -> error("$code: $say")
    }

    private suspend fun signedIn(name: String) = HouseClient(address, CookiesInMemory()).also {
        val boot = it.signIn(PASSWORD, name, "phone").good()
        assertEquals("one person lives here and has no PIN", "ready", boot.state)
    }

    @Test
    fun `an evening`() = runBlocking {
        val phone = signedIn("Phone")

        // ---- the TV comes in with a code ----
        val cookies = CookiesInMemory()
        val house = HouseClient(address, cookies)
        val steps = mutableListOf<PairStep>()
        withTimeout(30.seconds) {
            house.pairing("Living room TV").collect { step ->
                steps += step
                if (step is PairStep.Code) phone.approve(step.code).good()
            }
        }
        val boot = (steps.last() as PairStep.In).boot
        val screen = checkNotNull(boot.screen)
        assertEquals(listOf("Living room TV", "tv"), listOf(screen.name, screen.kind))
        if (boot.state == "pick-profile") assertEquals("ready", house.choose(boot.profiles.first().id).good().state)
        val again = HouseClient(address, CookiesInMemory(cookies.text))
        assertEquals("the sign-in outlives the app", "ready", again.boot().good().state)

        // ---- what a screen reads ----
        val guide = house.guide("mine", limit = 100).good()
        assertTrue("${guide.total} channels", guide.channels.size > 5)
        assertTrue("asked again it is the same", (house.guide("mine", limit = 100) as Good).same)
        val channels = guide.channels.map { Card(key = it.key, kind = "channel", title = it.name, number = it.number) }
        // One plain channel after the other: the demo has odd ones too, which take their time.
        val plain = channels.filter { c -> listOf("orbit", "silverline", "harbor-racing").none { it in c.key } }.take(4)
        val film = house.browse("films", mapOf("sort" to "title")).good().cards.first { "4K" !in it.badges }

        Evening(house, plain).use { tv ->
            // ---- tuning and zapping ----
            tv.on { play(plain[0]) }
            tv.until("the first picture") { it.phase == Phase.PLAYING && it.session?.key == plain[0].key }
            val first = checkNotNull(tv.now.session)
            delay(3000)
            assertTrue("it is live: ${tv.now.place.behind} s behind", tv.now.place.atEdge && tv.now.place.behind < 30)
            assertNotNull("a program is on", tv.now.program)

            tv.on { zap(1) }
            delay(150)
            tv.on { zap(1) }
            delay(150)
            tv.on { zap(1) }
            assertEquals(plain[3].key, tv.now.passing?.key)
            tv.until("the last one of the run") { it.phase == Phase.PLAYING && it.session?.key == plain[3].key }
            assertEquals("nothing of the ones in between is left", listOf(plain[3].key), house.screens().good().mapNotNull { it.playing?.key })
            assertTrue(first.id != tv.now.session?.id)

            tv.on { previousChannel() }
            tv.until("the channel before") { it.phase == Phase.PLAYING && it.session?.key == plain[0].key }

            // ---- pausing and going back on the reel ----
            tv.on { pause() }
            tv.until("a pause") { it.phase == Phase.PAUSED }
            delay(2500)
            tv.on { resume() }
            tv.until("it goes on") { it.phase == Phase.PLAYING }
            tv.on { toLive() }

            // ---- a film, left and taken up again ----
            tv.on { play(Target(film.key, at = 0.0), film) }
            tv.until("the film") { it.phase == Phase.PLAYING && it.session?.kind == "film" }
            assertTrue(tv.now.place.duration > 60)
            tv.on { seek(70.0) }
            tv.until("its second minute") { it.place.at >= 70 && it.place.going == null }
            delay(6000)
            tv.on { appHidden() }
            tv.until("nothing") { it.phase == Phase.IDLE }
            tv.house { phone.line().good().state == "free" }
            val place = checkNotNull(house.title(film.key).good().resume?.progress) { "the place is lost" }
            assertTrue("left at ${place.pos}", place.pos in 74.0..82.0)
            tv.on { appShown() }
            tv.until("the film again") { it.phase == Phase.PLAYING && it.session?.kind == "film" }
            assertEquals("where it was", place.pos, tv.now.place.at, 3.0)
            tv.on { stop() }

            // ---- somebody else has the line ----
            tv.house { phone.line().good().state == "free" }
            val kitchen = signedIn("Kitchen")
            Evening(kitchen, plain).use { other ->
                other.on { play(plain[1]) }
                other.until("a picture in the kitchen") { it.phase == Phase.PLAYING }
                tv.on { play(plain[2]) }
                tv.until("a question") { it.phase == Phase.ASKED }
                val q = checkNotNull(tv.now.question).conflict
                assertTrue(q.title, "Kitchen" in q.title)
                tv.on { choose("switch") }
                tv.until("the line") { it.phase == Phase.PLAYING && it.session?.key == plain[2].key }
                other.until("a word about it") { it.phase == Phase.FAILED }
                assertEquals("stopped", other.now.trouble?.code)
                assertTrue(other.now.trouble!!.say, "Your place is saved." in other.now.trouble!!.say)
                delay(3000)
                assertEquals("it stays stopped", Phase.FAILED, other.now.phase)
                // And back: joining takes nothing from anybody.
                other.on { play(plain[2]) }
                other.until("the same channel in both rooms") { it.phase == Phase.PLAYING && it.session?.joined == true }
                assertEquals(Phase.PLAYING, tv.now.phase)
            }
        }
        val stats = OkHttpClient().newCall(Request.Builder().url(panel.resolve("_panel/state")!!).build()).execute().use { it.body.string() }
        assertTrue("never two connections to the provider: $stats", Regex("\"violations\"\\s*:\\s*0").containsMatchIn(stats))
    }

    @Test
    fun `a film goes on where it was, although the house was away`() = runBlocking {
        val house = signedIn("Den")
        val film = house.browse("films", mapOf("sort" to "title")).good().cards.first { "4K" !in it.badges }
        Evening(house, emptyList()).use { tv ->
            tv.on { play(Target(film.key, at = 0.0), film) }
            tv.until("the film") { it.phase == Phase.PLAYING && it.session?.kind == "film" }
            tv.on { seek(20.0) }
            delay(6000)
            // It takes connections and does not answer, as a server does that is stuck or a network that swallows everything.
            signal("STOP")
            val at = try {
                delay(8000)
                tv.on { skip(30.0) }
                delay(3000)
                tv.on { pause() }
                tv.now.place.at.also {
                    tv.on { appHidden() }
                    delay(34_000) // for longer than it keeps a session that it does not hear of
                }
            } finally {
                signal("CONT")
            }
            assertTrue("they were at $at", at > 60)
            tv.on { appShown() }
            tv.until("the film again") { it.phase == Phase.PAUSED }
            assertEquals("where they went and paused, which nobody had heard", at, tv.now.place.at, 1.5)
            assertEquals("and the house knows it", at, house.title(film.key).good().resume!!.progress!!.pos, 1.5)
        }
    }

    /** One screen: its events, its player and its tuner on a thread of their own, as the main thread is in the app. */
    private inner class Evening(house: HouseClient, channels: List<Card>) : AutoCloseable {
        private val thread = Executors.newSingleThreadExecutor()
        private val scope = CoroutineScope(SupervisorJob() + thread.asCoroutineDispatcher())
        private val events = EventLink(house)
        private val player = Fetching(scope, house)
        private val context = scope.coroutineContext[ContinuationInterceptor]!!
        private val tuner = runBlocking(context) { Tuner(scope, house, player, events.events) { caps }.also { it.ring = RingOf(channels) } }
        val now: TunerState get() = tuner.state.value

        init {
            scope.launch { events.run() }
            runBlocking { withTimeout(10.seconds) { events.link.first { it.up } } }
        }

        suspend fun on(press: Tuner.() -> Unit) = withContext(context) { tuner.press() }

        suspend fun until(what: String, limit: Duration = 45.seconds, is_: (TunerState) -> Boolean) {
            val began = System.nanoTime()
            try {
                withTimeout(limit) { tuner.state.first(is_) }
            } catch (e: kotlinx.coroutines.TimeoutCancellationException) {
                throw AssertionError("waited $limit for $what: ${now.phase} ${now.trouble} ${now.question?.conflict?.title} ${now.waiting} ${now.tuning}", e)
            }
            println("$what after ${(System.nanoTime() - began) / 1_000_000} ms")
        }

        suspend fun house(is_: suspend () -> Boolean) = withTimeout(20.seconds) { while (!is_()) delay(100) }

        override fun close() {
            runBlocking { on { stop() } }
            Thread.sleep(300) // the last word goes out
            scope.cancel()
            thread.shutdown()
        }
    }

    /** The moments of a live playlist, by its dates: which one a place in the list is, and the other way round. */
    private class Moments(text: String) {
        private class Piece(val from: Double, val unix: Double, val long: Double)

        private val pieces = buildList<Piece> {
            var date: Double? = null
            for (line in text.lines()) when {
                line.startsWith("#EXT-X-PROGRAM-DATE-TIME:") -> date = OffsetDateTime.parse(line.substringAfter(':').trim()).toInstant().toEpochMilli() / 1000.0
                line.startsWith("#EXTINF:") -> {
                    val last = lastOrNull()
                    val unix = date ?: last?.let { it.unix + it.long } ?: error("no date in the list")
                    add(Piece(last?.let { it.from + it.long } ?: 0.0, unix, line.substring(8).substringBefore(',').toDouble()))
                    date = null
                }
            }
        }
        val length get() = pieces.last().let { it.from + it.long }
        val last get() = pieces.last().let { it.unix + it.long }

        fun moment(place: Double) = pieces.last { it.from <= place || it === pieces.first() }.let { it.unix + place - it.from }
        fun place(moment: Double): Double? = pieces.lastOrNull { it.unix <= moment }?.takeIf { moment - it.unix <= it.long + 0.05 }?.let { it.from + moment - it.unix }
    }

    /** Fetches a session as a player does and keeps its time. The first segment stands for the first picture. */
    private class Fetching(private val scope: CoroutineScope, private val house: HouseClient) : TunePlayer {
        override val reports = MutableSharedFlow<PlayerReport>(extraBufferCapacity = 64)
        private val http = house.http.newBuilder().readTimeout(50, TimeUnit.SECONDS).build()
        private var media: Media? = null
        private var job: Job? = null
        private var at = 0.0
        private var since = 0L
        private var playing = false
        private var times: Moments? = null

        override fun open(media: Media) {
            close(true)
            this.media = media
            playing = media.play
            since = Long.MAX_VALUE
            at = media.start ?: 0.0
            times = null
            job = scope.launch { if (media.session.live != null) live(media) else film(media) }
        }

        private fun starts(m: Media, from: Double) {
            at = from
            since = System.nanoTime()
            reports.tryEmit(PlayerReport.Shown(m.id))
        }

        private suspend fun live(m: Media) {
            val url = house.media(m.session.url)
            var next: Long? = null // the first segment that is not listed yet
            while (true) {
                val query = next?.let { url.newBuilder().addQueryParameter("_HLS_msn", it.toString()).build() } ?: url
                val text = get(m, query)?.decodeToString() ?: return
                val list = Moments(text)
                times = list
                if (next == null) {
                    val names = text.lines().filter { it.isNotBlank() && !it.startsWith("#") }
                    // EXT-X-START counts from the end.
                    val offset = Regex("TIME-OFFSET=(-?[0-9.]+)").find(text)!!.groupValues[1].toDouble()
                    val from = m.start?.let { checkNotNull(list.place(it)) { "the list does not have the moment it is for" } } ?: (list.length + offset).coerceAtLeast(0.0)
                    get(m, url.resolve(names.last())!!) ?: return
                    starts(m, list.moment(from))
                } else {
                    reports.tryEmit(PlayerReport.Grew(m.id))
                }
                next = Regex("#EXT-X-MEDIA-SEQUENCE:(\\d+)").find(text)!!.groupValues[1].toLong() + Regex("#EXTINF:").findAll(text).count()
                if ("#EXT-X-ENDLIST" in text) return
            }
        }

        private suspend fun film(m: Media) {
            val url = house.media(m.session.url)
            val text = (if (m.session.mode == "file") get(m, url, "bytes=0-65535") else get(m, url)) ?: return
            if (m.session.mode != "file") {
                val list = url.resolve(text.decodeToString().lines().last { it.isNotBlank() && !it.startsWith("#") })!!
                val names = get(m, list)?.decodeToString()?.lines()?.filter { it.isNotBlank() && !it.startsWith("#") } ?: return
                get(m, list.resolve(names.first())!!) ?: return
            }
            starts(m, m.start ?: 0.0)
        }

        private suspend fun get(m: Media, url: HttpUrl, range: String? = null): ByteArray? = withContext(Dispatchers.IO) {
            val request = Request.Builder().url(url)
            if (range != null) request.header("Range", range)
            http.newCall(request.build()).execute().use { r ->
                if (r.isSuccessful) return@use r.body.bytes()
                reports.tryEmit(PlayerReport.Broke(m.id, if (r.code == 410) Broken.GONE else Broken.NOT_READY, "${r.code}"))
                null
            }
        }

        private fun now() = if (playing && since <= System.nanoTime()) at + (System.nanoTime() - since) / 1e9 else at
        private fun go(to: Double) {
            at = to
            since = System.nanoTime()
        }

        override fun play() {
            if (!playing) go(at)
            playing = true
            media?.let { reports.tryEmit(PlayerReport.Moves(it.id)) }
        }

        override fun pause() {
            go(now())
            playing = false
        }

        override fun seek(to: Double): Boolean {
            val m = media ?: return false
            if (m.session.live != null && times?.place(to) == null) return false
            go(to)
            reports.tryEmit(PlayerReport.Arrived(m.id))
            return true
        }

        override fun toEdge() = go(times!!.last - 12)

        override fun close(keepPicture: Boolean) {
            job?.cancel()
            media = null
            playing = false
        }

        override fun place() = if (media == null) null else PlayerPlace(now(), ahead = 8.0)
    }

    companion object {
        private const val PASSWORD = "a-household-password"
        private val repo = File(System.getProperty("repo"))
        private val dir: File = Files.createTempDirectory("tallylamp-tv").toFile()
        private val running = mutableListOf<Process>()
        private lateinit var address: HttpUrl
        private lateinit var panel: HttpUrl

        private fun build(name: String): String {
            val out = File(dir, name).path
            val go = ProcessBuilder("go", "build", "-o", out, "./cmd/$name").directory(repo).inheritIO()
            go.environment()["CGO_ENABLED"] = "0"
            check(go.start().waitFor() == 0) { "go build ./cmd/$name failed. Is Go in the PATH?" }
            return out
        }

        private fun start(vararg command: String, env: Map<String, String> = emptyMap()): Process =
            ProcessBuilder(*command).directory(dir).redirectError(File(dir, File(command[0]).name + ".log")).apply { environment() += env }.start().also { running += it }

        @BeforeClass
        @JvmStatic
        fun open() {
            // Ends with this process whatever happens to the tests.
            Runtime.getRuntime().addShutdownHook(Thread { running.forEach { it.destroyForcibly() } })
            val provider = start(build("fakepanel"), "-listen", "127.0.0.1:0", "-fast", "-admin-key", "test-admin-key", "-share-live", "-limit-outside", "-release", "0s")
            val said = checkNotNull(provider.inputStream.bufferedReader().readLine()) { File(dir, "fakepanel.log").readText() }
            panel = "${said.substringAfter("listening on ")}/".toHttpUrl()
            val port = java.net.ServerSocket(0).use { it.localPort }
            address = "http://127.0.0.1:$port/".toHttpUrl()
            val at = panel.toString().removeSuffix("/")
            start(
                build("tallylamp"),
                env = mapOf(
                    "TALLYLAMP_LISTEN" to "127.0.0.1:$port", "TALLYLAMP_DATA" to "$dir/data", "TALLYLAMP_MEDIA" to "$dir/media", "TALLYLAMP_DEMO" to "1",
                    "TALLYLAMP_PASSWORD" to PASSWORD, "TALLYLAMP_PROFILE" to "Sam", "TALLYLAMP_SOURCE_URL" to at, "TALLYLAMP_SOURCE_USERNAME" to "demo", "TALLYLAMP_SOURCE_PASSWORD" to "demo",
                    "TALLYLAMP_ENGINE_ADMIN_URL" to at, "TALLYLAMP_ENGINE_ADMIN_KEY" to "test-admin-key", "TALLYLAMP_TV_USERNAME" to "tv", "TALLYLAMP_TV_PASSWORD" to "tv",
                ),
            )
            runBlocking {
                val house = HouseClient(address, CookiesInMemory())
                withTimeout(120.seconds) {
                    while (house.signIn(PASSWORD, "Setup", "phone") !is Good) delay(200.milliseconds)
                    while (true) {
                        val c = (house.boot() as? Good)?.value?.catalog
                        if (c?.state == "ready" && c.films > 0 && c.guide > 0) break
                        delay(200.milliseconds)
                    }
                }
            }
        }

        /** To the server, which was started last. */
        private fun signal(name: String) = check(ProcessBuilder("kill", "-$name", running.last().pid().toString()).inheritIO().start().waitFor() == 0)

        @AfterClass
        @JvmStatic
        fun close() {
            running.reversed().forEach { it.destroy(); it.waitFor(10, TimeUnit.SECONDS) }
            dir.deleteRecursively()
        }
    }
}
