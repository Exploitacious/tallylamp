package tallylamp.tv.settings

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import tallylamp.core.keys.KeyChange
import tallylamp.core.settings.Holds
import tallylamp.core.keys.KeyMap
import tallylamp.core.keys.KeyPreset
import tallylamp.core.keys.Press
import tallylamp.tv.box.Tv
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.Weight
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.kit.widest
import tallylamp.tv.look.look

/** All keys at once, one press for each way to have them. What would change is shown first, and nothing has changed before somebody says yes to it. */
internal fun presets(tv: Tv, map: KeyMap): List<Line> {
    val now = KeyPreset.of(map)
    return KeyPreset.entries.map { p ->
        Line.Does(
            "keys/${p.id}", p.label, end = if (p == now) "In use" else "", about = p.about + if (p == now) " These are in use." else " Press OK to see what changes first.",
            onPress = { if (p == now) tv.notices.say("Already in use") else tv.sheets.show("preset") { PresetSheet(tv, p, map) } }, holds = Holds.TV,
        )
    }
}

/** So many lines are read at a glance, and are on the screen without scrolling. Whoever has changed more than that knows what they did. */
private const val SHOWN = 12

@Composable
private fun PresetSheet(tv: Tv, to: KeyPreset, from: KeyMap) {
    val space = look.space
    val changes = to.changes(from)
    Box(Modifier.fillMaxSize().background(look.tones.veil), Alignment.Center) {
        Column(Modifier.width(780.dp).background(look.tones.glass1, RoundedCornerShape(space.sheet)).padding(space.s24), Arrangement.spacedBy(space.s12)) {
            Words(to.label, style = look.type.title)
            if (to.makesArrowsWait(from)) Words("Up and Down get a long press. A short press then happens as you let go, a moment later than now, and a long press on them no longer runs through the channels.", color = look.tones.ink2, lines = 4)
            Column {
                val places = maxOf(72.dp, widest(look.type.small, changes.map { it.place.label }.distinct()))
                changes.take(SHOWN).forEachIndexed { i, c -> Change(c, c.place != changes.getOrNull(i - 1)?.place, places) }
                if (changes.size > SHOWN) Words("And ${changes.size - SHOWN} more", Modifier.padding(top = space.s4), look.type.small, look.tones.ink3)
            }
            Row(horizontalArrangement = Arrangement.spacedBy(space.s12)) {
                Button("Change buttons", {
                    tv.sheets.close("preset")
                    val had = tv.settings.now
                    tv.settings.change { it.with(to.keys) }
                    val after = tv.settings.now
                    tv.notices.undo("${to.label}.", back = { tv.settings.change { it.undone(had, after) } }, gone = {})
                }, Modifier.focusName("preset/yes", begins = true), Weight.PRIMARY, Icon.CHECK)
                Button("Cancel", { tv.sheets.close("preset") }, Modifier.focusName("preset/no"))
            }
        }
    }
}

/** [first] of its place, which is named once. [places]: how wide the names of the places are. */
@Composable
private fun Change(c: KeyChange, first: Boolean, places: Dp) = Row(Modifier.fillMaxWidth().padding(vertical = 2.dp), Arrangement.spacedBy(look.space.s12)) {
    Words(if (first) c.place.label else "", Modifier.width(places), look.type.small, look.tones.ink3)
    Words(c.key.label + if (c.press == Press.HOLD) ", ${LONG.lowercase()}" else "", Modifier.width(150.dp), look.type.small, lines = 2)
    Words(c.becomes?.label ?: if (c.press == Press.HOLD) SAME else "Nothing", Modifier.weight(1f), look.type.label, lines = 2)
    Words("Before: ${(c.was?.label ?: "nothing").replaceFirstChar { it.lowercase() }}", Modifier.width(190.dp), look.type.small, look.tones.ink2, lines = 2)
}
