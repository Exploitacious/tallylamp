package tallylamp.core.house

import com.sun.net.httpserver.HttpExchange
import com.sun.net.httpserver.HttpServer
import java.net.InetAddress
import java.net.InetSocketAddress
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit
import kotlin.coroutines.CoroutineContext
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.guide.PageRequest
import tallylamp.core.wire.WatchlistRemove
import tallylamp.core.wire.ChannelChange
import tallylamp.core.wire.ChannelsChange
import tallylamp.core.wire.GroupChange
import tallylamp.core.wire.SeriesRule
import tallylamp.core.keep.RecordWrite
import tallylamp.core.wire.Disk
import tallylamp.core.wire.SourceSettings
import tallylamp.core.wire.GuideRequest
import tallylamp.core.wire.House
import tallylamp.core.wire.LockRules
import tallylamp.core.wire.ProfileRequest
import tallylamp.core.wire.ScreenEdit
import tallylamp.core.wire.SubtitleServiceEdit
import tallylamp.core.wire.TraktEdit
import tallylamp.core.wire.Beat
import tallylamp.core.wire.Caps
import tallylamp.core.wire.PlayRequest
import tallylamp.core.wire.ScreenConfigWrite
import tallylamp.core.wire.Target

/** The wire rules (docs/API.md), over real connections to a server that writes down what it is asked. */
class HouseClientTest {
    private class Seen(val method: String, val path: String, val headers: Map<String, String>, val body: String)
    private class Reply(val status: Int, val body: String, val headers: Map<String, String> = emptyMap(), val before: () -> Unit = {})

    private val seen = CopyOnWriteArrayList<Seen>()
    private var reply: (Seen) -> Reply = { Reply(200, "{}") }
    private val server = HttpServer.create(InetSocketAddress(InetAddress.getLoopbackAddress(), 0), 0).apply {
        executor = Executors.newCachedThreadPool()
        createContext("/") { x: HttpExchange ->
            val s = Seen(x.requestMethod, x.requestURI.toString(), x.requestHeaders.entries.associate { it.key.lowercase() to it.value.first() }, x.requestBody.readBytes().decodeToString())
            seen += s
            val r = reply(s)
            r.before()
            for ((k, v) in r.headers) x.responseHeaders.add(k, v)
            val b = r.body.encodeToByteArray()
            try {
                x.sendResponseHeaders(r.status, if (r.status == 304 || b.isEmpty()) -1 else b.size.toLong())
                if (r.status != 304 && b.isNotEmpty()) x.responseBody.write(b)
            } catch (_: java.io.IOException) {
                // the client hung up, which some of these tests are about
            }
            x.close()
        }
        start()
    }
    private val address = "http://127.0.0.1:${server.address.port}/"
    private val cookies = CookiesInMemory()
    private val house = HouseClient(address.toHttpUrl(), cookies)
    private val caps = Caps(nativeHls = false, mse = false, hevc = true, hevc10 = true, av1 = false, ac3 = true, eac3 = true, hdr = false, maxHeight = 2160, channels = 8)
    private val request = PlayRequest(target = Target("c:us:harbor-news"), caps = caps, quality = "original")
    private fun golden(name: String) = checkNotNull(javaClass.getResource("/golden/$name.json")).readText()
    private fun test(body: suspend kotlinx.coroutines.CoroutineScope.() -> Unit) = runBlocking { body() }

    @Test
    fun `whoever comes next waits until what was changed is answered`() = runBlocking {
        val answers = CountDownLatch(1)
        reply = { if (it.method == "DELETE") Reply(204, "", before = { answers.await(5, TimeUnit.SECONDS) }) else Reply(200, "{}") }
        house.settles(1.milliseconds) // nothing is on its way
        val write = launch(kotlinx.coroutines.Dispatchers.IO) { house.forgetPlace("m:one") }
        while (seen.none { it.method == "DELETE" }) delay(5)
        val waits = launch { house.settles() }
        delay(200)
        assertTrue("it waits for the answer", waits.isActive)
        answers.countDown()
        waits.join()
        assertTrue(write.isCompleted || seen.count { it.method == "DELETE" } == 1)
        val since = System.nanoTime()
        reply = { Reply(204, "", before = { Thread.sleep(600) }) }
        val slow = launch(kotlinx.coroutines.Dispatchers.IO) { house.forgetPlace("m:two") }
        while (seen.none { "two" in it.path }) delay(5)
        house.settles(100.milliseconds)
        assertTrue("and not for ever", System.nanoTime() - since < 550_000_000)
        slow.join()
    }

    /** A removal that reads first and then deletes: whoever is chosen next must not be chosen in between, or the delete goes out in their name. */
    @Test
    fun `whoever comes next waits for a look and the change after it`() = runBlocking {
        val answers = CountDownLatch(1)
        reply = { if (it.method == "GET") Reply(200, "[]", before = { answers.await(5, TimeUnit.SECONDS) }) else Reply(204, "") }
        val write = launch(kotlinx.coroutines.Dispatchers.IO) { house.inOneGo { house.recordings().also { house.removeRecording(1) } } }
        while (seen.none { it.method == "GET" }) delay(5)
        val waits = launch { house.settles() }
        delay(200)
        assertTrue("it waits from the first question on", waits.isActive)
        answers.countDown()
        waits.join()
        write.join()
        assertTrue(seen.any { it.method == "DELETE" })
    }

    @After
    fun stop() = server.stop(0)

