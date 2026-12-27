package tallylamp.tv

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Words that the app does not say any more (docs/DESIGN.md, "Words"): each has one plain word that it gave way to. Every text in the sources that somebody could read on the screen is looked
 * through: what is between quotes and has a space or a capital letter, not in a comment, a log line or a failed check. What the app notes about itself counts: somebody reads it before it is sent.
 */
class OutWordsTest {
    /** What is out, and what is said instead. */
    private val out = mapOf(
        """\b(the|one) line\b|\bline is\b""" to "provider connection, or stream; Nothing is streaming",
        """\bhouses?\b""" to "household, or your server",
        """\breel\b|\bwinding back\b""" to "live TV buffer, rewind",
        """\b(this|other|another|every|a|each|your) screens?\b|^screens\b""" to "device, This TV",
        """\b(the|this|your|another) box\b|\bbox's\b""" to "this TV, this device",
        """\b(people|somebody|grown-?ups?|kids?)\b""" to "profiles, adult, child",
        """\bin sight\b""" to "shown",
        """\bas (it was|they were)\b|\bout of the box\b|\btaken? (it )?back\b""" to "Reset to default, Default, Undo",
        """\bcopies\b""" to "versions, feeds",
        """\bfacts\b""" to "playback statistics",
        """(?<!surround )\bsounds?\b(?! effects)""" to "audio", // "surround sound" and "sound effects" are what people call them
        """^Look$|\bLook and playing\b""" to "Appearance",
        """\b(Evening|Daylight)\b|\bGlass\b|\bTube\b""" to "Dark, Light, Background color",
        """\bAnd then\b|\bgoes away\b""" to "When the program starts",
        """\bBegin early\b|\bRun over\b|\bGo on after\b|\bNot a minute\b""" to "Start early, End late, None",
        """\bgives way\b""" to "Record even if someone is watching",
        """\btime of (my|one's|your) own\b|\bRecord a show\b""" to "Schedule a recording, Record a series",
        """\bMy list\b""" to "Watchlist",
        """(?<!API )\bkeys?\b|\bheld\b|\bpressed\b""" to "button, long press, short press",
        """\bread (the lists )?again\b|\bread(ing)? the lists\b""" to "Refresh",
        """\bgo(es|ing)? on\b""" to "Resume, Continue",
        """\bcome in\b|\blet (it|this TV|the TV) in\b|\blet in\b""" to "Sign in, Pair this TV",
        """\blabelled\b|\bGrey\b|\bany more\b|\d %|\bUser name\b""" to "labeled, Gray, anymore, 100%, Username",
        """\b(timeout|offset|gain|debugger|transition)\b""" to "plain words",
        """\bhold(ing)? (OK|Back|Left|Right|Up|Down|a button)\b""" to "long press",
        """(\d|…) (min|h)\b""" to "minutes and hours, written out",
        """\bRecent,? and All\b""" to "Favorites, Recent and My channels",
        """\bsystem's\b""" to "Handled by Android",
    ).mapKeys { (word, _) -> Regex(word, if (word.startsWith("""\b(Evening""") || word.startsWith("^Look") || word.startsWith("""\bAnd""")) emptySet() else setOf(RegexOption.IGNORE_CASE)) }

    @Test
    fun `no text says a word that is out`() {
        val sources = listOf("src/main/kotlin", "../core/src/main/kotlin", "../player/src/main/kotlin").map(::File)
        sources.forEach { assertTrue("$it", it.isDirectory) }
        val found = sources.asSequence().flatMap { it.walk() }.filter { it.extension == "kt" && "/wire/" !in it.path }.flatMap { f ->
            texts(f.readText()).filter { (_, text) -> seen(text) }.flatMap { (line, text) ->
                out.filterKeys { it.containsMatchIn(text) }.values.map { instead -> "${f.path.substringAfter("kotlin/tallylamp/")}:$line \"${text.take(80)}\" (say: $instead)" }
            }
        }.toList()
        assertEquals(found.joinToString("\n"), 0, found.size)
    }

    /** Ids, routes and names of constants are no words: they are one word, all in small or all in capital letters. */
    private fun seen(text: String) = text.any { it == ' ' } || text.firstOrNull()?.isUpperCase() == true && text.any { it.isLowerCase() }

    /** The strings of a source, with their line, without what stands in ${"$"}{…}. Comments are no strings, and neither is what only a log or a programmer reads. */
    private fun texts(code: String): List<Pair<Int, String>> {
        val found = mutableListOf<Pair<Int, String>>()
        var i = 0
        var line = 1
        fun at(s: String) = code.startsWith(s, i)
        fun step(n: Int = 1) {
            repeat(n) {
                if (i < code.length && code[i] == '\n') line++
                i++
            }
        }
        fun quiet(): Boolean {
            val from = code.lastIndexOf('\n', i) + 1
            return Regex("""\bLog\.[a-z]\(|\b(require|check|error|assert)\w*\(|@SerialName|Regex\(""").containsMatchIn(code.substring(from, i))
        }
        /** Reads a string from its opening quote; what it holds goes to [found] when it is to be seen. */
        fun string(keep: Boolean) {
            val raw = at("\"\"\"")
            val quote = if (raw) "\"\"\"" else "\""
            val begins = line
            step(quote.length)
            val text = StringBuilder()
            while (i < code.length && !at(quote)) {
                if (!raw && code[i] == '\\') {
                    text.append(if (code.getOrNull(i + 1) == 'n') ' ' else code.getOrNull(i + 1) ?: ' ')
                    step(2)
                } else if (at("\${")) {
                    step(2)
                    var deep = 1
                    while (i < code.length && deep > 0) {
                        when {
                            code[i] == '"' -> string(keep)
                            else -> {
                                if (code[i] == '{') deep++
                                if (code[i] == '}') deep--
                                step()
                            }
                        }
                    }
                    text.append('…')
                } else if (code[i] == '$' && code.getOrNull(i + 1)?.isLetter() == true) {
                    step()
                    while (i < code.length && (code[i].isLetterOrDigit() || code[i] == '_')) step()
                    text.append('…')
                } else {
                    text.append(code[i])
                    step()
                }
            }
            step(quote.length)
            if (keep) found += begins to text.toString()
        }
        while (i < code.length) {
            when {
                at("//") -> while (i < code.length && code[i] != '\n') step()
                at("/*") -> {
                    var deep = 0
                    do {
                        if (at("/*")) { deep++; step(2) } else if (at("*/")) { deep--; step(2) } else step()
                    } while (i < code.length && deep > 0)
                }
                at("'") -> {
                    step()
                    while (i < code.length && code[i] != '\'') step(if (code[i] == '\\') 2 else 1)
                    step()
                }
                code[i] == '"' -> string(!quiet())
                else -> step()
            }
        }
        return found
    }

    @Test
    fun `the reader finds what is said and nothing else`() {
        val code = "val a = \"One \${b.line} two\" // \"the house\"\n/* \"the box\" */ Log.w(TAG, \"the house\")\nval c = x(\"the reel\", '\"', \"id/one\")"
        assertEquals(listOf(1 to "One … two", 3 to "the reel", 3 to "id/one"), texts(code))
        assertTrue(seen("House") && !seen("house/ends") && !seen("KEYS"))
    }
}
