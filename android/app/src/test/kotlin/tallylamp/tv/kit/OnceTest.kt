package tallylamp.tv.kit

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class OnceTest {
    @Test
    fun `what comes twice has a name of its own`() {
        assertEquals(listOf("cast", "on-tv", "cast#2", "cast#3"), once(listOf("cast", "on-tv", "cast", "cast")) { it })
        assertEquals(emptyList<String>(), once(emptyList<String>()) { it })
    }

    /** A list that names its rows by itself ends the app on the day a house sends something twice. */
    @Test
    fun `no list names its rows by itself`() {
        val main = File("src/main/kotlin")
        assertTrue(main.isDirectory)
        val own = Regex("""\bitems(Indexed)?\([^{)]*(,\s*key\s*=\s*|,\s*)\{""")
        val found = main.walk().filter { it.extension == "kt" && it.name != "Once.kt" }.flatMap { f ->
            f.readLines().mapIndexedNotNull { i, line -> if (own.containsMatchIn(line)) "${f.name}:${i + 1} ${line.trim().take(90)}" else null }
        }.toList()
        // The places on a wall are numbers.
        assertEquals(emptyList<String>(), found.filterNot { it.startsWith("WallPage.kt") && "items(total, key = { it })" in it })
    }
}
