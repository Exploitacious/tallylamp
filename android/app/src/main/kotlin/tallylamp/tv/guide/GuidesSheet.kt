package tallylamp.tv.guide

import tallylamp.tv.kit.rememberSending
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import kotlinx.coroutines.launch
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.wire.GuideRequest
import tallylamp.core.wire.GuideSource
import tallylamp.core.wire.Guides
import tallylamp.core.words.Say
import tallylamp.tv.change.BareSheet
import tallylamp.tv.change.NameEntry
import tallylamp.tv.kit.Answer as Press
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.MenuPart
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.SwitchMark
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look
import tallylamp.tv.settings.OnPhone

/** What the house knows of its program guides, for grown-ups: which there are, how they do, and the few things one does from a sofa. An address is typed on a phone. */
@Composable
fun GuidesSheet(at: Where) {
    val client = at.room.hub.client
    val words = at.room.words
    val now = at.room.clock.now()
    val scope = rememberCoroutineScope()
    var all by remember { mutableStateOf<Guides?>(null) }
    var why by remember { mutableStateOf("") }
    fun came(it: Answer<Guides>) = when (it) {
        is Good -> all = it.value
        is Failed -> at.tv.notices.say(it.say, Notices.Kind.WARN)
    }
    fun read(it: Answer<Guides>) = when (it) {
        is Good -> {
            all = it.value
            why = ""
        }
        is Failed -> why = it.say
    }
    var turn by remember { mutableIntStateOf(0) }
    LaunchedEffect(turn) {
        // The sheet was pressed for, so the pad may come; what only changed somewhere else is read without one.
        val first = client.past { client.guides() }
        if ((first as? Failed)?.code == Failed.LEFT) return@LaunchedEffect Unit.also { at.tv.sheets.close("guides") }
        read(first)
        at.room.hub.changed.collect { if (it == "guides" || it == "all") read(client.guides()) }
    }
    fun really(those: List<GuideSource>) {
        at.room.scope.launch {
            // The question said how many channels go back to the provider's guide. Where more follow one of these by now, or that cannot be read, nothing is removed.
            val now = when (val said = client.past { client.guides() }) {
                is Good -> said.value.sources
                is Failed -> return@launch at.tv.notices.say(said.say, Notices.Kind.WARN) // no words where a PIN pad was left
            }
            those.firstOrNull { was -> now.any { it.id == was.id && it.channels > was.channels } }?.let {
                at.tv.notices.say("${it.name} was changed meanwhile, so nothing was removed.", Notices.Kind.WARN)
                return@launch read(client.guides())
            }
            for (s in those) {
                val no = client.removeGuide(s.id) as? Failed ?: continue
                at.tv.notices.say(no.say, Notices.Kind.WARN)
                if (no.code == Failed.LEFT) break // one pad was left: the next one is not asked for
            }
            read(client.guides())
        }
    }
    /** They go for good, and nothing here can bring one back: so it is asked first. */
    fun remove(those: List<GuideSource>) {
        val one = those.singleOrNull()
        val used = those.sumOf { it.channels }
        at.sheet("sure") {
            QuestionSheet(
                if (one != null) "Remove ${one.name}?" else "Remove ${Say.many(those.size, "guide")}?",
                if (used > 0) "${Say.many(used, "channel")} will use the provider's guide again." else "No channel uses ${if (one != null) "it" else "them"}.",
                listOf(
                    Press("Cancel", primary = true) { at.tv.sheets.close("sure") },
                    Press("Remove", icon = Icon.TRASH) {
                        at.tv.sheets.close("sure")
                        really(those)
                    },
                ),
            )
        }
    }
    val boot = at.room.hub.boot.value
    val read = boot?.catalog?.guide ?: 0
    fun said(t: Long) = "${words.day(t, now)}, ${words.clock(t)}".removePrefix("Today, ")
    SideSheet("Program guides", if (read > 0) "Provider's guide updated ${said(read)}" else "") {
        ListRow(
            "Refresh now",
            {
                at.closing {
                    at.room.scope.launch {
                        when (val it = client.refresh()) {
                            is Good -> at.tv.notices.say("Refreshing channels and guides. This takes a few minutes.", Notices.Kind.GOOD)
                            is Failed -> return@launch at.tv.notices.say(it.say, Notices.Kind.WARN) // whoever left the pad is not asked again for each guide
                        }
                        for (s in all?.sources.orEmpty()) if (s.on) client.checkGuide(s.id) // one that was asked a moment ago says so, and that is as good
                    }
                }
            },
            Modifier.focusName("refresh", begins = true), icon = Icon.REFRESH,
        )
        val sources = all?.sources.orEmpty()
        if (all == null && why.isEmpty()) Waiting("Loading program guides")
        if (why.isNotEmpty()) {
            Words(why, Modifier.padding(horizontal = look.space.s12), color = look.tones.ink2, lines = 3)
            ListRow("Try again", { why = ""; turn++ }, Modifier.focusName("again"), icon = Icon.REFRESH)
        }
        if (sources.isNotEmpty()) MenuPart("Extra guides")
        for (s in sources) ListRow(
            s.name, { scope.launch { came(client.saveGuide(s.id, GuideRequest(on = !s.on))) } }, Modifier.focusName("guide/${s.id}"),
            s.problem.ifEmpty { if (s.busy) "Updating" else listOf(if (s.channels == 1) "Used by 1 channel" else "Used by ${s.channels} channels", if (s.fetched > 0) "updated ${said(s.fetched)}" else "").filter { it.isNotEmpty() }.joinToString(", ") },
            onHold = { at.sheet("guide") { GuideSourceSheet(at, s, ::came) { remove(listOf(s)) } } }, subLines = 2, after = { ink -> SwitchMark(s.on, inFocus = ink == look.tones.onFocus) },
        )
        val unused = sources.filter { it.channels == 0 && !it.busy }
        if (unused.isNotEmpty()) ListRow("Remove unused guides", { remove(unused) }, Modifier.focusName("unused"), unused.joinToString(", ") { it.name }, icon = Icon.TRASH)
        ListRow("Channels without a guide", { at.sheet("bare") { BareSheet(at) } }, Modifier.focusName("bare"), "Find a guide for them", icon = Icon.CHANNELS)
        ListRow("Clear saved guide data", { at.closing { at.room.forgetBox(); at.tv.notices.say("Downloading the guide and logos again", Notices.Kind.GOOD) } }, Modifier.focusName("forget"), "The guide and logos kept on this TV are downloaded again", icon = Icon.CLOSE, subLines = 2)
        // A line and not a code under the lines: what is under the last line that can be reached is cut off, and no key brings it up.
        ListRow("Add a program guide", { at.sheet("phone") { OnPhone("Add a program guide", "settings/guides") } }, Modifier.focusName("add"), "Free guides or your own, from a phone", icon = Icon.PHONE, subLines = 2)
    }
}

