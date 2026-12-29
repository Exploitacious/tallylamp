package tallylamp.core.launcher

import tallylamp.core.browse.Board
import tallylamp.core.browse.Episodes
import tallylamp.core.browse.Settle
import tallylamp.core.browse.id
import tallylamp.core.browse.titleKey
import tallylamp.core.wire.Boot
import tallylamp.core.wire.Card
import tallylamp.core.wire.Hidden
import tallylamp.core.wire.Library
import tallylamp.core.wire.Recording
import tallylamp.core.wire.Target
import tallylamp.core.words.Say

/**
 * What the house said about one person at one moment: who is on this screen, with Home, and what that person keeps. [been]: the channels this person was on here, the last first, as this box remembers
 * them. The house knows only which ones this screen was on ([Boot.recent]), whoever sat in front of it. [feeds]: of each game that is on, the channels it is on, which is asked for where the house
 * has locked something.
 */
class Said(val boot: Boot, val library: Library, val hidden: Hidden = Hidden(), val been: List<String> = emptyList(), val feeds: Map<String, List<String>> = emptyMap()) {
    val now get() = boot.now
    internal fun row(id: String): List<Card> = boot.home?.rows?.firstOrNull { it.id == id }?.cards.orEmpty()
}

/**
 * What stands on the box's home screen, out of what the house said. The house has worked out most of it for Home already: its rows have nothing in them that is for adults, hidden or refused. What
 * comes from somewhere else (Continue watching, favorites, the watchlist, recordings) is there for whoever asks for it by name, and may be any of that. The home screen of a box asks nobody, so each
 * of those is looked at first ([asks]), and what nobody can tell about is left out.
 *
 * What the house has locked stands here for nobody, also not where it is open just now, or where a grown-up on a screen of their own needs no PIN: a home screen is seen by whoever walks past. A card
 * of a channel says that it is locked. A program, a game and a recording of one do not where nothing is shut, so their channels are asked about too.
 */
