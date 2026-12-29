package tallylamp.tv.guide

import tallylamp.core.guide.OWN_LIST
import tallylamp.tv.kit.Sending
import kotlinx.coroutines.async
import kotlinx.coroutines.launch
import tallylamp.core.browse.Marked
import tallylamp.core.browse.listMoved
import tallylamp.core.browse.Of
import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.PROVIDER_GROUP
import tallylamp.core.guide.Program
import tallylamp.core.guide.RECENT
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.Stamped
import tallylamp.core.house.orNull
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Opens
import tallylamp.core.wire.Card
import tallylamp.core.wire.OnAir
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

    /** [from]: the list it was picked from, which the arrows then go through; null where it was in none. [full]: on the whole screen at once. */
    fun watch(c: ChannelRow, from: String?, full: Boolean, on: Program? = null) {
        // What was only on lately is no list to go through: the arrows keep the one they had.
        if (from != null && from != RECENT) hub.zapThrough(from)
        play(Target(c.key), c.card(on), full)
    }

    /** From its start: from the provider's archive, or from what the house still has of it. */
    fun replay(c: ChannelRow, p: Program, full: Boolean) = play(Target(c.key, start = p.start, stop = p.stop), c.card(p), full)

    private fun play(target: Target, card: Card, full: Boolean) {
        if (tv.outside.takes(target, card)) return
        if (full) tv.full { it?.play(target, card) } else hub.tuner.play(target, card)
    }

    /** The app opens on this channel from now on. */
    fun startWith(c: ChannelRow) {
        if (tv.settings.change { it.with(All.ThisTv.channel, c.key).with(All.ThisTv.opens, Opens.CHANNEL) }) say("${c.name} is now the startup channel.", Notices.Kind.GOOD)
    }

    fun startAsBefore() {
        if (tv.settings.change { it.without(All.ThisTv.channel).without(All.ThisTv.opens) }) say("Tallylamp will open on Home.", Notices.Kind.GOOD)
    }

    // ---- a channel ----

    /** It leaves every list at once and comes back with Undo, so the house is told now and not in six seconds: what is in a list is the house's word. */
    fun hide(c: ChannelRow) {
        val marks = hub.catalogue.marks
        marks.show(Of.HIDDEN, c.key, Marked.YES)
        ask({ hub.client.hidden(c.key, true) }, no = { marks.show(Of.HIDDEN, c.key, null) }, did = "hidden") {
            tv.notices.undo("${c.name} is hidden.", back = {
                marks.show(Of.HIDDEN, c.key, null)
                ask({ hub.client.hidden(c.key, false) }, no = { marks.show(Of.HIDDEN, c.key, Marked.YES) }, did = "hidden")
            }, gone = {}, about = listOf("hidden/${c.key}"))
        }
    }

    fun show(key: String, name: String) = ask({ hub.client.hidden(key, false) }, did = "hidden") { say("$name is shown again.", Notices.Kind.GOOD) }

    fun tryFirst(c: ChannelRow, source: String?) = ask({ hub.client.firstFeed(c.key, source) }) { say(if (source == null) "The feed is chosen automatically again." else "This feed of ${c.name} is tried first from now on.", Notices.Kind.GOOD) }

    fun useVersion(c: ChannelRow, source: String) {
        hub.tuner.play(Target(c.key, source = source), c.card())
    }

    // ---- own lists ----

    fun inList(list: Scope, c: ChannelRow, on: Boolean, done: () -> Unit) {
        ask({ hub.client.editList(list.id) { if (on) it - c.key + c.key else it - c.key } }, did = "lists") {
            say(if (on) "Added ${c.name} to ${list.name}." else "Removed ${c.name} from ${list.name}.", Notices.Kind.GOOD)
            done()
        }
    }

    /** [form]: the name is in it until the house has the list; [done] then. */
    fun newList(name: String, keys: List<String>, form: Sending, done: (Scope) -> Unit = {}) = form.send({ hub.client.addList(name, keys) }) {
        say("Created $name.", Notices.Kind.GOOD)
        hub.did("lists")
        done(it)
    }

    fun renameList(id: String, name: String, form: Sending, done: () -> Unit) = form.send({ hub.client.editList(id, name) { it } }) {
        hub.did("lists")
        say("Renamed the list to $name.", Notices.Kind.GOOD)
        done()
    }

    /** Taken out of the groups at once, and really gone when nobody took it back. */
    fun removeList(id: String, name: String, stamp: String = "") {
        val off = tv.settings.now[All.Channels.groupsOff]
        tv.settings.choose(All.Channels.groupsOff, off + id)
        val back: () -> Unit = { tv.settings.choose(All.Channels.groupsOff, tv.settings.now[All.Channels.groupsOff] - id) }
        // It may be renamed or filled by another device while this waits: then the Undo goes at once. The house has the last word, by the stamp of what was pressed on.
        val moved: suspend () -> String? = {
            hub.client.lists().orNull()?.let { all ->
                val now = all.firstOrNull { it.id.removePrefix(OWN_LIST) == id.removePrefix(OWN_LIST) }
                // What this TV itself was still writing to it when "Delete" was pressed is no change.
                val mine = hub.client.ownStamp(Stamped.LIST, id, stamp)
                listMoved(if (now?.stamp == mine) mine else stamp, now, name)
            }
        }
        fun leaves(why: String) {
            back()
            if (why.isNotEmpty()) tv.notices.say(why, Notices.Kind.WARN)
            hub.did("lists")
        }
        // The house is told when Undo has passed, and nothing is deleted before: the sentence says what is about to happen.
        tv.notices.undo("Deleting the list $name.", back = back, about = listOf("lists/$id"), moved = moved, lost = ::leaves, gone = {
            ask({ hub.client.removeList(id, stamp) }, { back() }, "lists") { back() }
        })
    }

    // ---- groups ----

    /** The provider's groups are hidden by the house, for this person on every screen; the others are left out on this TV. */
    fun hideGroup(s: Scope) {
        if (s.id.startsWith(PROVIDER_GROUP)) return ask({ hub.client.hidden(s.id, true) }, did = "hidden") { tv.notices.undo("${s.name} is hidden.", back = { ask({ hub.client.hidden(s.id, false) }, did = "hidden") }, gone = {}, about = listOf("hidden/${s.id}")) }
        val had = tv.settings.now
        if (!tv.settings.choose(All.Channels.groupsOff, had[All.Channels.groupsOff] + s.id)) return
        tv.undoChoice("${s.name} is hidden on this TV.", had)
    }

}
