package tallylamp.tv.kit

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.toggleableState
import androidx.compose.ui.state.ToggleableState
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import tallylamp.tv.look.look

/**
 * How much a button stands out while the ring is elsewhere. The solid light is no part of it: that is what OK presses now, so a button has it while it has the ring and at no other time,
 * also the one that somebody most likely wants.
 */
enum class Weight {
    /** One on a page: what a person most likely wants, and where the ring begins. */
    PRIMARY,
    PLAIN,

    /** Only words, until it has focus. */
    QUIET,

    /** The button that stands with a list of lines. */
    LAST,
}

@Composable
fun Button(
    label: String,
    onPress: () -> Unit,
    modifier: Modifier = Modifier,
    weight: Weight = Weight.PLAIN,
    icon: Icon? = null,
    /** A second line, for what it costs or brings: "Stops the kitchen". */
    note: String = "",
    /** As wide as what it stands in, for answers below each other. */
    wide: Boolean = false,
    onHold: (() -> Unit)? = null,
) {
    val tones = look.tones
    val space = look.space
    Pressable(onPress, modifier, onHold, align = Alignment.Center) { focused ->
        val back = when {
            focused -> tones.focus
            weight != Weight.QUIET -> tones.glass2
            else -> tones.glass0.copy(alpha = 0f)
        }
        val ink = if (focused) tones.onFocus else if (weight == Weight.QUIET) tones.ink2 else tones.ink1
        Row(
            (if (wide) Modifier.fillMaxWidth() else Modifier).background(back, RoundedCornerShape(space.control)).heightOf(note).padding(horizontal = space.s16),
            Arrangement.spacedBy(space.s8), Alignment.CenterVertically,
        ) {
            if (icon != null) Drawing(icon, size = 18.dp, color = ink)
            Column {
                Words(label, style = look.type.button, color = ink)
                if (note.isNotEmpty()) Words(note, style = look.type.small, color = if (focused) ink else tones.ink2)
            }
        }
    }
}

@Composable
private fun Modifier.heightOf(note: String) = if (note.isEmpty()) height(look.space.controlHeight) else padding(vertical = look.space.s8)

/** A round button over the picture or beside a title. Nothing on a TV has a tooltip, so its name stands under it while it has focus. */
@Composable
fun IconButton(icon: Icon, name: String, onPress: () -> Unit, modifier: Modifier = Modifier, named: Boolean = true, onHold: (() -> Unit)? = null) {
    val tones = look.tones
    Column(modifier.widthIn(min = 44.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(look.space.s8)) {
        val state = androidx.compose.runtime.remember { androidx.compose.runtime.mutableStateOf(false) }
        Pressable(onPress, onHold = onHold, radius = 22.dp, says = name, align = Alignment.Center) { focused ->
            state.value = focused
            Box(Modifier.size(44.dp).background(if (focused) tones.focus else tones.glass2, CircleShape), Alignment.Center) {
                Drawing(icon, size = 20.dp, color = if (focused) tones.onFocus else tones.ink1)
            }
        }
        if (named) Words(if (state.value) name else "", Modifier.height(with(LocalDensity.current) { look.type.small.lineHeight.toDp() }), look.type.small, tones.ink2, align = TextAlign.Center)
    }
}

/** On or off, as it stands beside words. It has no focus of its own: the row it is in has, and [inFocus] says so, because on that light an on that is light is not seen. */
@Composable
fun SwitchMark(on: Boolean, modifier: Modifier = Modifier, inFocus: Boolean = false) {
    val tones = look.tones
    val lit = if (inFocus) tones.onFocus else tones.focus
    // The row says it to whoever cannot see it: without this a screen reader reads a switch's name and not whether it is on.
    Box(modifier.semantics { toggleableState = ToggleableState(on) }.size(36.dp, 20.dp).background(if (on) lit else if (inFocus) tones.onFocus.copy(alpha = 0.35f) else tones.glass4, CircleShape).padding(3.dp)) {
        Box(Modifier.fillMaxSize(), if (on) Alignment.CenterEnd else Alignment.CenterStart) {
            Box(Modifier.size(14.dp).background(if (inFocus) tones.focus else if (on) tones.onFocus else tones.ink2, CircleShape))
        }
    }
}
