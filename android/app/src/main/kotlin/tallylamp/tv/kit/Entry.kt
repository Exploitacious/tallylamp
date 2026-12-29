package tallylamp.tv.kit

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.input.TextFieldLineLimits
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.flow.drop
import tallylamp.tv.box.tv
import tallylamp.tv.look.look

/**
 * A line to type into with the box's own keyboard, which also listens when somebody speaks to it. It is a button until it is pressed: whoever only passes it on the way down is not shown a keyboard.
 */
@Composable
fun Entry(
    text: String,
    onChange: (String) -> Unit,
    onDone: (String) -> Unit,
    modifier: Modifier = Modifier,
    hint: String = "",
    icon: Icon? = null,
    /** An address: no capital letters, no guessing at words. */
    address: Boolean = false,
    /** The keyboard is there at once, for a sheet that is about this line alone. */
    opens: Boolean = false,
    /** Before what was typed, where the line stands among others and a word alone would not say what it is. */
    label: String = "",
) {
    val tones = look.tones
    val space = look.space
    var typing by remember { mutableStateOf(opens) }
    var left by remember { mutableStateOf(false) } // for something beside it, which has the focus then and keeps it
    val box = remember { FocusRequester() }
    val button = remember { FocusRequester() }
    val value = remember(typing) { TextFieldState(text) } // begins behind what is there
    val had = remember(typing) { booleanArrayOf(false) } // the focus, since it was opened
    val shape = RoundedCornerShape(space.control)
    val frame = Modifier.fillMaxWidth().height(space.menuRow)

    @Composable
    fun Inside(content: @Composable () -> Unit) = Row(Modifier.padding(horizontal = space.s12), Arrangement.spacedBy(space.s8), Alignment.CenterVertically) {
        if (icon != null) Drawing(icon, size = 18.dp, color = tones.ink2)
        content()
    }
    Box(modifier) {
        if (!typing) {
            val shows = if (text.isEmpty()) hint else label + text
            // What is in the line is said too, and not only what a press does: somebody who cannot see it has to hear what will be saved. A label says what the line is, and the hint need not.
            val says = if (text.isEmpty() || label.isNotEmpty()) shows else listOf(text, hint).filter { it.isNotEmpty() }.joinToString(", ")
            Pressable({ typing = true }, frame.focusRequester(button).background(tones.glass2, shape), says = says, align = Alignment.CenterStart) {
                Inside { Words(shows, color = if (text.isEmpty()) tones.ink3 else tones.ink1) }
            }
        } else {
            fun end(done: Boolean) {
                typing = false
                if (done) onDone(value.text.toString())
            }
            Box(frame.background(tones.glass3, shape).ring(true, space.control), Alignment.CenterStart) {
                Inside {
                    BasicTextField(
                        value, Modifier.fillMaxWidth().focusRequester(box).onFocusChanged {
                            if (it.isFocused) left = false else if (!left && had[0]) {
                                left = true
                                typing = false
                            }
                            had[0] = it.isFocused
                        }.semantics { contentDescription = hint }.onPreviewKeyEvent {
                            // Back has put the keyboard away already when it comes here: then they are done with typing, not with the page.
                            if (it.key == Key.Back) { if (it.type == KeyEventType.KeyUp) end(false); true } else false
                        },
                        lineLimits = TextFieldLineLimits.SingleLine, textStyle = look.type.body.copy(color = tones.ink1), cursorBrush = SolidColor(tones.focus),
                        keyboardOptions = KeyboardOptions(autoCorrectEnabled = !address, keyboardType = if (address) KeyboardType.Uri else KeyboardType.Text, imeAction = ImeAction.Done),
                        onKeyboardAction = { end(true) },
                    )
                }
            }
            LaunchedEffect(Unit) {
                box.requestFocus()
                snapshotFlow { value.text.toString() }.drop(1).collect(onChange)
            }
        }
    }
    var was by remember { mutableStateOf(false) }
    LaunchedEffect(typing) {
        if (was && !typing && !left) button.requestFocus()
        was = typing
    }
}

/**
 * Four to eight digits, by a pad for the arrows or by the digits of a remote that has them. What was typed is not shown, only how much. [wrong] says that the last one was not it.
 */
