package tallylamp.tv.guide

import kotlinx.coroutines.launch
import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.GuideWords
import tallylamp.core.guide.Marks
import tallylamp.core.guide.PROVIDER_GROUP
import tallylamp.core.guide.Program
import tallylamp.core.guide.RECENT
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Opens
import tallylamp.core.wire.Card
import tallylamp.core.wire.OnAir
import tallylamp.core.wire.RecordRequest
import tallylamp.core.wire.Recording
import tallylamp.core.wire.Reminder
import tallylamp.core.wire.ReminderRequest
import tallylamp.core.wire.Scope
import tallylamp.core.wire.Target
import tallylamp.tv.box.Tv
import tallylamp.tv.kit.Notices

internal fun ChannelRow.card(on: Program? = null) = Card(
    key, "channel", name, logo = logo, plate = plate, hue = hue, number = number, fav = favorite, on = on?.let { OnAir(it.title, it.start, it.stop) }, play = Target(key),
)

/**
 * What somebody does to a program, a channel or a group, from the guide and from the lists over the picture. It is seen at once, told to the house, said in one sentence, and taken back when the house says
 * no. What takes something away can be undone for six seconds, and is only told after that.
 */
class GuideDeeds(private val tv: Tv, private val room: GuideRoom) {
    private val hub get() = room.hub
    private fun say(words: String, kind: Notices.Kind = Notices.Kind.INFO) = tv.notices.say(words, kind)
    private fun failed(it: Failed) = say(it.say, Notices.Kind.WARN)

    /** Asks the house, and says why not when it says no. [did]: what was changed by it, as the pages hear of it (Hub.changed). */
    private fun ask(what: suspend () -> Answer<*>, no: () -> Unit = {}, did: String = "", yes: suspend () -> Unit = {}) {
        room.scope.launch {
            when (val it = what()) {
                is Good -> {
                    if (did.isNotEmpty()) hub.did(did)
                    yes()
                }
                is Failed -> {
                    no()
                    failed(it)
                }
            }
        }
    }

    // ---- watching ----

    /** [from]: the list it was picked from, which the arrows then go through. [full]: on the whole screen at once. */
    fun watch(c: ChannelRow, from: String, full: Boolean, on: Program? = null) {
        // What was only on lately is no list to go through: the arrows keep the one they had.
        if (from != RECENT) hub.zapThrough(from)
        play(Target(c.key), c.card(on), full)
    }

    /** From its start: from the provider's archive, or from what the house still has of it. */
    fun replay(c: ChannelRow, p: Program, full: Boolean) = play(Target(c.key, start = p.start, stop = p.stop), c.card(p), full)

    private fun play(target: Target, card: Card, full: Boolean) {
        hub.tuner.play(target, card)
        if (full) tv.open(Page.Watching)
    }

    /** The app opens on this channel from now on. */
    fun startWith(c: ChannelRow) {
        tv.settings.change { it.with(All.ThisTv.channel, c.key).with(All.ThisTv.opens, Opens.CHANNEL) }
        say("The app opens on ${c.name} from now on", Notices.Kind.GOOD)
    }

    fun startAsBefore() {
        tv.settings.change { it.without(All.ThisTv.channel).without(All.ThisTv.opens) }
        say("The app opens on the last channel again", Notices.Kind.GOOD)
    }

    // ---- a program ----

    fun remind(channel: String, start: Long, title: String) {
        val before = tv.settings.now[All.Recordings.before]
        val key = Marks.key(channel, start)
        room.marked(reminder = Reminder(key, channel, start, title, before))
        say(if (before == 0) "You will be reminded when $title begins" else "You will be reminded ${GuideWords.span(before * 60L)} before $title", Notices.Kind.GOOD)
        ask({ hub.client.remind(key, ReminderRequest(channel, start, title, before)) }, { room.unmarked(reminder = key) }, "reminders")
    }

    fun forgetReminder(channel: String, start: Long) {
        val it = room.marks.reminder(channel, start) ?: return
        room.unmarked(reminder = it.key)
        say("No reminder for ${it.title}")
        ask({ hub.client.forgetReminder(it.key) }, { room.marked(reminder = it) }, "reminders")
    }

    /** [stop] 0: for two hours, or until somebody stops it. [series]: every new episode at that hour. */
    fun record(channel: String, title: String, start: Long, stop: Long, series: Boolean = false, must: Boolean = false) {
        val now = room.clock.now()
        room.scope.launch {
            when (val it = hub.client.record(RecordRequest(channel, start, stop, title, fromReel = start < now, must = must, series = series))) {
                is Good -> {
                    val r = it.value
                    room.marked(recording = r)
                    val words = if (series) "Every new episode of $title will be recorded" else if (r.state == "recording" || start <= now) "$title is being recorded" else "$title will be recorded"
                    say(if (r.clash.isEmpty()) words else "$words. ${r.clash}", if (r.clash.isEmpty()) Notices.Kind.GOOD else Notices.Kind.WARN)
                    hub.did("recordings")
                }
                is Failed -> failed(it)
            }
        }
    }

