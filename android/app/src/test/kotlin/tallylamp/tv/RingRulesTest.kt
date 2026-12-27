package tallylamp.tv

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** A device test that presses keys also looks that something stays selected (Hands.WhenItFails); one that lacks the rule would not notice a remote that leads nowhere. */
class RingRulesTest {
    private val android = generateSequence(File("").absoluteFile) { it.parentFile }.first { File(it, "settings.gradle.kts").exists() }

    @Test
    fun `every class of device tests watches that something is selected`() {
        val tests = File(android, "app/src/androidTest/kotlin").walk().filter { it.extension == "kt" && "@Test" in it.readText() }.toList()
        assertTrue("the device tests are where they were", tests.size > 30)
        assertEquals("add: @get:org.junit.Rule val ring = tallylamp.tv.Hands.WhenItFails()", emptyList<String>(), tests.filter { "WhenItFails()" !in it.readText() }.map { it.name }.sorted())
    }
}
