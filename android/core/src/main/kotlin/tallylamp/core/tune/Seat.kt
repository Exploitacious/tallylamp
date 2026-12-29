package tallylamp.core.tune

import kotlin.math.floor
import tallylamp.core.wire.Card
import tallylamp.core.wire.Target

/**
 * What this screen is at: what is on, what is on its way, and what stands in between. The [Tuner] changes it, and the parts of it share it.
 * What can be told from it alone is here too: where they are, and what comes back when the app is left at this moment.
 */
internal class Seat(private val clock: TuneClock, private val time: HouseTime, private val player: TunePlayer, private val been: Been) {
    var on: On? = null
    var opening: Opening? = null
    var question: Question? = null

    /** What the question is about. */
    var asked: Want? = null
    var failure: Failure? = null

    /** What waits for a PIN, and what was wanted with it. */
    var shut: Pair<Shut, Want>? = null
    var lost: Lost? = null

    /** The channel under the finger in a run of presses. */
    var passing: Card? = null

    /** The channel somebody wanted last, whatever became of that. */
    var near: Card? = null

    /** What was on when the app was left, and waits. */
    var left: Left? = null

    /** Somebody else is being chosen: what is said now could be taken for theirs. */
    var muted = false

    /** What is on its way: asked for, or waiting for a house that does not answer. */
    fun coming(): Want? = opening?.want ?: lost?.takeUnless { it.answered }?.want

    /** Whether that is what is on already, and not something else: what somebody does meanwhile is about the picture they see. */
    fun same(want: Want, o: On) = want.renews || o.live == null && want.target.key == o.key

    /** They are on their way to something else, or being asked: what becomes of what is on waits for that. */
    fun busy() = opening != null || passing != null || question != null || shut != null || muted

    /** Where they are, as something to play. */
    fun here(): Target? {
        val o = on ?: return null
        val t = o.want.target
        val at = placeOf(o)
        return when {
            !o.pictured && !o.over -> t
            o.live == null -> t.copy(key = o.key, at = at) // 0 is the start, and nothing said would be where they were
            // Also when the picture has stood still for a while and is behind for that reason alone.
            o.growing && (o.following || atEdge(o)) -> Target(channelOf(o), source = t.source)
            else -> t.copy(key = channelOf(o), start = floor(at).toLong())
        }
    }

    /** A channel or a game, for what is live and for programs from the past. */
    fun channelOf(o: On) = o.key

    /** The newest moment there is of it. While the archive is played that is now, and not how much of the archive has come in. */
    fun edge(o: On): Double = (o.live ?: return 0.0).let { if (o.archive) it.now else it.edge } + if (o.growing) (clock.now - o.edgeSince) / 1000.0 else 0.0

    /** Seconds that are here and not played yet. The list may have grown since the house last said so, and then the player has it. */
    fun toPlay(o: On): Double = maxOf((o.live ?: return 0.0).edge - o.seen.at, if (o.starving != null) 0.0 else o.seen.ahead)

    /** Nothing new of a channel has come for longer than it ever takes: the provider has stopped sending. */
    fun silent(o: On) = o.dry && o.growing && !o.archive && clock.now - o.grew > SILENT

    fun atEdge(o: On) = o.growing && edge(o) - (o.aim ?: o.seen.at) < o.lag + 10

    /** Where they are now, or where they are going. Without the [player] it is what was seen of it last: it may have something else by now. */
    fun placeOf(o: On, player: Boolean = true): Double {
        if (o.pictured && player) where()?.let { o.seen = it.copy(at = o.aim ?: it.at) }
        return o.aim ?: o.seen.at
    }

    /** What the player says, when it knows: before the beginning of everything is nowhere, and nobody is taken there. */
    fun where(): PlayerPlace? = player.place()?.takeIf { it.at > 0 || it.at == 0.0 && on?.live == null }

    /** What comes back with the app when it is left now: what is on, or on its way. Not what somebody stopped, and not what was over. */
    fun goesOn(): Left? {
        failure?.let { return it.back }
        val o = on
        val want = (coming() ?: asked?.takeIf { o == null || o.over })?.takeUnless { it.renews && o != null }
        return when {
            want != null -> leftOf(want)
            o == null || o.stopped || o.finished && !o.growing -> null
            else -> leftOf(o)
        }
    }

    fun leftOf(want: Want): Left {
        want.from?.let { return it.copy(paused = want.paused, acted = want.acted?.let(time::date) ?: it.acted) }
        val card = want.card ?: bare(want.target.key)
        return Left(want.target, card, live = isChannel(card) && (want.target.start == 0L || want.runsOn), paused = want.paused, acted = want.acted?.let(time::date), at = time.date(clock.now))
    }

    fun leftOf(o: On): Left {
        // A film goes on where the server has the place by then: somebody may have watched on in another room.
        val target = when {
            o.live == null -> o.want.target.copy(key = o.key, at = null)
            o.growing -> Target(channelOf(o), source = o.want.target.source, start = if (atNow(o)) 0 else floor(o.aim ?: o.seen.at).toLong())
            else -> o.want.target.copy(key = channelOf(o), start = floor(o.aim ?: o.seen.at).toLong())
        }
        return Left(target, o.card, live = o.growing, paused = o.paused, acted = o.acted?.let(time::date), at = time.date(clock.now), pos = if (o.live == null && o.pictured) placeOf(o) else 0.0)
    }

    /** Whether they would miss nothing if the channel came back at now. The server counts a moment as a place from a minute on, too. */
    fun atNow(o: On) = o.following || edge(o) - (o.aim ?: o.seen.at) < BEHIND

    /**
     * Where one press leads back to: the channel that is still on while another one is on its way, and otherwise the one before this. Never where they are: that press would do nothing.
     */
    fun back(): Card? {
        val o = on
        val to = passing ?: coming()?.card
        if (to != null && o != null && !o.over && isChannel(o.card) && o.card.key != to.key) return o.card
        return been.before((to ?: o?.card ?: failure?.trouble?.resume)?.key)
    }

    fun lastChannel(): Left? = been.last?.let { Left(Target(it.key), it, live = true, at = time.date(clock.now)) }

    private companion object {
        /** Seconds behind the edge from which on a channel is a place to come back to. */
        const val BEHIND = 60.0

        /** Milliseconds. A piece of a channel is four seconds long and rarely ten, and the house is asked every five. */
        const val SILENT = 9000L
    }
}

/** A card to go on with, wherever it is pressed: with the moment, where the key alone would mean something else. */
internal fun Card.at(target: Target): Card = if (target == Target(key)) this else copy(play = target)

/** For what a phone put on, before the house has said what it is. */
private fun bare(key: String) = Card(key = key, kind = kindOf(key), title = "")

/** What a key is of. An episode is one with its season; a show itself does not play. */
private fun kindOf(key: String) = when (key.substringBefore(':')) {
    "c" -> "channel"
    "e" -> "event"
    "s" -> "episode"
    "r" -> "recording"
    else -> "film"
}

private val KINDS = setOf("channel", "event", "film", "show", "episode", "recording", "program", "catchup")

/** A house that is newer than this app may have another word for a channel, and it is one all the same: the arrows go on from it. */
internal fun Card.known(): Card = if (kind in KINDS || ':' !in key) this else copy(kind = kindOf(key))
