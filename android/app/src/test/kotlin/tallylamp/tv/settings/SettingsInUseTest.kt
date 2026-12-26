package tallylamp.tv.settings

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.keys.Action
import tallylamp.core.keys.IDLE_ACTIONS
import tallylamp.core.settings.All
import tallylamp.core.settings.Group
import tallylamp.core.settings.IDLE
import tallylamp.core.settings.Opens
import tallylamp.core.settings.Settings

/** A switch that does nothing is worse than none. What the sources read and what the pages offer is held side by side here, so that neither runs away from the other when somebody builds on. */
class SettingsInUseTest {
    private val android = generateSequence(File("").absoluteFile) { it.parentFile }.first { File(it, "settings.gradle.kts").exists() }
    private fun sources(vararg modules: String) = modules.flatMap { m -> File(android, "$m/src/main/kotlin").walk().filter { it.extension == "kt" } }

    /** All.Guide.hours by the id it is saved under. */
    private val names: Map<String, String> by lazy {
        var part = ""
        buildMap {
            for (line in File(android, "core/src/main/kotlin/tallylamp/core/settings/All.kt").readLines()) {
                Regex("""^ {4}object (\w+) : Part""").find(line)?.let { part = it.groupValues[1] }
                Regex("""^ {8}val (\w+) = add\("([^"]+)"""").find(line)?.let { put(it.groupValues[2], "All.$part.${it.groupValues[1]}") }
            }
        }
    }

    @Test
    fun `the pages offer every setting that something reads, and no other`() {
        assertEquals("every one was found in the source", All.screen.map { it.id }.toSet(), names.keys)
        // The settings page shows them and says things about them, which is not reading.
        val code = sources("app", "core", "player").filter { "/tv/settings/" !in it.path && "/core/settings/" !in it.path }.joinToString("\n") { it.readText() }
        val read = names.filterValues { Regex(Regex.escape(it) + """\b""").containsMatchIn(code) }.keys
        assertEquals("read by now: take these out of IDLE (core/settings/Idle.kt)", emptySet<String>(), IDLE intersect read)
        // The two below are read where the settings themselves are: the margins page and the door in core/locks are both part of what somebody sees.
        assertEquals("nothing reads these: put them into IDLE, or read them", emptySet<String>(), names.keys - read - IDLE)
    }

    @Test
    fun `a key can be given every action that something does, and no other`() {
        val code = sources("app").filter { "/tv/settings/" !in it.path }.joinToString("\n") { it.readText() }
        val done = Action.entries.filter { Regex("""\bAction\.${it.name}\b""").containsMatchIn(code) }.toSet()
        assertEquals("done by now: take these out of IDLE_ACTIONS (core/keys/Offers.kt)", emptySet<Action>(), IDLE_ACTIONS intersect done)
        // Digits are typed by the key engine, and nobody has to say that a key does nothing.
        assertEquals("nothing does these: put them into IDLE_ACTIONS, or do them", emptySet<Action>(), Action.entries.toSet() - done - IDLE_ACTIONS - Action.NUMBER)
    }

    @Test
    fun `a line is there when it means something`() {
        fun ids(g: Group, s: Settings) = linesOf(g, s).map { it.id }
        val none = Settings()
        assertTrue(All.ThisTv.channel.id !in ids(Group.THIS_TV, none))
        assertTrue(All.ThisTv.channel.id in ids(Group.THIS_TV, none.with(All.ThisTv.opens, Opens.CHANNEL)))
        assertTrue(All.Locks.open.id !in ids(Group.PEOPLE, none) && All.Locks.open.id in ids(Group.PEOPLE, none.with(All.Locks.settings, true)))
        for (g in Group.entries) assertEquals("$g", emptySet<String>(), ids(g, none).toSet() intersect IDLE)
    }
}
