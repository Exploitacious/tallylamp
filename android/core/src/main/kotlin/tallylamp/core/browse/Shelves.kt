package tallylamp.core.browse

/** What a page of movies or shows with no shelves may say. */
enum class NoShelves {
    /** Nobody has said yet how many titles there are, so nothing is said of that. */
    WAIT,

    /** There are titles, only no shelf of them. */
    RECOMMENDED,

    /** There are none: the one case in which it is said. */
    NONE,
}

/** [total]: how many of the kind this profile has, or null until the server has said. */
fun noShelves(total: Int?): NoShelves = when {
    total == null -> NoShelves.WAIT
    total > 0 -> NoShelves.RECOMMENDED
    else -> NoShelves.NONE
}