    @Test
    fun `a deletion carries the stamp of what was pressed on, and says the house's sentence`() = test {
        reply = { Reply(409, """{"error":{"code":"changed","message":"Evenings was changed meanwhile, so it was not deleted."}}""") }
        val no = house.removeList("list:1", "4e03") as Failed
        house.removeRecording(7, "a9cd")
        house.endSeries(2, "d047")
        house.removeRecording(7)
        assertEquals("Evenings was changed meanwhile, so it was not deleted.", no.say)
        assertEquals(listOf("/api/lists/list:1?stamp=4e03", "/api/recordings/7?stamp=a9cd", "/api/series/2?stamp=d047", "/api/recordings/7"), seen.map { it.path })
    }

    /** A house with one thing of each kind, whose stamp is [at]: a write gives it the next one, and a deletion goes through only with the one it has. */
    private inner class Stamps {
        @Volatile var at = "a"
        @Volatile var left = "b"
        var slow = CountDownLatch(0)

        fun answers(s: Seen): Reply {
            val recording = """{"id":7,"card":{"key":"r:7","kind":"recording","title":"X"},"channel":"c:a","start":0,"stop":1,"state":"scheduled","stamp":"$at"}"""
            val series = """{"id":2,"title":"X","channel":"c:a","channelName":"A","card":{"key":"c:a","kind":"channel","title":"A"},"kept":0,"rule":{"channel":"c:a","title":"X"},"say":"","stamp":"$at"}"""
            val list = """{"id":"list:1","name":"Evenings","kind":"personal","count":0,"stamp":"$at"}"""
            val group = """{"id":"house:3","name":"Late","kind":"house","count":0,"stamp":"$at"}"""
            fun all() = when {
                "recordings" in s.path -> "[$recording]"
                "series" in s.path -> "[$series]"
                "lists" in s.path -> "[$list]"
                else -> """{"groups":[$group],"rules":{}}"""
            }
            return when {
                s.method == "GET" -> Reply(200, all())
                s.method == "DELETE" -> if (s.path.endsWith("stamp=$at")) Reply(204, "") else Reply(409, """{"error":{"code":"changed","message":"It was changed meanwhile."}}""")
                else -> {
                    slow.await(5, TimeUnit.SECONDS)
                    at = left
                    Reply(200, when {
                        "channels/edit" in s.path -> """{"count":1}"""
                        "recordings" in s.path -> """{"id":7,"card":{"key":"r:7","kind":"recording","title":"X"},"channel":"c:a","start":0,"stop":1,"state":"scheduled","stamp":"$left"}"""
                        "series" in s.path -> """{"id":2,"title":"X","channel":"c:a","channelName":"A","card":{"key":"c:a","kind":"channel","title":"A"},"kept":0,"rule":{"channel":"c:a","title":"X"},"say":"","stamp":"$left"}"""
                        "lists" in s.path -> """{"id":"list:1","name":"Evenings","kind":"personal","count":0,"stamp":"$left"}"""
                        else -> """{"id":"house:3","name":"Late","kind":"house","count":0,"stamp":"$left"}"""
                    })
                }
            }
        }
    }

    private fun deletions() = seen.filter { it.method == "DELETE" }.map { it.path.substringAfter("stamp=") }

    @Test
    fun `a deletion pressed while this screen's own write is on its way waits for it, and goes with the version that made`() = test {
        val it = Stamps().apply { slow = CountDownLatch(1) }
        reply = it::answers
        val write = launch(kotlinx.coroutines.Dispatchers.IO) { house.keepRecording(7, true) }
        while (seen.none { s -> s.method == "PUT" }) delay(5)
        var answer: Answer<Unit>? = null
        val delete = launch(kotlinx.coroutines.Dispatchers.IO) { answer = house.removeRecording(7, "a") }
        delay(200)
        assertEquals("nothing is deleted while the write is on its way", emptyList<String>(), deletions())
        it.slow.countDown()
        write.join()
        delete.join()
        assertEquals(listOf("b"), deletions())
        assertTrue("$answer", answer is Good)
    }

    @Test
    fun `each kind of thing goes with the version this screen's write made of it`() = test {
        val writes = listOf<Pair<suspend () -> Answer<*>, suspend () -> Answer<Unit>>>(
            suspend { house.saveRecording(7, RecordWrite("c:a", 0, 0, "X", must = true)) } to suspend { house.removeRecording(7, "a") },
            suspend { house.recordingGoes(7, 3) } to suspend { house.removeRecording(7, "a") },
            suspend { house.saveSeries(2, SeriesRule("c:a", "X")) } to suspend { house.endSeries(2, "a") },
            suspend { house.editRecording(7) { RecordWrite("c:a", 0, 0, "X", must = true) } } to suspend { house.removeRecording(7, "a") },
            suspend { house.editSeries(2) { SeriesRule("c:a", "X") } } to suspend { house.endSeries(2, "a") },
            suspend { house.editList("list:1", "Nights") { it } } to suspend { house.removeList("list:1", "a") },
            suspend { house.saveGroup("house:3", GroupChange(locked = true)) } to suspend { house.removeGroup("house:3", "a") },
            suspend { house.changeChannels(ChannelsChange(keys = listOf("c:a"), set = ChannelChange(), into = listOf("house:3"))) } to suspend { house.removeGroup("house:3", "a") },
            suspend { house.changeChannels(ChannelsChange(keys = listOf("c:a"), set = ChannelChange(), outOf = listOf("list:1"))) } to suspend { house.removeList("list:1", "a") },
        )
        for ((write, delete) in writes) {
            reply = Stamps()::answers
            seen.clear()
            assertTrue(write() is Good)
            val answer = delete()
            assertTrue("$answer after ${seen.map { s -> s.method + " " + s.path }}", answer is Good)
            assertEquals("b", deletions().first())
        }
    }

