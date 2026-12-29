package tallylamp.tv.box

import java.io.File
import java.nio.file.Files
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.cancel
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.delay
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.tune.Remembered
import tallylamp.core.wire.Card

class FilesTest {
    private val dir = Files.createTempDirectory("box").toFile()
    private val scope = CoroutineScope(Dispatchers.Default + Job())

    @After
    fun clean() {
        scope.cancel()
        dir.deleteRecursively()
    }

    private fun until(ok: () -> Boolean) = runBlocking { for (i in 0 until 200) if (ok()) return@runBlocking else delay(10) }.also { assertTrue("it never came", ok()) }

    @Test
    fun `what was written is there after the app was gone, and each person has their own`() {
        val files = BoxFiles(dir, scope)
        assertNull("a new box", files.known.read())
        files.known.write(Known(address = "http://192.168.1.5:9292/", person = "sam"))
        files.memory.write("sam", Remembered(last = Card("c:us:a", "channel", "A")))
        files.memory.write("../mila", Remembered(last = Card("c:us:b", "channel", "B")))
        until { BoxFiles(dir, scope).run { known.read()?.person == "sam" && memory.read("sam")?.last?.key == "c:us:a" && memory.read("../mila")?.last?.key == "c:us:b" } }
        assertTrue("a name is no way out of the directory", dir.parentFile!!.list()!!.none { it.startsWith("mila") })
        assertNull(files.memory.read("ada"))
    }

    @Test
    fun `half a file is as if there was none, and the next write is whole`() {
        File(dir, "house.json").writeText("""{"address":"http://192.""")
        val files = BoxFiles(dir, scope)
        assertNull(files.known.read())
        files.known.write(Known(address = "http://a/"))
        until { files.known.read()?.address == "http://a/" }
        File(dir, "house.json").writeText("""{"address":"http://a/","moon":1}""")
        assertEquals("from a newer app", "http://a/", files.known.read()?.address)
    }

    @Test
    fun `the sign-in is written when it is given, not later`() {
        val files = BoxFiles(dir, scope)
        assertEquals(false, files.signedIn)
        files.cookies.write("http://a:9292\ntallylamp=secret")
        assertEquals(true, BoxFiles(dir, scope).signedIn)
        files.cookies.write("")
        assertEquals(false, files.signedIn)
        assertEquals("nothing half written is left", emptyList<String>(), dir.list()!!.filter { it.endsWith(".part") })
    }
}
