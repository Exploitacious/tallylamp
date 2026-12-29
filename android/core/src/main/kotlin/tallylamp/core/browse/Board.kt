package tallylamp.core.browse

import tallylamp.core.wire.Card
import tallylamp.core.wire.EventCard
import tallylamp.core.wire.OnAir
import tallylamp.core.wire.Target
import tallylamp.core.words.Say

/**
 * A night of games as somebody reads it who looks for one: what is on, then hour by hour, and in each hour league by league. The same shape serves the other tabs: what is on now by sport,
 * the week by day. As the web app has it (web/src/lib/guide/board.ts), with the followed teams in a column of their own in front.
 */
object Board {
    enum class When(val id: String, val label: String) { NOW("now", "On now"), TODAY("today", "Today"), WEEK("week", "This week"), UNDATED("undated", "Time unknown") }

    /** What stands on the board as one: a game, or a tournament with a slot for every mat. [parts] has the others of the same name at the same moment, this one included. */
    data class Game(val e: EventCard, val parts: List<EventCard> = emptyList())

    /** [label]: a league, or the time in a column of a whole day. */
    data class Bunch(val label: String, val games: List<Game>)

    /** [note]: "In 42 minutes", under a time. [at]: the moment they all start, so that the tiles need not say it. */
    data class Column(val id: String, val title: String, val bunches: List<Bunch>, val note: String = "", val live: Boolean = false, val at: Long = 0) {
        val count get() = bunches.sumOf { b -> b.games.sumOf { maxOf(1, it.parts.size) } }
    }

    fun isLive(e: EventCard, now: Long) = e.begins in 1..now && (e.ends == 0L || e.ends > now)
    fun isOver(e: EventCard, now: Long) = e.ends in 1..now

    /**
     * Leagues most people mean when they say "the game", in the order they fill an evening. Anything else comes after them, professional leagues (they have letters for a name) before the rest.
     */
    private val BIG = "NFL,NBA,NHL,MLB,College football,MLS,Premier League,Champions League,La Liga,Serie A,Bundesliga,Ligue 1,UFC,WNBA,NASCAR,Formula 1,PGA Tour,PWHL,AHL".split(',')

    private fun weight(league: String): Int = BIG.indexOf(league).let { i ->
        when {
            i >= 0 -> i
            Regex("^[A-Z]{2,5}\\b").containsMatchIn(league) -> 50
            Regex("college|junior|youth|high school", RegexOption.IGNORE_CASE).containsMatchIn(league) -> 70
            else -> 60
        }
    }

    fun league(e: EventCard): String = e.league.ifEmpty { e.sport.replaceFirstChar { it.uppercase() } }.ifEmpty { "Other" }

    /** Followed ones first, then by the clock; a tournament is one tile, however many mats it has. */
    private fun bunches(events: List<EventCard>, of: (EventCard) -> String, follows: (EventCard) -> Boolean): List<Bunch> = events.groupBy(of).map { (label, list) ->
        val games = LinkedHashMap<String, MutableList<EventCard>>()
        for (e in list.sortedWith(compareByDescending(follows).thenBy { it.begins })) games.getOrPut(if (e.home != null && e.away != null) e.key else "${e.title}/${e.begins}") { mutableListOf() } += e
        Bunch(label, games.values.map { same -> Game(same[0], if (same.size > 1) same.sortedWith(compareBy({ it.note.length }, { it.note })) else emptyList()) })
    }

    private fun byLeague(list: List<EventCard>, follows: (EventCard) -> Boolean) =
        bunches(list, ::league, follows).sortedWith(compareByDescending<Bunch> { b -> b.games.any { follows(it.e) } }.thenBy { weight(it.label) })

    /** Games of no league are called after their sport. Under that sport they do not say it once more: alone they need no heading, and beside leagues they are the others. */
    private fun under(title: String, all: List<Bunch>) = all.map { if (it.label.equals(title, ignoreCase = true)) it.copy(label = if (all.size == 1) "" else "Other") else it }

    fun columns(events: List<EventCard>, on: When, now: Long, say: Say, sport: (String) -> String, follows: (EventCard) -> Boolean): List<Column> {
        val out = mutableListOf<Column>()
        val mine = if (on == When.UNDATED) emptyList() else events.filter(follows).sortedBy { it.begins }
        if (mine.isNotEmpty()) out += Column("mine", "Your teams", listOf(Bunch("", bunches(mine, { "" }, { false }).flatMap { it.games })), live = mine.all { isLive(it, now) })
        if (on == When.NOW || on == When.UNDATED) {
            return out + events.groupBy { it.sport.ifEmpty { "other" } }.map { (id, list) -> Column(id, sport(id), under(sport(id), byLeague(list, follows)), live = on == When.NOW) }.sortedByDescending { it.count }
        }
        val live = events.filter { isLive(it, now) }
        val ahead = events.filter { it.begins > now }
        if (live.isNotEmpty()) out += Column("live", "On now", byLeague(live, follows), live = true)
        if (on == When.TODAY) {
            for ((slot, list) in ahead.groupBy { say.slot(it.begins) }.toSortedMap()) {
                val wait = list.minOf { it.begins } - now
                // The hour that has begun is not "8 PM, in 10 minutes".
                out += Column("$slot", if (slot <= now) "Soon" else say.hour(slot), byLeague(list, follows), if (wait < 3 * 3600) "In ${Say.span(wait)}" else "", at = slot)
            }
            return out
        }
        for ((day, list) in ahead.groupBy { say.midnight(it.begins) }.toSortedMap()) {
            out += Column("$day", if (day == say.midnight(now)) "Later today" else say.day(day, now), list.sortedBy { it.begins }.let { bunches(it, { e -> say.hour(e.begins) }, follows) })
        }
        return out
    }

    /** A game as the tile it is everywhere else, for playing it. */
    fun card(e: EventCard, now: Long, source: String = "") = Card(
        key = e.key, kind = "event", title = e.title, sub = league(e), hue = e.hue, starts = e.begins, ends = e.ends, play = Target(e.key, source),
        on = if (isLive(e, now)) OnAir(e.title, e.begins, e.ends) else null,
    )

    /** A game as its card alone says it, where the board is not at hand: without its feeds. */
    fun game(c: Card) = EventCard(key = c.key, title = c.title, start = "", stop = "", hue = c.hue, state = "", begins = c.starts, ends = c.ends)

    /** The two sides of a game by its title, for a tile that knows no more than that. The visitors come first, as they are said. */
    fun sides(title: String): Pair<String, String>? = title.split(Regex(" (?:at|vs\\.?|v) ", RegexOption.IGNORE_CASE), 2).takeIf { it.size == 2 && it.all { s -> s.isNotBlank() } }?.let { it[0] to it[1] }
}