    @Test
    fun `a form's change is made from one reading of what is there, and not at all where that cannot be read`() = test {
        reply = Stamps()::answers
        var had = 0L
        house.editRecording(7) { had = it!!.id; RecordWrite("c:a", 0, 0, "X", must = true) }
        house.editSeries(2) { SeriesRule("c:a", "X") }
        assertEquals(listOf("GET /api/recordings", "PUT /api/recordings/7", "GET /api/series", "PUT /api/series/2"), seen.map { "${it.method} ${it.path}" })
        assertEquals(7L, had)
        reply = { Reply(500, "{}") }
        seen.clear()
        assertTrue(house.editRecording(7) { RecordWrite("c:a", 0, 0, "X") } is Failed)
        assertTrue(house.editSeries(2) { SeriesRule("c:a", "X") } is Failed)
        assertEquals(listOf("GET", "GET"), seen.map { it.method })
    }

    @Test
    fun `what somebody else has changed is left, before this screen's write and after it`() = test {
        val it = Stamps()
        reply = it::answers
        // Theirs first: what the write found is not what was pressed on.
        it.at = "theirs"
        house.keepRecording(7, true)
        assertEquals("It was changed meanwhile.", (house.removeRecording(7, "a") as Failed).say)
        assertEquals(listOf("a"), deletions())
        // Theirs afterwards: neither version is the one the house has.
        seen.clear()
        it.at = "c"
        it.left = "d"
        house.keepRecording(7, true)
        it.at = "theirs"
        assertTrue(house.removeRecording(7, "c") is Failed)
        assertEquals(listOf("d", "c"), deletions())
        // They made it the pressed one again, and then that one is what there is.
        seen.clear()
        it.at = "c"
        assertTrue(house.removeRecording(7, "c") is Good)
        assertEquals(listOf("d", "c"), deletions())
    }

    @Test
    fun `a version that somebody has put back is theirs, and an older menu does not delete what was done since`() = test {
        val it = Stamps()
        reply = it::answers
        house.keepRecording(7, true) // a to b
        it.at = "a" // a phone takes that off again
        house.recordings() // and this screen reads it
        it.at = "b" // and the phone puts it on once more, after the menu here was drawn
        assertEquals("It was changed meanwhile.", (house.removeRecording(7, "a") as Failed).say)
        assertEquals(listOf("a"), deletions())
    }

    @Test
    fun `a reading that passes a write on its way takes nothing for somebody else's`() = test {
        val it = Stamps()
        reply = it::answers
        house.keepRecording(7, true) // a to b
        it.slow = CountDownLatch(1)
        it.left = "c"
        val write = launch(kotlinx.coroutines.Dispatchers.IO) { house.recordingGoes(7, 3) }
        while (seen.count { s -> s.method == "PUT" } < 2) delay(5)
        it.at = "c" // the house has it, and the answer is not here yet
        house.recordings()
        it.slow.countDown()
        write.join()
        assertTrue(house.removeRecording(7, "a") is Good)
        assertEquals(listOf("c"), deletions())
    }

    @Test
    fun `a press does not wait for a write of another thing`() = test {
        val it = Stamps().apply { slow = CountDownLatch(1) }
        reply = it::answers
        val write = launch(kotlinx.coroutines.Dispatchers.IO) { house.keepRecording(8, true) }
        while (seen.none { s -> s.method == "PUT" }) delay(5)
        val answer = kotlinx.coroutines.withTimeoutOrNull(2.seconds) { house.removeRecording(7, "a") }
        it.slow.countDown()
        write.join()
        assertNotNull("the deletion was answered while the other write was on its way", answer)
    }

    @Test
    fun `another screen's change made during a write is not taken for this screen's`() = test {
        var mine = "a"
        var theirs = "x"
        reply = { s ->
            when (s.method) {
                "GET" -> Reply(200, """[{"id":"list:1","name":"A","kind":"personal","count":0,"stamp":"$mine"},{"id":"list:9","name":"B","kind":"personal","count":0,"stamp":"$theirs"}]""")
                "POST" -> {
                    mine = "b"
                    theirs = "y" // renamed elsewhere while the write was on its way
                    Reply(200, """{"count":1}""")
                }
                else -> if (s.path.endsWith("stamp=$theirs")) Reply(204, "") else Reply(409, """{"error":{"code":"changed","message":"It was changed meanwhile."}}""")
            }
        }
        house.changeChannels(ChannelsChange(keys = listOf("c:a"), set = ChannelChange(), into = listOf("list:1")))
        assertTrue(house.removeList("list:9", "x") is Failed)
        assertEquals(listOf("x"), deletions())
    }

    @Test
    fun `a change that was asked for its Undo is not sent again, and its Undo is one request`() = test {
        // Sent twice, the second would take what the first one made for what was there before it.
        reply = { Reply(200, "", before = { error("the answer is lost") }) }
        assertTrue(house.changeChannel("c:a", ChannelChange(shift = 30)) is Failed)
        assertEquals(1, seen.size)
        reply = { Reply(200, """{"count":1}""") }
        seen.clear()
        house.undoChannels("u1")
        assertEquals("nothing is read for it", listOf("POST /api/channels/undo/u1"), seen.map { "${it.method} ${it.path}" })
    }

