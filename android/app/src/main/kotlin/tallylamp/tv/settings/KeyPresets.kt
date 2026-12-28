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
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.layout.SubcomposeLayout
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import tallylamp.core.keys.Action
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

@Composable
private fun PresetSheet(tv: Tv, to: KeyPreset, from: KeyMap) {
    val space = look.space
    val changes = to.changes(from)
    // The first line that is shown, and how many lie under the last one, as the list was laid out: a remote has no way into it but from its buttons.
    var first by remember { mutableStateOf(0) }
    val under = remember { IntArray(1) }
    Box(Modifier.fillMaxSize().background(look.tones.veil).padding(vertical = space.s8), Alignment.Center) {
        Column(Modifier.width(860.dp).background(look.tones.glass1, RoundedCornerShape(space.sheet)).padding(space.s24), Arrangement.spacedBy(space.s12)) {
            Words(to.label, style = look.type.title)
            if (to.makesArrowsWait(from)) Words("Up and Down get a long press. A short press then happens as you let go, a moment later than now, and a long press on them no longer runs through the channels.", color = look.tones.ink2, lines = 4)
            // What is left when the title and the buttons have their room: with large text or margins that is fewer lines, and the buttons stay on the screen.
            Changes(changes, first, under, maxOf(72.dp, widest(look.type.small, changes.map { it.place.label }.distinct())), Modifier.weight(1f, fill = false))
            Row(
                Modifier.onPreviewKeyEvent { e ->
                    val by = when (e.key) {
                        Key.DirectionDown -> if (under[0] > 0) 1 else 0
                        Key.DirectionUp -> if (first > 0) -1 else 0
                        else -> return@onPreviewKeyEvent false
                    }
                    if (e.type == KeyEventType.KeyDown) first += by
                    true
                },
                Arrangement.spacedBy(space.s12),
            ) {
                Button("Change buttons", {
                    tv.sheets.close("preset")
                    val had = tv.settings.now
                    tv.settings.change { it.with(to.keys) }
                    val after = tv.settings.now
                    tv.notices.undo(to.done, back = { tv.settings.change { it.undone(had, after) } }, gone = {})
                }, Modifier.focusName("preset/yes", begins = true), Weight.PRIMARY, Icon.CHECK)
                Button("Cancel", { tv.sheets.close("preset") }, Modifier.focusName("preset/no"))
            }
        }
    }
}

/** [all] from [first] on, as many whole lines as there is room for, and under them how to see the rest. [under] is told how many are left below. */
@Composable
private fun Changes(all: List<KeyChange>, first: Int, under: IntArray, places: Dp, modifier: Modifier) = SubcomposeLayout(modifier) { within ->
    val free = Constraints(maxWidth = within.maxWidth)
    val rows = all.drop(first).mapIndexed { i, c -> subcompose(first + i) { Change(c, i == 0 || c.place != all[first + i - 1].place, places) }.first().measure(free) }
    fun more(n: Int) = if (n == 0 && first == 0) null else subcompose("more/$n") {
        Words(if (n > 0) "And $n more. Press Down to see them." else "Press Up to see the ones above.", Modifier.padding(top = look.space.s4), look.type.small, look.tones.ink3)
    }.first().measure(free)
    var n = rows.size
    var tail = more(0)
    fun height() = rows.take(n).sumOf { it.height } + (tail?.height ?: 0)
    while (n > 0 && height() > within.maxHeight) {
        n--
        tail = more(rows.size - n)
    }
    under[0] = rows.size - n
    layout(within.maxWidth, height()) {
        var y = 0
        for (row in rows.take(n)) {
            row.place(0, y)
            y += row.height
        }
        tail?.place(0, y)
    }
}

/** What a press does in words. A long press with nothing of its own is not nothing: it repeats the short one. */
private fun does(action: Action?, press: Press) = action?.label ?: if (press == Press.HOLD) SAME else "Nothing"

internal fun before(c: KeyChange) = "Before: ${does(c.was, c.press).replaceFirstChar { it.lowercase() }}"

/** [first] of its place, which is named once. [places]: how wide the names of the places are. */
@Composable
private fun Change(c: KeyChange, first: Boolean, places: Dp) = Row(Modifier.fillMaxWidth().padding(vertical = 1.dp), Arrangement.spacedBy(look.space.s12)) {
    Words(if (first) c.place.label else "", Modifier.width(places), look.type.small, look.tones.ink3)
    Words(c.key.label + if (c.press == Press.HOLD) ", ${LONG.lowercase()}" else "", Modifier.width(190.dp), look.type.small, lines = 2)
    Words(does(c.becomes, c.press), Modifier.weight(1f), look.type.label, lines = 2)
    Words(before(c), Modifier.width(230.dp), look.type.small, look.tones.ink2, lines = 2)
}