    /** One that has begun is stopped, and what there is of it stays; one that is still to come is taken off the list. */
    fun unrecord(r: Recording) {
        val name = r.card.title
        if (r.state == "recording") return ask({ hub.client.stopRecording(r.id) }, did = "recordings") { say("$name is no longer being recorded. What there is of it stays") }
        room.unmarked(recording = r.id)
        tv.notices.undo("$name won't be recorded", back = { room.marked(recording = r) }, gone = { ask({ hub.client.removeRecording(r.id) }, { room.marked(recording = r) }, "recordings") })
    }

    fun keepTitle(title: Card, on: Boolean) = ask({ hub.client.watchlist(title.key, on) }, did = "watchlist") { say(if (on) "${title.title} is on your list" else "${title.title} is no longer on your list", Notices.Kind.GOOD) }

    // ---- a channel ----

    fun star(c: ChannelRow) = hub.star(c.card())

    fun hide(c: ChannelRow, gone: () -> Unit) {
        // It leaves the list at once and comes back with Undo, so the house is told now and not in six seconds: what is in the list is the house's word.
        ask({ hub.client.hidden(c.key, true) }, did = "hidden") {
            gone()
            tv.notices.undo("${c.name} is hidden", back = { ask({ hub.client.hidden(c.key, false) }, did = "hidden") }, gone = {})
        }
    }

    fun show(key: String, name: String) = ask({ hub.client.hidden(key, false) }, did = "hidden") { say("$name is back", Notices.Kind.GOOD) }

    fun tryFirst(c: ChannelRow, source: String?) = ask({ hub.client.firstFeed(c.key, source) }) { say(if (source == null) "The house chooses again which version comes first" else "This version of ${c.name} is tried first from now on", Notices.Kind.GOOD) }

    fun useVersion(c: ChannelRow, source: String) {
        hub.tuner.play(Target(c.key, source = source), c.card())
    }

    // ---- own lists ----

    fun inList(list: Scope, c: ChannelRow, on: Boolean, done: () -> Unit) {
        val keys = if (on) list.keys + c.key else list.keys - c.key
        ask({ hub.client.saveList(list.id, list.name, keys) }, did = "lists") {
            say(if (on) "${c.name} is in ${list.name}" else "${c.name} is no longer in ${list.name}", Notices.Kind.GOOD)
            done()
        }
    }

    fun newList(name: String, keys: List<String>, done: (Scope) -> Unit = {}) {
        room.scope.launch {
            when (val it = hub.client.addList(name, keys)) {
                is Good -> {
                    say("$name is there", Notices.Kind.GOOD)
                    hub.did("lists")
                    done(it.value)
                }
                is Failed -> failed(it)
            }
        }
    }

    fun renameList(id: String, name: String) {
        room.scope.launch {
            val list = room.lists().firstOrNull { it.id == id } ?: return@launch say("That list isn't there any more", Notices.Kind.WARN)
            ask({ hub.client.saveList(id, name, list.keys) }, did = "lists") { say("The list is called $name now", Notices.Kind.GOOD) }
        }
    }

    /** Taken out of the groups at once, and really gone when nobody took it back. */
    fun removeList(id: String, name: String) {
        val off = tv.settings.now[All.Channels.groupsOff]
        tv.settings.choose(All.Channels.groupsOff, off + id)
        val back = { tv.settings.choose(All.Channels.groupsOff, tv.settings.now[All.Channels.groupsOff] - id) }
        tv.notices.undo("$name is gone", back = back, gone = { ask({ hub.client.removeList(id) }, { back() }, "lists") { back() } })
    }

    // ---- groups ----

    /** The provider's groups are hidden by the house, for this person on every screen; the others are left out on this TV. */
    fun hideGroup(s: Scope) {
        if (s.id.startsWith(PROVIDER_GROUP)) return ask({ hub.client.hidden(s.id, true) }, did = "hidden") { tv.notices.undo("${s.name} is hidden", back = { ask({ hub.client.hidden(s.id, false) }, did = "hidden") }, gone = {}) }
        val off = tv.settings.now[All.Channels.groupsOff]
        tv.settings.choose(All.Channels.groupsOff, off + s.id)
        tv.notices.undo("${s.name} is hidden on this TV", back = { tv.settings.choose(All.Channels.groupsOff, tv.settings.now[All.Channels.groupsOff] - s.id) }, gone = {})
    }

    fun showGroup(id: String, name: String) = if (id.startsWith(PROVIDER_GROUP)) show(id, name) else tv.settings.choose(All.Channels.groupsOff, tv.settings.now[All.Channels.groupsOff] - id)
}