    @Test
    fun `channel changes are asked with undo, a watchlist removal names each thing in its list`() = test {
        reply = { s -> Reply(200, if ("watchlist" in s.path) """{"titles":0,"programs":1,"reminders":0,"undo":"w1"}""" else """{"count":1}""") }
        house.changeChannel("c:a", ChannelChange(shift = 30))
        house.changeChannels(ChannelsChange(keys = listOf("c:a"), set = ChannelChange()))
        assertEquals("w1", (house.removeListed(WatchlistRemove(programs = listOf("c:a@1"))) as Good).value.undo)
        assertEquals(listOf("PUT /api/channels/c:a?undo=1", "POST /api/channels/edit?undo=1", "POST /api/watchlist/remove"), seen.map { "${it.method} ${it.path}" })
        assertEquals("""{"programs":["c:a@1"]}""", seen.last().body)
    }

    @Test
    fun `every change says where it comes from and is JSON, also when it says nothing`() = test {
        reply = { Reply(204, "") }
        house.favorite("c:us:harbor-news", true)
        house.favorite("c:us:harbor-news", false)
        house.signOut()
        for (s in seen) {
            assertEquals(address.removeSuffix("/"), s.headers["origin"])
            assertEquals("application/json", s.headers["content-type"])
            assertEquals("{}", s.body)
        }
        assertEquals(listOf("PUT", "DELETE", "POST"), seen.map { it.method })
    }

    @Test
    fun `reading says nothing of that`() = test {
        reply = { Reply(200, golden("home")) }
        assertTrue(house.home() is Good)
        assertEquals(null, seen.single().headers["origin"])
    }

    @Test
    fun `the slashes of an episode are not the path's, and neither are the words of a group`() = test {
        reply = { Reply(204, "") }
        house.seen("s:harbor-lights-2020/1/2", true)
        house.hidden("group:USA | NEWS", true)
        assertEquals("/api/seen/s:harbor-lights-2020%2F1%2F2", seen[0].path)
        assertEquals("/api/hidden/group:USA%20%7C%20NEWS", seen[1].path)
        house.title("m:the-lantern-1978", caps)
        assertEquals("/api/titles/m:the-lantern-1978?on=hevc.hevc10.ac3.eac3.c8.h2160", seen[2].path)
        house.guide("mine", from = 1931124600, hours = 4.0)
        assertEquals("what was not said is left out", "/api/guide?scope=mine&from=1931124600&hours=4.0", seen[3].path)
    }

    @Test
    fun `subtitles, saved programs and what is emptied are asked for where the house has them`() = test {
        reply = { Reply(200, """{"items":[],"change":true,"find":true,"languages":["en"]}""") }
        assertTrue((house.subtitles("s:harbor-lights-2020/1/2") as Good).value.find)
        assertEquals("/api/titles/s:harbor-lights-2020%2F1%2F2/subtitles", seen.last().path)
        house.findSubtitles("m:the-lantern-1978", "all", "movie:7")
        assertEquals("/api/titles/m:the-lantern-1978/subtitles/find?lang=all&source=movie%3A7", seen.last().path)
        reply = { Reply(204, "") }
        house.watchlist("c:us:harbor-news@1931124600", true)
        assertEquals("PUT" to "/api/watchlist/c:us:harbor-news@1931124600", seen.last().method to seen.last().path)
        reply = { Reply(200, """{"count":3}""") }
        assertEquals(3, (house.emptyWatchlist("programs") as Good).value.count)
        assertEquals("DELETE" to "/api/watchlist?kind=programs", seen.last().method to seen.last().path)
        house.restoreWatchlist("programs")
        assertEquals("POST" to "/api/watchlist/restore?kind=programs", seen.last().method to seen.last().path)
        reply = { Reply(200, """{"items":[],"more":false}""") }
        house.history(9, playable = false)
        assertEquals("said, also when it is no", "/api/history?before=9&playable=0", seen.last().path)
        house.history()
        assertEquals("as the person has it", "/api/history", seen.last().path)
        reply = { Reply(200, """{"query":"x","groups":[],"tookUs":1}""") }
        house.searchAll("channels", "harbor", 60, 60)
        assertEquals("/api/search?q=harbor&kind=channels&offset=60&limit=60", seen.last().path)
        reply = { Reply(201, """{"id":4,"screen":"s","name":"TV","at":1,"about":"It ended by itself","size":12}""") }
        assertEquals(12, (house.leaveLog("s", "It ended by itself", "twelve bytes") as Good).value.size)
        assertEquals("POST" to "/api/screens/s/logs", seen.last().method to seen.last().path)
    }

    @Test
    fun `what a TV can do is said in an address in the words the server reads`() = test {
        reply = { Reply(200, golden("title-film")) }
        house.title("m:a", caps.copy(mkv = true, ts = true, dts = true, truehd = true, mp2 = true, pictures = true, interlaced = true, avc10 = true, codecs = listOf("mpeg2", "vc1"), tallest = 2160))
        val said = seen.single().path.substringAfter("?on=")
        assertEquals("hevc.hevc10.ac3.eac3.mkv.ts.dts.truehd.mp2.pictures.interlaced.avc10.mpeg2.vc1.c8.h2160.t2160", said)
        assertTrue("the server reads no more than that (internal/api/copies.go)", said.length < 200)
    }

