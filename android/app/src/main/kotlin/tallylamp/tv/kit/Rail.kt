package tallylamp.tv.kit

import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.focus.FocusDirection
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.text.style.LineBreak
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import tallylamp.core.wire.Profile
import tallylamp.tv.look.look

/** One entry of the menu at the side. */
class Place(val id: String, val name: String, val icon: Icon, val onPress: () -> Unit)

/**
 * The menu at the left edge: icons, and their words while it has focus. Over them who is watching, at its foot the lamp with its words. It lies over the page as it opens, so nothing
 * beside it moves.
 */
@Composable
fun Rail(places: List<Place>, at: String, modifier: Modifier = Modifier, person: Profile? = null, onPerson: () -> Unit = {}, lamp: LampState = LampState.UNKNOWN, lampSays: String = "", onLamp: () -> Unit = {}, /** Back, for a page that has more beside the menu than focus. */ onBack: (() -> Unit)? = null, /** OK on the page they are on, the same. */ onHere: (() -> Unit)? = null, /** Something that holds on every page while it does, over the lamp: its sign, its words and what OK does. */ holds: Place? = null) {
    val space = look.space
    val tones = look.tones
    var open by remember { mutableStateOf(false) }
    val memory = LocalFocusMemory.current
    val here = remember { FocusRequester() }
    val focus = LocalFocusManager.current
    // Out of the menu and onto the page it lies beside, where they were on it.
    fun leaves() {
        if (memory?.beside() != true) focus.moveFocus(FocusDirection.Right)
    }
    BackHandler(open) { onBack?.invoke() ?: leaves() }
    val inside = space.gutterX - space.s32 // the margin somebody set
    // With large words or margins the rows are a little lower than a button, so that all of them and the lamp under them stand whole. What says two lines while the menu is open keeps room for both.
    val small = with(LocalDensity.current) { look.type.small.lineHeight.toDp() }
    val two = small + small
    val rows = places.size + if (person != null) 1 else 0
    val under = listOf(holds != null, lampSays.isNotEmpty() || lamp != LampState.UNKNOWN).count { it }
    val row = minOf(space.controlHeight, (LocalConfiguration.current.screenHeightDp.dp - space.gutterY * 2 - space.s4 * (rows + under) - (two + space.s4 * 2) * under) / rows)
    val wide by animateDpAsState((if (open) space.railWide else space.rail) + inside, look.move.calm(), label = "rail")
    val screen = LocalConfiguration.current.screenWidthDp.dp
    Column(
        modifier.fillMaxHeight().width(wide)
            // Open, it dims what lies beside it, the same on every page, with a picture in a corner of it or not.
            .drawBehind { if (open) drawRect(tones.veil, Offset(size.width, 0f), Size(screen.toPx(), size.height)) }
            .clipToBounds().background(if (open) tones.glass1 else tones.glass0).onFocusChanged { open = it.hasFocus }
            // Coming in from the page leads to the page's own entry, and not to what happens to stand at that height. Only Left leads here, or whoever names something in it (FocusMemory.go): when
            // what had focus on the page is gone, Android gives it to whatever stands first, and nobody wants the menu to open for that. The page has something that is for it (FocusArea).
            .focusProperties {
                onEnter = {
                    val meant = requestedFocusDirection == FocusDirection.Left || requestedFocusDirection == FocusDirection.Enter
                    if (!meant || memory != null && !memory.alive && !memory.goes) cancelFocusChange()
                    else if (places.any { it.id == at } || at == "people") here.requestFocus()
                }
            }.focusGroup()
            .padding(start = inside + 6.dp, end = 6.dp, top = space.gutterY, bottom = space.gutterY),
        Arrangement.spacedBy(space.s4),
    ) {
        if (person != null) RailRow(person.name, open, onPerson, "person", at == "people", if (at == "people") here else null, row) { Face(person, 26.dp) }
        for (p in places) RailRow(p.name, open, if (p.id == at) ({ onHere?.invoke() ?: leaves() }) else p.onPress, p.id, p.id == at, if (p.id == at) here else null, row) { ink -> Drawing(p.icon, size = 20.dp, color = ink) }
        Box(Modifier.weight(1f))
        if (holds != null) RailRow(holds.name, open, holds.onPress, holds.id, false, null, row, lines = 2) { ink -> Drawing(holds.icon, size = 18.dp, color = ink) }
        if (lampSays.isNotEmpty() || lamp != LampState.UNKNOWN) RailRow(lampSays.ifEmpty { if (lamp == LampState.FREE) "Nothing is streaming" else "" }, open, onLamp, "lamp", false, null, row, lines = 2) { Lamp(lamp) }
    }
}

@Composable
private fun RailRow(name: String, open: Boolean, onPress: () -> Unit, id: String, here: Boolean, entry: FocusRequester?, high: Dp, lines: Int = 1, mark: @Composable (androidx.compose.ui.graphics.Color) -> Unit) {
    val tones = look.tones
    Pressable(onPress, Modifier.fillMaxWidth().focusName("rail/$id", begins = here).then(if (entry != null) Modifier.focusRequester(entry) else Modifier), ring = false, says = name) { focused ->
        Row(
            // Two lines of words would fill their row to its edges: they have a little air above and below.
            Modifier.fillMaxWidth().heightIn(min = high).background(if (focused) tones.focus else if (here) tones.glass2 else tones.glass0.copy(alpha = 0f), RoundedCornerShape(look.space.control)).padding(vertical = if (lines > 1) look.space.s4 else 0.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            val ink = if (focused) tones.onFocus else if (here) tones.ink1 else tones.ink2
            Box(Modifier.width(44.dp), Alignment.Center) { mark(ink) }
            // A sentence of ours breaks into two lines of about one length, so that no word stands alone. The server's, under the lamp, breaks where it did: a device keeps its name on one line.
            if (open) Words(name, style = if (lines == 1) look.type.label else if (id == "lamp") look.type.small else look.type.small.copy(lineBreak = LineBreak.Heading), color = ink, lines = lines)
        }
    }
}

/** Somebody's initial on their color. */
@Composable
fun Face(person: Profile, size: androidx.compose.ui.unit.Dp, modifier: Modifier = Modifier) {
    val bar = look.tones.bar(person.color)
    Box(modifier.size(size).background(bar.mark, CircleShape), Alignment.Center) {
        val letters = with(LocalDensity.current) { (size * 0.46f).toSp() }
        Words(person.name.take(1).uppercase(), style = look.type.head.copy(fontSize = letters, lineHeight = letters), color = look.tones.plateLightInk)
    }
}
