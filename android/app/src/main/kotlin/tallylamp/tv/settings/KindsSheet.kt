package tallylamp.tv.settings

import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import kotlinx.coroutines.launch
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.SwitchRow
import tallylamp.tv.kit.SheetWaiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** Kinds of movies ("films") or shows ("shows") with a switch each: what is off leaves the walls and shelves of whoever watches here, on every screen. */
@Composable
internal fun KindsSheet(shelf: String) {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    var all by remember { mutableStateOf<List<Triple<String, String, Boolean>>?>(null) }
    var why by remember { mutableStateOf("") }
    var again by remember { mutableIntStateOf(0) }
    LaunchedEffect(again) {
        why = ""
        // Without the list of what is off, everything would stand there as on.
        val off = when (val it = hub.client.hiddenThings()) {
            is Good -> it.value.groups.filter { g -> g.key.startsWith("$shelf:") }
            is Failed -> return@LaunchedEffect run { why = it.say }
        }
        when (val it = hub.client.browse(shelf, limit = 1)) {
            is Good -> all = (it.value.genres.map { g -> Triple("$shelf:${g.id}", g.name, true) }.filter { g -> off.none { o -> o.key == g.first } } + off.map { o -> Triple(o.key, o.name, false) }).sortedBy { g -> g.second.lowercase() }
            is Failed -> why = it.say
        }
    }
    fun set(keys: List<String>, on: Boolean) {
        // Only what this press turns: a refusal puts those back and leaves what was pressed since.
        val turned = all.orEmpty().filter { it.first in keys && it.third != on }.map { it.first }
        if (turned.isEmpty()) return // "Show all" where all are shown: nothing to write
        fun show(to: Boolean) { all = all?.map { if (it.first in turned) it.copy(third = to) else it } }
        show(on)
        tv.scope.launch {
            (hub.client.hidden(keys, !on) as? Failed)?.let {
                show(!on)
                tv.notices.say(it.say, Notices.Kind.WARN)
            }
            hub.did("hidden")
        }
    }
    SideSheet(if (shelf == "films") MOVIE_GENRES else SHOW_GENRES, "Genres you turn off are hidden from your browse lists.") {
        if (why.isNotEmpty()) return@SideSheet Unavailable(why, { tv.sheets.close() }) { again++ }
        val it = all ?: return@SideSheet SheetWaiting { tv.sheets.close() }
        ListRow("Show all", { set(it.filter { k -> !k.third }.map { k -> k.first }, true) }, Modifier.focusName("all", begins = true), icon = Icon.CHECK)
        ListRow("Hide all", { set(it.filter { k -> k.third }.map { k -> k.first }, false) }, Modifier.focusName("none"), icon = Icon.CLOSE)
        for ((key, name, on) in it) SwitchRow(name, on, { set(listOf(key), it) }, Modifier.focusName(key))
    }
}