    @Test
    fun `a change that wants a PIN asks for one, and goes out again as it was`() = test {
        val no = """{"error":{"code":"locked","message":"This is locked. A grown-up's PIN opens it.","key":"r:12"}}"""
        reply = { if (seen.size < 2) Reply(403, no) else Reply(204, "") }
        val asked = ArrayList<Failed.Refused>()
        house.door = Doorkeeper { asked += it; true }
        assertTrue(house.removeRecording(12) is Good)
        assertEquals("r:12", asked.single().key)
        assertEquals("the very same request", seen[0].method + seen[0].path + seen[0].body, seen[1].method + seen[1].path + seen[1].body)

        // Whoever leaves the pad is told nothing: they know what they did.
        seen.clear()
        reply = { Reply(403, """{"error":{"code":"settings_locked","message":"This needs a grown-up's PIN on this screen."}}""") }
        house.door = Doorkeeper { false }
        val left = house.changeChannel("c:us:harbor-news", ChannelChange(name = "News One")) as Failed
        assertEquals(Failed.LEFT to "", left.code to left.say)
        assertEquals("nothing goes out again", 1, seen.size)
        assertEquals("""{"name":"News One"}""", seen.single().body)
    }

    @Test
    fun `what is only read asks nobody, unless somebody has pressed for it`() = test {
        val no = Reply(403, """{"error":{"code":"settings_locked","message":"This needs a grown-up's PIN on this screen."}}""")
        reply = { no }
        var asked = 0
        house.door = Doorkeeper { asked++; asked < 2 }
        assertEquals("settings_locked", (house.groups() as Failed).code)
        assertEquals("locked is not asked for here either", 0, asked)
        assertEquals(Failed.LEFT, (house.past { house.groups() } as Failed).code)
        assertEquals(2, asked)
        // The settings this app keeps for its screen are written by themselves, and never wait for anybody.
        house.saveConfig("s1", ScreenConfigWrite(rev = 0))
        assertEquals(2, asked)
    }

    @Test
    fun `a list, a place in it, and a copy of it`() = test {
        reply = { Reply(200, golden("guide-all")) }
        assertEquals("all", (house.guide("all", limit = 100, sort = "name", all = true) as Good).value.scope)
        assertEquals("/api/guide?scope=all&limit=100&sort=name&all=1", seen.last().path)

        val guide = HouseGuide(house, sort = "watched")
        reply = { Reply(200, golden("guide-place")) }
        assertEquals(4, guide.indexOf("all", 5))
        assertEquals("/api/guide/place?scope=all&number=5&sort=watched", seen.last().path)
        guide.indexOf("all", "c:us:otter-lane")
        assertEquals("/api/guide/place?scope=all&channel=c%3Aus%3Aotter-lane&sort=watched", seen.last().path)
        reply = { Reply(404, golden("error-not-found")) }
        assertEquals("on none of its rows", null, guide.indexOf("all", 77))
        reply = { Reply(503, """{"error":{"code":"restarting","message":"Back in a moment."}}""") }
        assertEquals("which nobody could say is something else", "restarting", assertThrows(NoGuide::class.java) { runBlocking { guide.indexOf("all", 77) } }.why.code)

        reply = { Reply(200, golden("guide-sync")) }
        val copy = (house.guideSync("fav", hours = 24) as Good).value!!
        assertEquals("/api/guide/sync?scope=fav&hours=24", seen.last().path)
        val page = pageOf(copy)
        assertEquals(listOf("Harbor News", 2, "Evening Watch", "S4 E66"), listOf(page.channels[0].name, page.channels[0].catchupDays, page.rows[0][0].title, page.rows[0][0].code))
        reply = { Reply(304, "") }
        assertEquals("the one there is still true", Good(null, same = true), house.guideSync("fav", hours = 24, since = copy.tag))
        assertEquals("/api/guide/sync?scope=fav&hours=24&since=${copy.tag}", seen.last().path)
        reply = { Reply(422, golden("error-too-large")) }
        assertEquals("too_large", (house.guideSync("all", hours = 48) as Failed.Refused).code)
    }

    @Test
    fun `a page of the guide is asked for as the store wants it`() = test {
        reply = { Reply(200, golden("guide")) }
        val page = HouseGuide(house).page(PageRequest("mine", offset = 30, limit = 30, from = 1931115600, to = 1931115600 + 4 * 3600))
        assertEquals("/api/guide?scope=mine&offset=30&limit=30&from=1931115600&hours=4.0", seen.single().path)
        val wire = WireJson.decodeFromString(tallylamp.core.wire.GuideWindow.serializer(), golden("guide"))
        assertEquals(listOf(wire.total, wire.version, wire.first, wire.last), listOf(page.total, page.version, page.first, page.last))
        assertEquals(wire.channels.map { it.key }, page.channels.map { it.key })
        assertEquals(wire.rows.map { it.size }, page.rows.map { it.size })
        reply = { Reply(403, golden("error-profile-needed")) }
        assertThrows(NoGuide::class.java) { runBlocking { HouseGuide(house).page(PageRequest("mine", 0, 30, 0, 3600)) } }
    }

