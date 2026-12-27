package tallylamp.core.logs

/**
 * What the app may write down about itself. A log leaves this box, if only for the house, and it names nobody and nothing that was watched: no title, no channel, no address and no person. The words
 * of a failure often do ("Key c:harbor-news was already used"), so they are cut down to what is only about the app.
 */
object Told {
    /** The words of a failure without what they are about. */
    fun plain(words: String?): String {
        if (words.isNullOrBlank()) return ""
        val quoted = words.replace(Regex("\"[^\"]*\"|'[^']*'|“[^”]*”|`[^`]*`"), GAP)
        return quoted.split(' ', '\n', '\t').filter { it.isNotEmpty() }.joinToString(" ") { w -> if (names(w)) GAP else w }.replace(Regex("(?:$GAP[ ,.;]*){2,}"), "$GAP ").trim().take(300)
    }

    /** A word may stand if it is one: letters, with signs of a sentence around it, or a name out of code. */
    private fun names(w: String): Boolean {
        val it = w.trim('(', ')', '[', ']', ',', '.', ';', ':', '!', '?')
        if (it.isEmpty() || it == GAP) return false
        if (Regex("[a-z]+(\\.[a-z0-9_]+)+(\\.[A-Z]\\w*(\\$\\w+)*)?").matches(it)) return false // android.os.DeadObjectException
        return it.any { c -> !c.isLetter() && c != '_' && c != '-' && c != '\'' } || it.length > 40
    }

    /** The name of a thread. Those of the network are called after what they are asking: "OkHttp http://192.0.2.7/...". */
    fun thread(name: String): String = name.split(' ').takeWhile { Regex("[A-Za-z][\\w#@-]*(:[A-Za-z][\\w-]*)*").matches(it) }.joinToString(" ").ifEmpty { "a thread" }

    /** A failure as it is written down: what kind it is and where it happened, all the way down to what caused it. */
    fun trace(e: Throwable, most: Int = 60): String = buildString {
        var at: Throwable? = e
        val had = HashSet<Throwable>()
        while (at != null && had.add(at)) {
            if (at !== e) append("caused by ")
            append(at.javaClass.name)
            plain(at.message).let { if (it.isNotEmpty()) append(": ").append(it) }
            append('\n')
            for (f in at.stackTrace.take(most)) append("  at ").append(f).append('\n')
            if (at.stackTrace.size > most) append("  and ${at.stackTrace.size - most} more\n")
            at = at.cause
        }
    }

    /**
     * Whether a house is at home: in this very network, where nobody else reads along and whoever looks after it lives here. Only such a one is told by itself that the app has ended; any other only
     * when somebody presses for it.
     */
    fun atHome(host: String): Boolean {
        val h = host.trim('[', ']').lowercase()
        val four = h.split('.').mapNotNull { it.toIntOrNull()?.takeIf { n -> n in 0..255 } }
        if (four.size == 4 && h.count { it == '.' } == 3) return four[0] == 10 || four[0] == 127 || four[0] == 192 && four[1] == 168 || four[0] == 172 && four[1] in 16..31 || four[0] == 169 && four[1] == 254 || four[0] == 100 && four[1] in 64..127
        if (':' in h) return h == "::1" || h.startsWith("fc") || h.startsWith("fd") || h.startsWith("fe80")
        return '.' !in h || listOf(".local", ".lan", ".home.arpa", ".internal", ".home").any(h::endsWith)
    }

    private const val GAP = "…"
}