@Composable
fun PinPad(title: String, onPin: (String) -> Unit, wrong: String = "", busy: Boolean = false, /** What a PIN does here. */ sub: String = "", /** Another number empties the pad, also when [wrong] says the same twice. */ tries: Int = 0) {
    var pin by remember(title, tries) { mutableStateOf("") }
    val keys = LocalContext.current.tv.keys
    DisposableEffect(keys) {
        keys.secrets++ // the panel that shows what the remote sends stands beside this one
        onDispose { keys.secrets-- }
    }
    val space = look.space
    val memory = LocalFocusMemory.current
    fun digit(d: Char) {
        if (busy || pin.length >= 8) return
        pin += d
    }
    // Whoever has digits on the remote has only OK left to press. Fast fingers are done before the pad has found its own beginning, so it is said for some frames.
    var typed by remember(title, tries) { mutableStateOf(false) }
    // A new refusal empties the pad. A sentence that goes away takes nothing with it: the server may be heard again while somebody types.
    LaunchedEffect(wrong) {
        if (wrong.isEmpty()) return@LaunchedEffect
        pin = ""
        typed = false
    }
    LaunchedEffect(typed && pin.length >= 4) {
        if (typed && pin.length >= 4) repeat(8) {
            memory?.go("pin/>")
            withFrameNanos { }
        }
    }
    // Whoever goes by the arrows stands on the tick when the house has said no, and an empty pad does nothing there.
    LaunchedEffect(wrong, tries) { if (wrong.isNotEmpty()) memory?.go("pin/1") }
    val enough = pin.length >= 4
    Column(
        Modifier.covers().onPreviewKeyEvent { e ->
            val code = e.nativeKeyEvent.keyCode
            val d = when (code) {
                in 7..16 -> '0' + (code - 7) // KEYCODE_0 to KEYCODE_9
                in 144..153 -> '0' + (code - 144) // and those of a number pad
                else -> return@onPreviewKeyEvent false
            }
            if (e.type == KeyEventType.KeyDown && e.nativeKeyEvent.repeatCount == 0) {
                digit(d)
                typed = true
            }
            true
        },
        Arrangement.spacedBy(space.s16), Alignment.CenterHorizontally,
    ) {
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            Words(title, Modifier.widthIn(max = 420.dp), look.type.head, lines = 2, align = androidx.compose.ui.text.style.TextAlign.Center)
            if (sub.isNotEmpty()) Words(sub, Modifier.padding(top = space.s4), look.type.small, look.tones.ink2)
        }
        Row(Modifier.height(16.dp).semantics { contentDescription = "${pin.length} digits" }, Arrangement.spacedBy(space.s12), Alignment.CenterVertically) {
            for (i in 0 until maxOf(4, pin.length)) Box(Modifier.size(12.dp).background(if (i < pin.length) look.tones.focus else look.tones.glass3, CircleShape))
        }
        // A PIN may have eight digits, so nothing happens by itself after four of them: that has to be said, or somebody waits.
        if (enough) Words("Done typing? Press the check mark.", style = look.type.small, color = look.tones.ink2, lines = 2) else Words(wrong, style = look.type.small, color = look.tones.warn, lines = 2)
        Column(verticalArrangement = Arrangement.spacedBy(space.s8)) {
            for (line in listOf("123", "456", "789", "<0>")) Row(horizontalArrangement = Arrangement.spacedBy(space.s8)) {
                for (c in line) {
                    val name = when (c) { '<' -> "Delete last digit"; '>' -> "Done"; else -> "$c" }
                    Pressable(
                        { when (c) { '<' -> pin = pin.dropLast(1); '>' -> if (pin.length >= 4 && !busy) onPin(pin); else -> digit(c) } },
                        Modifier.size(64.dp, 40.dp).focusName("pin/$c", begins = c == '1'), says = name, align = Alignment.Center,
                    ) { focused ->
                        val ink = if (focused) look.tones.onFocus else if (c == '>' && !enough) look.tones.ink3 else look.tones.ink1
                        Box(Modifier.size(64.dp, 40.dp).background(if (focused) look.tones.focus else look.tones.glass2, RoundedCornerShape(space.control)), Alignment.Center) {
                            when (c) {
                                '<' -> Drawing(Icon.BACK, size = 18.dp, color = ink)
                                '>' -> Drawing(Icon.CHECK, size = 18.dp, color = ink)
                                else -> Words("$c", style = look.type.head, color = ink)
                            }
                        }
                    }
                }
            }
        }
    }
}