    @Test
    fun `what the app keeps for its screen, and somebody else who wrote meanwhile`() = test {
        reply = { Reply(200, golden("config-none")) }
        assertEquals("nothing yet", 0L, (house.config("tv") as Good).value.rev)
        val mine = Json.parseToJsonElement("""{"banner.seconds":8}""")
        reply = { Reply(200, golden("config")) }
        assertTrue((house.saveConfig("tv", ScreenConfigWrite(rev = 0, config = mine)) as Good).value.rev > 0)
        assertEquals(listOf("PUT", "/api/screens/tv/config", """{"rev":0,"config":{"banner.seconds":8}}"""), seen.last().run { listOf(method, path, body) })
        reply = { Reply(409, golden("error-config-changed")) }
        assertEquals(HouseClient.CHANGED, (house.saveConfig("tv", ScreenConfigWrite(rev = 0, config = mine)) as Failed.Refused).code)
        house.saveConfig("tv", ScreenConfigWrite(rev = 0, from = "bedroom"))
        assertEquals("copied, and nothing of its own", """{"rev":0,"from":"bedroom"}""", seen.last().body)
    }

    @Test
    fun `it says what time it is there`() = test {
        reply = { Reply(200, golden("boot-ready")) }
        assertEquals((house.boot() as Good).value.now, (house.now() as Good).value)
        reply = { Reply(503, """{"error":{"code":"restarting","message":"Back in a moment."}}""") }
        assertTrue(house.now() is Failed.Refused)
    }

    @Test
    fun `a refusal is an answer with the server's words`() = test {
        reply = { Reply(403, golden("error-pin-needed")) }
        val no = house.choose("sam") as Failed.Refused
        assertEquals(listOf(403, "pin_needed"), listOf(no.status, no.code))
        assertTrue(no.say.isNotEmpty())
        reply = { Reply(503, """{"error":{"code":"restarting","message":"Back in a moment."}}""", mapOf("Retry-After" to "7")) }
        assertEquals(7.seconds, (house.home() as Failed.Refused).retryAfter)
    }

    @Test
    fun `that somebody has the line is a question and no error`() = test {
        reply = { Reply(409, golden("conflict-app")) }
        val c = (house.play(request, 5.seconds) as PlayAnswer.Asked).conflict
        assertEquals("Stop the TV now", c.options.first { it.stops }.confirm)
        reply = { Reply(200, golden("play-live")) }
        val s = (house.play(request, 5.seconds) as PlayAnswer.Playing).session
        assertEquals("${address}m/token/index.m3u8", house.media(s.url).toString())
        reply = { Reply(410, """{"error":{"code":"superseded","message":"This screen asked for something else."}}""") }
        assertEquals("superseded", ((house.play(request, 5.seconds) as PlayAnswer.Not).why).code)
    }

    @Test
    fun `something else at that address is not taken for the house`() = test {
        reply = { Reply(200, "<html>Sign in to the hotel's network</html>") }
        assertEquals("not_json", (house.home() as Failed.Garbled).code)
        reply = { Reply(502, "<html>Bad gateway</html>") }
        assertEquals("not_json", (house.home() as Failed.Garbled).code)
        reply = { Reply(200, """{"rows":"a string by now"}""") }
        assertEquals("not_understood", (house.home() as Failed.Garbled).code)
    }

    @Test
    fun `what has not changed is not sent again`() = test {
        reply = { s -> if (s.headers["if-none-match"] == "\"abc\"") Reply(304, "", mapOf("ETag" to "\"abc\"")) else Reply(200, golden("home"), mapOf("ETag" to "\"abc\"")) }
        val first = house.home() as Good
        assertFalse(first.same)
        val second = house.home() as Good
        assertTrue(second.same)
        assertEquals(first.value, second.value)
        // Another address is another answer.
        reply = { s -> assertEquals(null, s.headers["if-none-match"]); Reply(200, golden("guide"), mapOf("ETag" to "\"abc\"")) }
        house.guide("mine")
        // Nobody's answers are shown to who comes next.
        house.forget()
        reply = { s -> assertEquals(null, s.headers["if-none-match"]); Reply(200, golden("home")) }
        assertFalse((house.home() as Good).same)
    }

    @Test
    fun `the sign-in outlives the app, and ends with it`() = test {
        reply = { Reply(200, golden("pair-approved"), mapOf("Set-Cookie" to "tallylamp=secret-token; Path=/; Max-Age=31536000; HttpOnly; SameSite=Lax")) }
        house.paired("secret")
        assertTrue(cookies.text, "\ntallylamp=secret-token" in cookies.text)
        reply = { Reply(200, golden("home")) }
        HouseClient(address.toHttpUrl(), CookiesInMemory(cookies.text)).home()
        assertEquals("tallylamp=secret-token", seen.last().headers["cookie"])
        HouseClient(address.replace("127.0.0.1", "localhost").toHttpUrl(), CookiesInMemory(cookies.text)).home()
        assertEquals("not to another address", null, seen.last().headers["cookie"])
        reply = { Reply(204, "", mapOf("Set-Cookie" to "tallylamp=; Path=/; Max-Age=0")) }
        house.signOut()
        assertEquals("", cookies.text)
    }

    @Test
    fun `nobody there is told apart from nobody in time, and asked twice where that does no harm`() = test {
        reply = { Reply(200, golden("home"), before = { Thread.sleep(1500) }) }
        val late = house.play(request, 300.milliseconds) as PlayAnswer.Not
        assertTrue((late.why as Failed.Unreachable).late)
        assertEquals("it had its time", 1, seen.count { it.path == "/api/play" })
        server.stop(0)
        val gone = house.home() as Failed.Unreachable
        assertFalse(gone.late)
        assertEquals(Failed.GONE, gone.code)
    }

