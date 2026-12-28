package tallylamp.core.house

import com.sun.net.httpserver.HttpServer
import java.io.File
import java.net.InetAddress
import java.net.InetSocketAddress
import java.nio.file.Files
import java.security.MessageDigest
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.runBlocking
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.OkHttpClient
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.wire.AppOffer
import tallylamp.core.wire.Boot
import tallylamp.core.wire.GuideChannel
import tallylamp.core.wire.GuideSync
import tallylamp.core.wire.GuideWindow

/** Finding a house on the network, and what it gives before anybody is let in. */
class FindingTest {
    @Test
    fun `the one server on the network is taken only when nobody asked to choose`() {
        val one = FoundHouse("http://192.168.1.5:9292".toHttpUrl(), "ready")
        val two = FoundHouse("http://192.168.1.6:9292".toHttpUrl(), "ready")
        assertEquals("a new box, one server", one, takenByItself(listOf(one), asked = false, typed = ""))
        assertNull("somebody pressed Change server", takenByItself(listOf(one), asked = true, typed = ""))
        assertNull("there is something to choose", takenByItself(listOf(one, two), asked = false, typed = ""))
        assertNull("somebody is typing an address", takenByItself(listOf(one), asked = false, typed = "192.168"))
        assertNull(takenByItself(emptyList(), asked = false, typed = ""))
    }

    private fun golden(name: String) = checkNotNull(javaClass.getResource("/golden/$name.json")).readText()
    private val servers = mutableListOf<HttpServer>()

    private fun serve(at: String, port: Int = 0, answer: (String) -> ByteArray) = HttpServer.create(InetSocketAddress(InetAddress.getByName(at), port), 0).apply {
        createContext("/") { x -> answer(x.requestURI.path).let { x.sendResponseHeaders(200, it.size.toLong()); x.responseBody.use { o -> o.write(it) } } }
        start()
    }.also { servers += it }

    @After
    fun stop() = servers.forEach { it.stop(0) }

    @Test
    fun `only the neighbours in our own network are asked`() {
        fun of(own: String, prefix: Int) = neighbours(InetAddress.getByName(own), prefix).map { it.hostAddress }
        val all = of("192.168.1.40", 24)
        assertEquals(253, all.size)
        assertEquals(listOf("192.168.1.1", "192.168.1.254"), listOf(all.first(), all.last()))
        assertFalse("not itself", "192.168.1.40" in all)
        assertEquals("of a large network the part around us", listOf("10.0.2.1", "10.0.2.254"), of("10.0.2.16", 8).let { listOf(it.first(), it.last()) })
        assertEquals(listOf("192.168.1.41"), of("192.168.1.42", 30))
        assertEquals("a public address has no neighbours of ours", emptyList<String>(), of("203.0.113.5", 24))
        assertEquals(emptyList<String>(), of("fd00::5", 64))
        assertEquals("a cable to one other box", emptyList<String>(), of("192.168.1.42", 32))
    }

    @Test
    fun `whoever answers says who it is, and only a Tallylamp is one`() = runBlocking {
        val port = serve("127.0.0.2") { golden("boot-signed-out").encodeToByteArray() }.address.port
        serve("127.0.0.3", port) { "<html>A printer</html>".encodeToByteArray() }
        serve("127.0.0.4", port) { golden("boot-setup").encodeToByteArray() }
        val found = findHouses((1..9).map { InetAddress.getByName("127.0.0.$it") }, port, patienceMs = 300).toList().sortedBy { it.address.host }
        assertEquals(listOf(FoundHouse("http://127.0.0.2:$port/".toHttpUrl(), "signed-out"), FoundHouse("http://127.0.0.4:$port/".toHttpUrl(), "setup")), found)
    }

    // ---- the app it gives ----

    private val boot = WireJson.decodeFromString(Boot.serializer(), golden("boot-signed-out"))

    @Test
    fun `a newer app is offered, and one that is too old has to be`() {
        val app = checkNotNull(boot.app)
        assertEquals(AppNews.Newer(app, must = false), AppNews.of(boot, app.versionCode - 1))
        assertEquals("the same", AppNews.Current, AppNews.of(boot, app.versionCode))
        assertEquals("one that somebody built and put in by hand", AppNews.Current, AppNews.of(boot, app.versionCode + 1))
        assertEquals(AppNews.Newer(app, must = true), AppNews.of(boot.copy(oldestApp = 5), 4))
        assertEquals("nothing to give", AppNews.TooOld, AppNews.of(boot.copy(oldestApp = 5, app = null), 4))
        assertEquals(AppNews.Current, AppNews.of(boot.copy(app = null), 1))
    }

