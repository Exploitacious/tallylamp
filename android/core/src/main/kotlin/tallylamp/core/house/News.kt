package tallylamp.core.house

/**
 * Whether news of a change speaks of what a sentence or its Undo is about: "favorites/c:1", "lists/list:7", or "recordings" for any of them. [what] and [key] as the server sends them (Changed). News without
 * a key speaks of all of its kind, and "all" of everything: after a break nobody can say what changed. Where somebody is in something is part of what they have watched.
 */
fun speaksOf(about: String, what: String, key: String = ""): Boolean {
    if (what == "all") return true
    val kind = if (what == "progress") "seen" else what
    val news = if (key.isEmpty()) kind else "$kind/$key"
    return about == news || about.startsWith("$news/") || news.startsWith("$about/")
}