    @Test
    fun `a press that is taken back hangs up, and ends what may have been opened for it`() = test {
        val asked = CountDownLatch(1)
        val answer = CountDownLatch(1)
        reply = { s -> if (s.path == "/api/play") Reply(200, golden("play-live"), before = { asked.countDown(); answer.await(5, TimeUnit.SECONDS) }) else Reply(204, "") }
        val press = launch { house.play(request, 10.seconds) }
        while (asked.count > 0) delay(5)
        val began = System.nanoTime()
        press.cancelAndJoin()
        assertTrue("it does not wait for an answer", System.nanoTime() - began < 2_000_000_000)
        answer.countDown()
        for (i in 0..200) if (seen.size < 2) delay(10)
        assertEquals(listOf("/api/play", "/api/play/${asked()}?end=1"), seen.map { it.path })
    }

    @Test
    fun `a session that crossed with the press that took it back is ended`() = test {
        reply = { s -> if (s.path == "/api/play") Reply(200, golden("play-live")) else Reply(204, "") }
        // A thread that has not come round to the answer when the next press comes.
        val busy = object : CoroutineDispatcher() {
            val work = LinkedBlockingQueue<Runnable>()
            override fun dispatch(context: CoroutineContext, block: Runnable) = work.put(block)
        }
        val press = launch(busy) { error("nobody hears of it: ${house.play(request, 5.seconds)}") }
        busy.work.take().run() // it asks
        val answered = busy.work.take()
        press.cancel()
        answered.run()
        while (busy.work.isNotEmpty()) busy.work.take().run()
        for (i in 0..200) if (seen.size < 2) delay(10)
        assertEquals(listOf("/api/play", "/api/play/${asked()}?end=1"), seen.map { it.path })
    }

