package tallylamp.tv.look

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.settings.Size

/** Every text is one of the roles in [Type] as it is (docs/DESIGN.md, "Type"): a page that sets a size, a width or a weight of its own is how two sizes for one kind of thing come about. */
class TypeRolesTest {
    @Test
    fun `no text has a size, width or weight outside the roles`() {
        val main = File("src/main/kotlin")
        assertTrue(main.isDirectory)
        val outside = listOf(
            Regex("""\.copy\(.*\b(fontSize|fontWeight|lineHeight|letterSpacing|fontStyle)\s*="""), // a role, but not quite
            Regex("""\b(FontWeight|FontVariation)\s*[.(]|\bTextStyle\(|\barchivo\("""), // made by hand
            Regex("""\.(fontSize|lineHeight)(\.value)?(\.to(Px|Dp)\(\))?\s*[*/]|[0-9]f?\s*[*/]\s*[\w.]*\.(fontSize|lineHeight)\b"""), // larger by a factor
            Regex("""([0-9]f?|\))\.sp\b|\btoSp\("""), // a size of its own
        )
        // Letters drawn inside a logo or an avatar are a drawing and not text: they are sized to what holds them.
        val drawn = mapOf("Pictures.kt" to "letters", "Rail.kt" to "letters", "Paint.kt" to "size")
        val found = main.walk().filter { it.extension == "kt" && it.name != "Look.kt" }.flatMap { f ->
            f.readLines().mapIndexedNotNull { i, line ->
                val code = line.substringBefore("//").trim()
                if (code.startsWith("*") || code.startsWith("/*") || outside.none { it.containsMatchIn(code) }) return@mapIndexedNotNull null
                val letters = drawn[f.name]?.let { word -> Regex("""(val $word = .*toSp\(\))|fontSize = $word, lineHeight = $word\)""").containsMatchIn(code) } == true
                if (letters) null else "${f.name}:${i + 1} ${code.take(120)}"
            }
        }.toList()
        assertEquals(emptyList<String>(), found)
    }

    private fun roles(t: Type) = mapOf(
        "display" to t.display, "title" to t.title, "head" to t.head, "label" to t.label, "value" to t.value, "body" to t.body, "small" to t.small,
        "cell" to t.cell, "digits" to t.digits, "digitsSmall" to t.digitsSmall, "button" to t.button,
    )

    @Test
    fun `the roles have the decided sizes and weights`() {
        val said = roles(Type.of(Size.NORMAL)).mapValues { (_, s) -> "${s.fontSize.value}/${s.lineHeight.value} ${s.fontWeight?.weight}" }
        assertEquals(
            mapOf(
                "display" to "32.0/37.0 640", "title" to "25.0/30.0 620", "head" to "18.0/23.0 620", "label" to "16.0/21.0 560", "value" to "15.0/20.0 500",
                "body" to "15.0/21.0 440", "small" to "14.0/19.0 470", "cell" to "14.5/18.0 520", "digits" to "42.0/46.0 640", "digitsSmall" to "32.0/36.0 620", "button" to "16.0/21.0 590",
            ),
            said,
        )
    }

    @Test
    fun `small and large words are smaller and larger, and none is under the smallest`() {
        val normal = roles(Type.of(Size.NORMAL))
        for ((name, s) in roles(Type.of(Size.LARGE))) assertEquals(name, normal.getValue(name).fontSize.value * 1.12f, s.fontSize.value, 0.001f)
        for ((name, s) in roles(Type.of(Size.SMALL))) {
            assertEquals(name, maxOf(Type.SMALLEST, normal.getValue(name).fontSize.value * 0.94f), s.fontSize.value, 0.001f)
        }
        for (size in Size.entries) for ((name, s) in roles(Type.of(size))) assertTrue("$size $name is ${s.fontSize}", s.fontSize.value >= 13.5f)
    }
}