/** One guide: another name for it, reading it now, and letting it go. */
@Composable
private fun GuideSourceSheet(at: Where, s: GuideSource, came: (Answer<Guides>) -> Unit, remove: () -> Unit) = SideSheet(s.name, "From ${s.host}") {
    val client = at.room.hub.client
    fun does(what: suspend () -> Answer<Guides>) {
        at.tv.sheets.close("guide")
        at.room.scope.launch { came(what()) }
    }
    ListRow("Rename", {
        at.sheet("name") {
            val sending = rememberSending(at.tv)
            NameEntry("Rename this guide", s.name, "", sending) { name ->
                sending.send({ client.saveGuide(s.id, GuideRequest(name = name)) }) {
                    came(Good(it))
                    at.tv.sheets.close("name")
                    at.tv.sheets.close("guide")
                }
            }
        }
    }, Modifier.focusName("name", begins = true), icon = Icon.EDIT)
    ListRow("Refresh now", { does { client.checkGuide(s.id) } }, Modifier.focusName("check"), icon = Icon.REFRESH)
    ListRow("Remove it", { at.tv.sheets.close("guide"); remove() }, Modifier.focusName("remove"), if (s.channels == 0) "Not used by any channel" else "${Say.many(s.channels, "channel")} will use the provider's guide again", icon = Icon.TRASH, subLines = 2)
}