    /** The name the first request came with. */
    private fun asked() = Regex(""""ask":"(\w+)"""").find(seen.first().body)!!.groupValues[1]

    @Test
    fun `the last word goes with the end`() = test {
        reply = { Reply(204, "") }
        house.end("abc", Beat(seq = 4, pos = 1260.0, state = "paused", played = 1.0, ahead = 0.0, drops = 0, key = "m:the-lantern-1978", act = "pause", ago = 0.5))
        val s = seen.single()
        assertEquals("POST /api/play/abc?end=1", "${s.method} ${s.path}")
        assertEquals("""{"seq":4,"pos":1260.0,"state":"paused","played":1.0,"ahead":0.0,"drops":0,"act":"pause","ago":0.5,"key":"m:the-lantern-1978"}""", s.body)
    }

    @Test
    fun `a house under a path of its own`() = test {
        val under = HouseClient("https://lamp.example.org/tv".toHttpUrl(), CookiesInMemory())
        assertEquals("https://lamp.example.org/tv/img/abc/360", under.image("abc", 300).toString())
        assertEquals("https://lamp.example.org/tv/pair?code=KFRMPT", under.approveAt("KFRMPT").toString())
        assertEquals("https://lamp.example.org/tv/m/token/file", under.media("/tv/m/token/file").toString())
    }

    @Test
    fun `an address as people type it`() {
        fun tries(typed: String) = HouseClient.addresses(typed).map { it.toString() }
        assertEquals(listOf("http://192.168.1.5:9292/", "http://192.168.1.5/", "https://192.168.1.5/"), tries(" 192.168.1.5 "))
        assertEquals(listOf("http://tallylamp.local:8080/", "https://tallylamp.local:8080/"), tries("tallylamp.local:8080"))
        assertEquals(listOf("https://lamp.example.org/tv/"), tries("https://lamp.example.org/tv/"))
        assertEquals(listOf("http://[::1]:9292/", "http://[::1]/", "https://[::1]/"), tries("[::1]"))
        assertEquals(emptyList<String>(), tries(""))
        assertEquals(emptyList<String>(), tries("not an address"))
        assertNotNull(tries("tallylamp").firstOrNull())
    }

    /** A box whose disk is full. */
    private class Full : CookieStore {
        override fun read(): String? = null
        override fun write(text: String): Unit = throw java.io.IOException("No space left on device")
    }

    @Test
    fun `a full disk does not end the app when the screen is signed out`() {
        val house = HouseClient(address.toHttpUrl(), Full())
        house.forget()
        assertNotNull("and somebody can be told", house.unkept)
    }

    @Test
    fun `a full disk does not keep a screen from being let in`() = runBlocking {
        reply = { s ->
            when {
                s.method == "POST" && s.path.startsWith("/api/pair") -> Reply(200, """{"code":"123456","secret":"s","expires":99999999999}""")
                s.path.startsWith("/api/pair") -> if (seen.count { it.method == "GET" && it.path.startsWith("/api/pair") } == 1) Reply(200, """{"state":"approved"}""", mapOf("Set-Cookie" to "tallylamp=abc; Path=/; Max-Age=1000000")) else Reply(200, """{"state":"expired"}""")
                else -> Reply(200, java.io.File("src/test/resources/golden/boot-ready.json").readText())
            }
        }
        val house = HouseClient(address.toHttpUrl(), Full())
        val steps = kotlinx.coroutines.withTimeoutOrNull(12.seconds) { house.pairing("Box").let { f -> val all = mutableListOf<PairStep>(); f.collect { all += it }; all } }
        assertTrue("it is in, where there is $steps", steps!!.last() is PairStep.In)
        assertEquals("with one code", 1, seen.count { it.method == "POST" && it.path.startsWith("/api/pair") })
        assertEquals("and what it was given goes with the next question", "tallylamp=abc", seen.last().headers["cookie"])
        assertNotNull(house.unkept)
    }

    @Test
    fun `nothing is asked to play before the house has heard what goes before it`() = test {
        reply = { Reply(200, golden("play-live")) }
        var heard: Failed? = Failed.Unreachable(Failed.GONE, "Can't reach Tallylamp.")
        house.first = { heard }
        assertEquals(Failed.GONE, (house.play(request, 5.seconds) as PlayAnswer.Not).why.code)
        assertTrue("it was not asked", seen.isEmpty())
        heard = null
        assertTrue(house.play(request, 5.seconds) is PlayAnswer.Playing)
    }

    @Test
    fun `an app that has to wait for a PIN hears it from any answer`() = test {
        val codes = CopyOnWriteArrayList<String>()
        house.refused = { codes += it }
        reply = { Reply(403, """{"error":{"code":"app_locked","message":"This screen asks for a grown-up's PIN before it opens."}}""") }
        house.beat("t", Beat(1, 0.0, "playing", 0.0, 0.0, 0, key = "c:a"))
        assertEquals(listOf(Failed.APP_LOCKED), codes.toList())
    }

    @Test
    fun `an answer without an end is no answer of the house, and does not fill the box`() = test {
        val some = ByteArray(1 shl 20) { ' '.code.toByte() }
        val sent = java.util.concurrent.atomic.AtomicInteger()
        for (status in listOf(200, 404)) {
            sent.set(0)
            val endless = HttpServer.create(InetSocketAddress(InetAddress.getLoopbackAddress(), 0), 0).apply {
                createContext("/") { x ->
                    x.sendResponseHeaders(status, 0)
                    try {
                        while (true) x.responseBody.write(some).also { sent.incrementAndGet() }
                    } catch (_: java.io.IOException) {
                        // the client has had enough
                    }
                }
                start()
            }
            try {
                val stranger = HouseClient("http://127.0.0.1:${endless.address.port}/".toHttpUrl(), CookiesInMemory())
                assertEquals("not_json", (stranger.home() as Failed.Garbled).code)
                assertTrue("${sent.get()} MB were taken", sent.get() < 1000)
            } finally {
                endless.stop(0)
            }
        }
    }

    @Test
    fun `an address in an answer that is none is none`() {
        for (no in listOf("http://", "http://[", "rtsp://192.0.2.9/1")) assertEquals(no, null, house.media(no))
        assertEquals("${address}m/x/index.m3u8", house.media("/m/x/index.m3u8").toString())
    }

    @Test
    fun `of the household's settings and of a screen's lock only what was changed is sent`() = test {
        reply = { Reply(200, "") }
        val was = House(
            market = "", numbers = "", zone = "Europe/Berlin", reelHours = 3, reelGb = 20, filmGb = 40, awayKbps = 0, source = SourceSettings("http://10.0.0.2", "demo"), disk = Disk(1, 2, 3, 4),
            fetchWhen = "free", fetchFrom = 1, fetchTo = 6, padStart = 2, padStop = 5, details = true, recordDays = 30,
        )
        house.saveHouse(was.copy(padStop = 0, recordDays = was.recordDays + 7), was)
        assertEquals("""{"padStop":0,"recordDays":${was.recordDays + 7}}""", seen.last().body)
        val rules = LockRules(minutes = 30, start = true, settings = true)
        house.saveLocks("tv", rules.copy(minutes = 0), rules)
        assertEquals("""{"minutes":0}""", seen.last().body)
        house.saveLocks("tv", rules.copy(start = false), rules)
        assertEquals("""{"start":false}""", seen.last().body)
    }

    /** The forms of one thing send that thing alone, also where it is "no" or "none": the server keeps what is left out. */
    @Test
    fun `one choice of a form is one field of its request`() {
        fun <T> says(type: kotlinx.serialization.KSerializer<T>, value: T) = WireJson.encodeToString(type, value)
        assertEquals("""{"color":"news"}""", says(ProfileRequest.serializer(), ProfileRequest(color = "news")))
        assertEquals("""{"pin":""}""", says(ProfileRequest.serializer(), ProfileRequest(pin = "")))
        assertEquals("""{"name":"Ada"}""", says(ProfileRequest.serializer(), ProfileRequest(name = "Ada")))
        assertEquals("""{"sees":"kids"}""", says(ProfileRequest.serializer(), ProfileRequest(sees = "kids")))
        assertEquals("""{"number":0}""", says(ChannelChange.serializer(), ChannelChange(number = 0)))
        assertEquals("""{"name":""}""", says(ChannelChange.serializer(), ChannelChange(name = "")))
        assertEquals("""{"logo":""}""", says(ChannelChange.serializer(), ChannelChange(logo = "")))
        assertEquals("""{"shift":0}""", says(ChannelChange.serializer(), ChannelChange(shift = 0)))
        assertEquals("""{"locked":false}""", says(ChannelChange.serializer(), ChannelChange(locked = false)))
        assertEquals("""{"name":""}""", says(GroupChange.serializer(), GroupChange(name = "")))
        assertEquals("""{"first":false}""", says(ScreenEdit.serializer(), ScreenEdit(first = false)))
        assertEquals("""{"on":false}""", says(GuideRequest.serializer(), GuideRequest(on = false)))
        assertEquals("""{"auto":false}""", says(SubtitleServiceEdit.serializer(), SubtitleServiceEdit(auto = false)))
        assertEquals("""{"playing":false}""", says(TraktEdit.serializer(), TraktEdit(playing = false)))
        assertEquals("""{"watchlist":false}""", says(TraktEdit.serializer(), TraktEdit(watchlist = false)))
    }
}