    @Test
    fun `it is there when all of it is, and it is what was promised`() = runBlocking {
        val dir = Files.createTempDirectory("app").toFile()
        val file = ByteArray(300_000) { (it * 7).toByte() }
        var asked = 0
        var gives = file
        val at: HttpUrl = "http://127.0.0.1:${serve("127.0.0.1") { asked++; gives }.address.port}/api/app/tallylamp.apk".toHttpUrl()
        val sum = MessageDigest.getInstance("SHA-256").digest(file).joinToString("") { "%02x".format(it) }
        val offer = AppOffer(7, "1.2.3", file.size.toLong(), sum)
        val to = File(dir, "tallylamp-7.apk")

        gives = file.copyOf(200_000)
        assertThrows(NotThatApp::class.java) { runBlocking { fetchApp(OkHttpClient(), at, offer, to) {} } }
        gives = file.copyOf().also { it[5] = 99 }
        assertThrows(NotThatApp::class.java) { runBlocking { fetchApp(OkHttpClient(), at, offer, to) {} } }
        assertEquals("nothing of that is left", emptyList<String>(), dir.list()!!.toList())

        gives = file
        val far = mutableListOf<Float>()
        assertTrue(fetchApp(OkHttpClient(), at, offer, to, far::add).readBytes().contentEquals(file))
        assertEquals(1f, far.last(), 0f)
        assertEquals(far.sorted(), far)
        val before = asked
        fetchApp(OkHttpClient(), at, offer, to) {}
        assertEquals("it is here already", before, asked)
        dir.deleteRecursively()
        Unit
    }

    // ---- the list the arrows go through ----

    @Test
    fun `a list that was read while a channel was open says nothing of it once that has shut`() {
        val read = WireJson.decodeFromString(GuideSync.serializer(), golden("guide-sync"))
        val copy = read.copy(channels = read.channels.map { if (it.key == "c:us:harbor-news") it.copy(lock = "open") else it })
        val list = Lineup(copy) { copy.from }.shut()
        assertEquals("shut" to null, list["c:us:harbor-news"]!!.let { it.lock to it.on })
        assertEquals("the arrows still go by it", "c:us:harbor-news", list.beside("c:us:otter-kids", 1)?.key)
    }

    @Test
    fun `a list goes round, and knows what is on without asking`() {
        val copy = WireJson.decodeFromString(GuideSync.serializer(), golden("guide-sync"))
        var now = copy.from
        val list = Lineup(copy) { now }
        assertEquals(listOf("c:us:otter-kids", "c:us:harbor-news", "c:us:otter-kids"), listOf(1, 2, -1).map { list.beside("c:us:harbor-news", it)!!.key })
        assertEquals("not in this list", null, list.beside("c:us:nobody", 1))
        val card = list["c:us:harbor-news"]!!
        assertEquals(listOf("Harbor News", "channel", "Evening Watch", "Late Watch", "c:us:harbor-news", true), listOf(card.title, card.kind, card.on?.title, card.on?.next, card.play?.key, card.fav))
        now = card.on!!.stop
        assertEquals("Late Watch", list["c:us:harbor-news"]!!.on?.title)
        now = copy.to + 100_000
        assertEquals("where the listings end nothing is made up", null, list["c:us:harbor-news"]!!.on)
    }

    @Test
    fun `of a list of thousands there is the part around somebody, also over its end`() {
        assertEquals("in the middle", listOf(2900 to 201), around(3000, 100, 9000))
        assertEquals("over the beginning", listOf(8950 to 50, 0 to 151), around(50, 100, 9000))
        assertEquals("over the end", listOf(8890 to 110, 0 to 91), around(8990, 100, 9000))
        assertEquals("a short one is whole", listOf(0 to 48), around(47, 100, 48))
        assertEquals(emptyList<Pair<Int, Int>>(), around(0, 100, 0))

        fun part(from: Int, n: Int) = GuideWindow("all", 0, 100, from, 9000, version = 1, channels = List(n) { GuideChannel("c:${from + it}", "Channel ${from + it}", from + it, hue = "general") }, rows = List(n) { emptyList() })
        val list = Lineup.partOf("all", around(50, 100, 9000).map { (from, n) -> part(from, n) }) { 5 }
        assertEquals("c:51", list.beside("c:50", 1)!!.key)
        assertEquals("the last one is before the first", "c:8999", list.beside("c:0", -1)!!.key)
        assertEquals("nobody knows here what comes after this part", null, list.beside("c:150", 1))
        assertEquals(listOf(false, true, true, true), listOf("c:50", "c:120", "c:8960", "c:4000").map { list.ends(it, 40) })
    }
}
