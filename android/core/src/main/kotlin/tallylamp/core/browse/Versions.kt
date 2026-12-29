package tallylamp.core.browse

/**
 * What stands under a version, each thing once and each a sentence of its own. The server words every fact by itself, so two of them can say the same ("Plays without conversion" and "The video plays
 * without conversion."), one can be saved twice over, and one that begins in the middle of its own sentence ("about 14 MB") stands here after a full stop.
 */
fun versionNotes(vararg parts: String): String {
    val said = parts.map { sentence(it) }.filter { it.isNotEmpty() }.distinctBy { it.lowercase() }
    val told = said.any { it.contains("saved on the server", ignoreCase = true) }
    return said.filterNot { one ->
        told && one.equals("Saved on server", ignoreCase = true) || said.any { it.length > one.length && it.contains(one, ignoreCase = true) }
    }.joinToString(". ")
}

/** A version's line of facts without what its [name] above it begins with: "SD" over "SD, stereo, no subtitles" was said twice. */
fun unnamed(line: String, name: String): String {
    val first = line.substringBefore(", ")
    return if (name == first || name.startsWith("$first, ")) line.substringAfter(", ", "") else line
}

/** As it stands by itself: with a capital, and without the full stop that whoever joins it sets. */
fun sentence(words: String): String = words.trim().removeSuffix(".").replaceFirstChar { it.uppercase() }