class Choosing(
    private val said: Said,
    private val facts: Facts,
    private val say: Say,
    /** Pictures of episodes nobody has seen may be shown (setting "title.stills"). */
    private val stills: Boolean = true,
    /** What somebody has taken off in the launcher, and it is still off. */
    private val off: (Tile) -> Boolean = { false },
    /** False once nobody is asked any more: then what is not known is left out. */
    private val asking: Boolean = true,
    /** The tiles of the row that somebody has put into Watch Next by hand: copies that stay there when the row has them no more, so each is looked at as if it were new ([refused]). */
    byHand: List<Tile> = emptyList(),
) {
    private val now = said.now
    private val questions = LinkedHashSet<String>()
    private val used = HashSet<String>()

    /** What has to be asked before these can stand anywhere: keys of films, shows, episodes and channels. With the answers it is chosen again, until there is nothing left to ask. */
    val asks: Set<String> get() = questions

    /** Everything that was looked up. */
    val looked: Set<String> get() = used

    private val hiddenChannels = said.hidden.channels.map { it.key }.toSet()
    private val hiddenGroups = said.hidden.groups.map { it.key.removePrefix("group:") }.toSet()
    private val locks = said.boot.locks?.any == true

    private fun fact(key: String): Fact? {
        used += key
        return facts[key, now] ?: null.also { questions += key }
    }

    /** It is known not to be for adults. While somebody can still be asked, what is not known yet has its place already, or too much would be asked for. */
    private fun clean(key: String): Boolean = fact(key)?.let { !it.no } ?: asking

    /** The same, not locked, and nobody has hidden it, alone or with all of its groups. */
    private fun fine(channel: String): Boolean {
        if (channel in hiddenChannels || !clean(channel) || locks && facts[channel, now]?.locked == true) return false
        val groups = facts[channel, now]?.groups.orEmpty()
        return groups.isEmpty() || hiddenGroups.isEmpty() || !hiddenGroups.containsAll(groups)
    }

    /** What is on a channel that may stand here. A game is kept out when every channel it is on is, or when nobody knows which those are. */
    private fun open(c: Card): Boolean = c.lock.isEmpty() && (!locks || if (c.kind == "event") said.feeds[c.key].orEmpty().any(::fine) else fine(c.key))

    /** A recording of a channel that may stand here. */
    private fun open(r: Recording) = r.card.lock.isEmpty() && fine(r.channel)

    // ---- Watch Next ----

    private val recordings = said.library.recordings.associateBy { it.card.key }

    private val watchNext: List<Tile> = said.library.`continue`.mapNotNull { c ->
        when (c.kind) {
            "film" -> if (c.progress != null && clean(c.key)) film(Place.NEXT, c) else null
            "episode" -> if (Episodes.parts(c.key) != null && clean(c.key)) episode(c) else null
            "recording" -> recordings[c.key]?.takeIf { c.progress != null && c.lock.isEmpty() && open(it) }?.let { recording(Place.NEXT, it.copy(card = c)) }
            else -> null // a channel that was left on the reel goes on being on: the row below has what is on
        }
    }.distinctBy { it.id }.filterNot(off)

    // ---- the row ----

    private val taken = HashSet<String>().apply { addAll(watchNext.map { it.id }) }

    /** Once in both places, and nothing that somebody has taken off. */
    private fun MutableList<Tile>.put(t: Tile): Boolean {
        if (t.id in taken || off(t)) return false
        taken += t.id
        return add(t)
    }

    /** The first [most] of them. The rest is not even looked at, because looking may be a question to the house. */
    private fun MutableList<Tile>.some(most: Int, from: Sequence<Tile>) {
        var left = most
        val each = from.iterator()
        while (left > 0 && each.hasNext()) if (put(each.next())) left--
    }

    /** On for longer than a moment. */
    private fun Card.live() = on?.let { it.start <= now && it.stop > now + MOMENT } == true

    private val row: List<Tile> = buildList {
        val leads = said.boot.home?.lead
        val lead = leads?.card
        val games = listOfNotNull(lead) + said.row("tonight") // the game of their team leads Home, and is in no row of it then
        some(2, games.asSequence().filter { it.kind == "event" && it.live() && open(it) }.map(::game))
        some(2, said.row("on-for-you").asSequence().filter { it.play != null && it.live() && !(it.about.startsWith("m:") && it.about in taken) && open(it) }.map { if (it.kind == "event") game(it) else program(it) })
        // A program for them may be on a channel that is a favorite too. That channel is there already.
        val there = map { it.card.key }.toSet()
        val favorites = said.library.favorites.filter { it.kind == "channel" }
        val screens = said.boot.recent.filter { it.kind == "channel" }.associateBy { it.key }
        val theirs = favorites.ifEmpty { said.been.mapNotNull(screens::get) }.filter { it.key !in there && it.play != null && it.lock.isEmpty() }.map { it.copy(on = Settle.on(it.on, now)) }
        // One that says what is on is worth more here than one that has no listings, however dear.
        some(6 - size, theirs.sortedBy { it.on == null }.asSequence().filter { !grownUps(it.on?.title) && fine(it.key) }.map(::channel))
        // What is about the same film or show is no second tile of it.
        taken += filter { it.card.about.isNotEmpty() }.map { it.card.about }

        some(4, said.library.recordings.asSequence().filter { (it.state == "done" || it.state == "partial") && !it.card.seen && it.card.progress == null }.sortedByDescending { it.start }
            .filter(::open).map { recording(Place.ROW, it) })
        some(6, said.row("picked").asSequence().filter(::worth).map { title(it, it.why) })
        some(4, said.library.watchlist.asSequence().filter { worth(it) && clean(it.key) }.map { title(it, "On your watchlist") })
        val fresh = listOfNotNull(lead?.takeIf { leads.reason.startsWith("New") }) + turns(said.row("new-films"), said.row("new-shows"))
        some(MOST - size, fresh.asSequence().filter(::worth).map { title(it, if (it.kind == "show") "New show" else "New movie") })
    }

    private fun worth(c: Card) = (c.kind == "film" || c.kind == "show") && !c.seen && c.taste != "less" && c.progress == null

    val tiles: Tiles = Tiles(watchNext, row.take(MOST))

    // ---- what was put there by hand ----

    /** By [Tile.key]: of [byHand], what may stand here for nobody any more, because it is locked, hidden or for adults by now, or nobody can tell. */
    val refused: Set<String> = byHand.filter(::refuses).map { it.key }.toSet()

    private fun refuses(t: Tile): Boolean = when (t.kind) {
        Kind.CHANNEL, Kind.PROGRAM -> !fine(t.card.key)
        Kind.GAME -> locks && said.feeds[t.card.key].orEmpty().none(::fine)
        Kind.RECORDING -> said.library.recordings.firstOrNull { it.card.key == t.card.key }.let { r -> if (r == null) locks else !open(r) }
        Kind.FILM, Kind.SHOW, Kind.EPISODE -> !clean(t.card.key)
    }

    // ---- tiles ----

    /** Only what is needed to open it, and for the first moment after that: the names and the pictures. */
    private fun Card.bare(play: Target? = this.play) = Card(key, kind, title, sub, year, poster = poster, wide = wide, logo = logo, plate = plate, tone = tone, hue = hue, number = number, starts = starts, ends = ends, about = about, play = play)

    private fun film(place: Place, c: Card): Tile {
        val f = fact(c.key)
        val year = c.year.takeIf { it > 0 }?.toString().orEmpty()
        return Tile(
            place, c.titleKey, Kind.FILM, c.title, f?.plot.orEmpty(), Face(c.title, year, wide = c.wide.ifEmpty { f?.wide.orEmpty() }, poster = c.poster.ifEmpty { f?.poster.orEmpty() }, tone = c.tone.ifEmpty { f?.tone.orEmpty() }, hue = c.hue),
            c.bare(c.play ?: Target(c.key)), year = c.year, secs = c.progress?.dur?.toLong() ?: f?.secs ?: 0, at = c.progress?.pos?.toLong() ?: 0, updated = c.progress?.updated ?: 0,
        )
    }

    private fun episode(c: Card): Tile {
        val f = fact(c.key)
        val e = checkNotNull(Episodes.parts(c.key))
        val next = c.progress == null
        // The picture of an episode nobody has seen can give something away.
        val wide = if (next && !stills) f?.wide.orEmpty() else c.wide.ifEmpty { f?.wide.orEmpty() }
        return Tile(
            Place.NEXT, c.titleKey, Kind.EPISODE, c.title, f?.plot.orEmpty(), Face(c.title, listOf(Say.episode(c.key), c.sub).filter { it.isNotEmpty() }.joinToString(", "), wide = wide, poster = c.poster, tone = c.tone, hue = c.hue),
            c.bare(c.play ?: Target(c.key)), season = e.season, number = e.number, name = c.sub, secs = c.progress?.dur?.toLong() ?: f?.secs ?: 0, at = c.progress?.pos?.toLong() ?: 0, next = next, updated = c.progress?.updated ?: 0,
        )
    }

    private fun title(c: Card, why: String): Tile {
        val f = fact(c.key)
        val facts = listOfNotNull(why.ifEmpty { null }, c.year.takeIf { it > 0 }?.toString())
        val line = if (why.startsWith("New")) facts.joinToString(", ") else facts.firstOrNull().orEmpty()
        return Tile(
            Place.ROW, c.titleKey, if (c.kind == "show") Kind.SHOW else Kind.FILM, c.title, sentences(line, f?.plot.orEmpty()),
            Face(c.title, line, wide = c.wide.ifEmpty { f?.wide.orEmpty() }, poster = c.poster.ifEmpty { f?.poster.orEmpty() }, tone = c.tone.ifEmpty { f?.tone.orEmpty() }, hue = c.hue),
            c.bare(), page = true, year = c.year, secs = if (c.kind == "show") 0 else f?.secs ?: 0,
        )
    }

    private fun recording(place: Place, r: Recording): Tile {
        val c = r.card
        val e = CODE.matchEntire(r.code)?.destructured
        val where = r.channelName.ifEmpty { c.sub }
        // A tile has no hours beside its name: of one that goes by its channel the name has them, and the channel is not said a second time.
        val name = say.called(c)
        val on = if (Say.byChannel(c)) "" else where
        // Never "yesterday": tomorrow the tile would still say so.
        val line = listOf(on, r.code.ifEmpty { say.shortDate(r.start) }).filter { it.isNotEmpty() }.joinToString(", ")
        val recorded = "Recorded ${say.shortDate(r.start)}" + if (Say.byChannel(c)) "" else " on ${where.ifEmpty { "TV" }}"
        return Tile(
            place, c.key, Kind.RECORDING, name, sentences(if (place == Place.ROW) recorded else line, r.about),
            Face(name, line, wide = c.wide, poster = c.poster, logo = c.logo, channel = where, plate = c.plate, tone = c.tone, hue = c.hue), c.bare(c.play ?: Target(c.key)),
            season = e?.component1()?.toIntOrNull() ?: 0, number = e?.component2()?.toIntOrNull() ?: 0, name = if (c.sub == where) "" else c.sub,
            secs = c.progress?.dur?.toLong() ?: r.secs.takeIf { it > 0 } ?: (r.stop - r.start), at = c.progress?.pos?.toLong() ?: 0, updated = c.progress?.updated ?: 0,
        )
    }

    private fun until(stop: Long) = "until ${say.clock(stop)}"

    private fun channel(c: Card): Tile {
        val on = c.on?.takeIf { it.stop > now }
        val next = on?.next.orEmpty().let { if (it.isEmpty() || grownUps(it)) "" else "Then $it" }
        return Tile(
            Place.ROW, c.key, Kind.CHANNEL, c.title, sentences(if (on == null) c.on?.title.orEmpty() else "${on.title}, ${until(on.stop)}", next),
            Face(c.on?.title ?: c.title, if (c.on == null) "" else c.title, if (on == null) "" else until(on.stop), logo = c.logo, channel = c.title, plate = c.plate, hue = c.hue, on = true),
            c.bare(c.play ?: Target(c.key)).copy(on = null), from = on?.start ?: 0, until = on?.stop ?: 0,
        )
    }

    private fun program(c: Card): Tile {
        val on = checkNotNull(c.on)
        val f = c.about.ifEmpty { null }?.let(::fact)
        return Tile(
            Place.ROW, c.id, Kind.PROGRAM, c.title, sentences("${c.sub}, ${until(on.stop)}", c.why, f?.plot.orEmpty()),
            Face(c.title, c.sub, until(on.stop), wide = c.wide.ifEmpty { f?.wide.orEmpty() }, poster = c.poster.ifEmpty { f?.poster.orEmpty() }, logo = c.logo, channel = c.sub, plate = c.plate, tone = f?.tone.orEmpty(), hue = c.hue, on = true),
            c.bare(), from = on.start, until = on.stop,
        )
    }

    private fun game(c: Card): Tile {
        val on = checkNotNull(c.on)
        val sides = Board.sides(c.title)?.toList().orEmpty()
        return Tile(
            Place.ROW, c.key, Kind.GAME, c.title, sentences("${c.sub}, ${until(on.stop)}".removePrefix(", "), c.why),
            Face(c.title, c.sub, until(on.stop), wide = c.wide, poster = c.poster, tone = c.tone, hue = c.hue.ifEmpty { "sport" }, on = true, sides = sides),
            c.bare(c.play ?: Target(c.key)), from = on.start, until = on.stop,
        )
    }

    companion object {
        const val MOST = 20

        /** Seconds that something has to go on for: a tile for the last minute of a program is wrong before anybody is there. */
        private const val MOMENT = 120

        /** What a server writes where a child may not know what is on (internal/browse/cards.go), now and before: a TV app meets servers of both kinds. At that hour the channel does not open for them either. */
        private val GROWN_UPS = Regex("Adults only|For grown-ups")
        private fun grownUps(title: String?) = title != null && GROWN_UPS.matches(title)
        private val CODE = Regex("""S(\d+) ?E(\d+)""")

        /** One of each by turns: a new provider list has twenty films before the first show. */
        private fun <T> turns(a: List<T>, b: List<T>): List<T> = (0 until maxOf(a.size, b.size)).flatMap { listOfNotNull(a.getOrNull(it), b.getOrNull(it)) }

        /** "Like Silo. Two people look for a way out." */
        internal fun sentences(vararg parts: String): String = parts.map { it.trim() }.filter { it.isNotEmpty() }.joinToString(" ") { if (it.last() in ".!?…\"”") it else "$it." }
    }
}
