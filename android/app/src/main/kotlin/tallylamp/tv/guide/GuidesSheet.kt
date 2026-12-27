package tallylamp.tv.guide

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.wire.GuideRequest
import tallylamp.core.wire.GuideSource
import tallylamp.core.wire.Guides
import tallylamp.tv.change.BareSheet
import tallylamp.tv.change.NameEntry
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.MenuPart
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.QrCode
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.SwitchMark
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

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
    suspend fun read() = when (val it = client.past { client.guides() }) {
        is Good -> all = it.value
        is Failed -> why = it.say
    }
    LaunchedEffect(Unit) {
        read()
        at.room.hub.changed.collect { if (it == "guides" || it == "all") read() }
    }
    fun remove(those: List<GuideSource>) {
        all = all?.let { g -> g.copy(sources = g.sources - those.toSet()) }
        at.room.scope.launch {
            for (s in those) (client.removeGuide(s.id) as? Failed)?.let { at.tv.notices.say(it.say, Notices.Kind.WARN) }
            read()
        }
    }
    val boot = at.room.hub.boot.value
    val read = boot?.catalog?.guide ?: 0
    fun said(t: Long) = "${words.day(t, now)}, ${words.clock(t)}".removePrefix("Today, ")
    SideSheet("Program guides", if (read > 0) "The provider's own was read ${said(read)}" else "") {
        ListRow(
            "Read them again now",
            {
                at.closing {
                    at.room.scope.launch {
                        when (val it = client.refresh()) {
                            is Good -> at.tv.notices.say("The house reads its lists and guides again. That takes a few minutes.", Notices.Kind.GOOD)
                            is Failed -> at.tv.notices.say(it.say, Notices.Kind.WARN)
                        }
                        for (s in all?.sources.orEmpty()) if (s.on) client.checkGuide(s.id) // one that was asked a moment ago says so, and that is as good
                    }
                }
            },
            Modifier.focusName("refresh", begins = true), icon = Icon.REFRESH,
        )
        val sources = all?.sources.orEmpty()
        if (why.isNotEmpty()) Words(why, Modifier.padding(horizontal = look.space.s12), color = look.tones.ink2, lines = 3)
        if (sources.isNotEmpty()) MenuPart("In use beside the provider's own")
        for (s in sources) ListRow(
            s.name, { scope.launch { came(client.saveGuide(s.id, GuideRequest(on = !s.on))) } }, Modifier.focusName("guide/${s.id}"),
            s.problem.ifEmpty { if (s.busy) "It is being read" else listOf(if (s.channels == 1) "1 channel follows it" else "${s.channels} channels follow it", if (s.fetched > 0) "read ${said(s.fetched)}" else "").filter { it.isNotEmpty() }.joinToString(", ") },
            onHold = { at.sheet("guide") { GuideSourceSheet(at, s, ::came) { remove(listOf(s)) } } }, subLines = 2, after = { ink -> SwitchMark(s.on, inFocus = ink == look.tones.onFocus) },
        )
        val unused = sources.filter { it.channels == 0 && !it.busy }
        if (unused.isNotEmpty()) ListRow("Remove the ones nobody follows", { remove(unused) }, Modifier.focusName("unused"), unused.joinToString(", ") { it.name }, icon = Icon.TRASH)
        ListRow("Channels without a guide", { at.sheet("bare") { BareSheet(at) } }, Modifier.focusName("bare"), "OK on one looks for a guide that has it", icon = Icon.CHANNELS)
        ListRow("Forget what is saved on this box", { at.closing { at.room.forgetBox(); at.tv.notices.say("The guide and the logos come anew from the house", Notices.Kind.GOOD) } }, Modifier.focusName("forget"), "The copy of the guide and the logos", icon = Icon.CLOSE)
        MenuPart("Add one")
        Row(Modifier.fillMaxWidth().padding(look.space.s12), Arrangement.spacedBy(look.space.s16), Alignment.CenterVertically) {
            QrCode(client.page("settings/guides").toString(), 96.dp, "A code for a phone")
            Words("Free ones and your own addresses are on the phone, behind this code.", color = look.tones.ink2, lines = 4)
        }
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
    ListRow("Rename", { at.sheet("name") { NameEntry("Rename this guide", s.name, "") { name -> at.tv.sheets.close("name"); does { client.saveGuide(s.id, GuideRequest(name = name)) } } } }, Modifier.focusName("name", begins = true), icon = Icon.EDIT)
    ListRow("Read it again now", { does { client.checkGuide(s.id) } }, Modifier.focusName("check"), icon = Icon.REFRESH)
    ListRow("Remove it", { at.tv.sheets.close("guide"); remove() }, Modifier.focusName("remove"), if (s.channels == 0) "No channel follows it" else "${s.channels} channels go back to the provider's own", icon = Icon.TRASH, subLines = 2)
}
