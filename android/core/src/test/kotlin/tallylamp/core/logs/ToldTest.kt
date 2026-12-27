package tallylamp.core.logs

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ToldTest {
    @Test
    fun `a failure says what went wrong and not with what`() {
        assertEquals("Key … was already used. If you are using … please make sure you provide a unique key for each item.", Told.plain("Key \"c:us:harbor-news\" was already used. If you are using LazyColumn/Row please make sure you provide a unique key for each item."))
        assertEquals("Unable to connect to …", Told.plain("Unable to connect to http://192.168.1.10:9292/m/abc/index.m3u8"))
        assertEquals("Failed to connect to …", Told.plain("Failed to connect to tv.example/192.168.1.10:9292"))
        assertEquals("Attempt to invoke virtual method … on a null object reference", Told.plain("Attempt to invoke virtual method 'java.lang.String Card.title' on a null object reference"))
        assertEquals("android.os.DeadObjectException", Told.plain("android.os.DeadObjectException"))
        assertEquals("nobody's mail either", "no such person …", Told.plain("no such person ada@example.com"))
        assertEquals("", Told.plain(null))
    }

    @Test
    fun `all the way down to what caused it`() {
        val e = IllegalStateException("The film \"The Glass Harbor\" is not there", java.io.IOException("404 for s:harbor-lights/1/2"))
        val t = Told.trace(e)
        assertTrue(t, t.startsWith("java.lang.IllegalStateException: The film … is not there\n  at tallylamp.core.logs.ToldTest"))
        assertTrue(t, "caused by java.io.IOException: … for …\n" in t)
        assertFalse(t, "Harbor" in t || "harbor" in t)
    }

    @Test
    fun `only a house in this network is told by itself`() {
        for (h in listOf("192.168.1.10", "10.0.2.2", "172.20.0.4", "100.80.1.2", "tallylamp", "tallylamp.local", "tv.lan", "box.home.arpa", "localhost", "127.0.0.1", "[fd12::1]", "fe80::1")) assertTrue(h, Told.atHome(h))
        for (h in listOf("tv.example.com", "8.8.8.8", "172.32.0.1", "192.169.1.1", "100.128.0.1", "2001:db8::1", "local.example")) assertFalse(h, Told.atHome(h))
    }

    @Test
    fun `the name of a thread says what it is for, and not whom it asks`() {
        for ((name, want) in listOf(
            "main" to "main", "DefaultDispatcher-worker-3" to "DefaultDispatcher-worker-3", "ExoPlayer:Playback" to "ExoPlayer:Playback", "OkHttp TaskRunner" to "OkHttp TaskRunner",
            "OkHttp http://192.0.2.7:9292/..." to "OkHttp", "OkHttp https://lamp.example.org/..." to "OkHttp", "lamp.example.org" to "a thread", "Okio Watchdog" to "Okio Watchdog", "" to "a thread",
        )) assertEquals(want, Told.thread(name))
    }
}
