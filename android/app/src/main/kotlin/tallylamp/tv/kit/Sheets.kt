package tallylamp.tv.kit

import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.geometry.Rect
import androidx.compose.runtime.setValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.animation.core.Animatable
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.MutableState
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.Stable
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.onPlaced
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import tallylamp.core.words.Say
import tallylamp.core.house.Answer as Served
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.tv.look.look

/** What lies over a page, the last one on top. Back closes it ([SheetHost]); focus goes back to where it was under it. */
@Stable
class Sheets {
    /** [id]: opened twice it is there once. [closed] is told when it goes, whoever closed it. */
    class Sheet(val id: String, val closed: () -> Unit, val content: @Composable () -> Unit) {
        /** Where it lies on the screen, once it has said so ([covers]). */
        var panel by mutableStateOf<Rect?>(null)

        /** What somebody types or chooses in a form here ([draft]): the sheet's and not the window's, so it is there when the window is made anew. */
        internal val drafts = HashMap<String, Draft<*>>()
    }

    private val open = mutableStateListOf<Sheet>()
    val all: List<Sheet> get() = open
    val any get() = open.isNotEmpty()

    /** A form stands here with something in it that was not there when it opened. */
    val typed get() = open.any { s -> s.drafts.values.any { it.value != it.was } }

    fun show(id: String, closed: () -> Unit = {}, content: @Composable () -> Unit) {
        if (open.none { it.id == id }) open += Sheet(id, closed, content)
    }

    fun close(id: String? = open.lastOrNull()?.id): Boolean {
        val it = open.firstOrNull { it.id == id } ?: return false
        open.remove(it)
        it.closed()
        return true
    }

    fun clear() {
        while (open.isNotEmpty()) close()
    }
}

/** Draws them. [focused]: they have the keys, and not something that lies over them again. */
@Composable
fun SheetHost(sheets: Sheets, focused: Boolean = true) {
    val all = sheets.all
    all.forEachIndexed { i, sheet ->
        key(sheet.id) {
            // Sheets are glass, and of two that lie over each other only the upper one can be read: the lower one waits unseen.
            CompositionLocalProvider(LocalPanel provides { sheet.panel = it }, LocalSheet provides sheet) {
                FocusArea(Modifier.fillMaxSize().graphicsLayer { alpha = if (i == all.lastIndex) 1f else 0f }, active = focused && i == all.lastIndex, closed = true) { sheet.content() }
            }
        }
    }
}

/** A value of a form, and what it was when the form was opened. */
class Draft<T>(val was: T) : MutableState<T> by mutableStateOf(was)

private val LocalSheet = staticCompositionLocalOf<Sheets.Sheet?> { null }

/** What a field of a form holds, [name]d within its sheet. It stays for as long as the sheet is open, whatever is read anew underneath it. */
@Composable
@Suppress("UNCHECKED_CAST") // a name is one field of one form
fun <T> draft(name: String, was: () -> T): MutableState<T> {
    val sheet = LocalSheet.current
    return remember(sheet, name) { if (sheet == null) Draft(was()) else sheet.drafts.getOrPut(name) { Draft(was()) } as Draft<T> }
}

/** Where what lies over a page is told to the frame, so that nothing is laid on it in passing. */
val LocalPanel = staticCompositionLocalOf<(Rect?) -> Unit> { {} }

/** This is the part of a sheet that is read and pressed. */
@Composable
fun Modifier.covers(): Modifier {
    val says = LocalPanel.current
    DisposableEffect(Unit) { onDispose { says(null) } }
    return onGloballyPositioned { says(it.boundsInRoot()) }
}

/** What is under the sheets is a page and not the picture: nobody has to see it through them, and words of a page would show between those of a menu. */
val LocalSolid = staticCompositionLocalOf { false }

/**
 * A panel at the right, over the picture or the page: a menu, choices, facts. [foot]: what stays at its foot while the rest scrolls, such as what a form comes to and the button that does it, so that the button is never cut at
 * the edge of the screen. [width]: wider for a form, whose rows have a name and a value each.
 */
@Composable
fun SideSheet(title: String = "", sub: String = "", foot: (@Composable ColumnScope.() -> Unit)? = null, width: Dp = look.space.sheetWidth, content: @Composable ColumnScope.() -> Unit) {
    val space = look.space
    val in_ = remember { Animatable(0f) }
    val move = look.move
    LaunchedEffect(Unit) { in_.animateTo(1f, move.calm()) }
    // Over a page it dims what it lies on and has an edge: both are glass of nearly one shade, and words of the page would run into those of the sheet.
    val solid = LocalSolid.current
    val shape = RoundedCornerShape(topStart = space.sheet, bottomStart = space.sheet)
    val glass = if (solid) look.tones.glass1 else look.tones.over
    Box(Modifier.fillMaxSize().then(if (solid) Modifier.background(look.tones.veil) else Modifier), Alignment.CenterEnd) {
        SeeThroughGlass(glass) { Column(
            Modifier.graphicsLayer {
                alpha = in_.value
                translationX = (1 - in_.value) * 24.dp.toPx()
            }.covers().fillMaxHeight().width(width + space.gutterX - space.s24)
                .background(glass, shape)
                .then(if (solid) Modifier.border(1.dp, look.tones.lineStrong, shape) else Modifier)
                .padding(start = space.s16, end = space.gutterX - space.s12, top = space.gutterY, bottom = space.gutterY - space.ringRoom),
            // The list below keeps room for a ring at both of its ends, and the gaps around it are that much smaller.
            Arrangement.spacedBy(space.s12 - space.ringRoom),
        ) {
            if (title.isNotEmpty()) Column(Modifier.padding(horizontal = space.s12)) {
                Words(title, style = look.type.head, lines = 3)
                if (sub.isNotEmpty()) Words(sub, style = look.type.body, color = look.tones.ink2, lines = 4)
            }
            // A group of its own where there is a foot: an arrow down goes through all of the rows first, also those that are not yet on the screen, and only then to the button.
            val ways = remember { MenuWays() }
            val scroll = rememberScrollState()
            val cut by remember { derivedStateOf { scroll.value > 0 } }
            val line = look.tones.line
            val memory = LocalFocusMemory.current
            CompositionLocalProvider(LocalMenuWays provides ways) {
                // Where a row has gone up under the head, a line says that it lies under it and is not cut off.
                Column(Modifier.then(if (foot == null) Modifier else Modifier.weight(1f).focusGroup()).drawWithContent {
                    drawContent()
                    if (cut) drawRect(line, size = Size(size.width, 1.dp.toPx()))
                }.restsOnLines(scroll) { memory?.placed()?.map { it.second }.orEmpty() + ways.parts.values.filter { it.isAttached }.map { it.positionInRoot().y } }
                    .goesAround(ways).verticalScroll(scroll).padding(vertical = space.ringRoom).fillMaxWidth(), Arrangement.spacedBy(2.dp), content = content)
            }
            if (foot != null) Column(Modifier.fillMaxWidth(), Arrangement.spacedBy(space.s8)) {
                Box(Modifier.fillMaxWidth().height(1.dp).background(look.tones.line)) // what is above it scrolls
                foot()
            }
        } }
    }
}

/** A line between the parts of a menu, with the name of the part. */
@Composable
fun MenuPart(name: String) = Words(name, (LocalMenuWays.current?.let { ways -> Modifier.onPlaced { ways.parts[name] = it } } ?: Modifier).padding(start = look.space.s12, top = look.space.s16, bottom = look.space.s4), look.type.head, look.tones.ink2, lines = 2)

/** One answer to a question. [stops]: it ends what somebody else watches. */
class Answer(val label: String, val note: String = "", val primary: Boolean = false, val icon: Icon? = null, val onPress: () -> Unit)

/** A question in the middle of the screen: one sentence, what it means, and the answers, the first one in focus. */
@Composable
fun QuestionSheet(title: String, body: String = "", answers: List<Answer>, /** What lies below the answers, out of their way. */ after: @Composable ColumnScope.() -> Unit = {}, extra: @Composable ColumnScope.() -> Unit = {}) {
    val space = look.space
    Box(Modifier.fillMaxSize().background(look.tones.veil), Alignment.Center) {
        Column(
            Modifier.covers().widthIn(max = 460.dp).background(look.tones.glass1, RoundedCornerShape(space.sheet)).padding(space.s24),
            Arrangement.spacedBy(space.s16),
        ) {
            Words(title, style = look.type.title, lines = 3)
            if (body.isNotEmpty()) Words(Say.together(body), color = look.tones.ink2, lines = 6)
            extra()
            val few = answers.size <= 2 && answers.all { it.note.isEmpty() }
            val buttons = @Composable {
                answers.forEachIndexed { i, a ->
                    Button(
                        a.label, a.onPress, Modifier.focusName("answer/$i", begins = i == 0),
                        if (a.primary) Weight.PRIMARY else Weight.PLAIN, a.icon, a.note, wide = !few,
                    )
                }
            }
            if (few) Row(horizontalArrangement = Arrangement.spacedBy(space.s12)) { buttons() } else Column(verticalArrangement = Arrangement.spacedBy(space.s12)) { buttons() }
            after()
        }
    }
}

/** What a sheet asked the server for: null while it is on its way. [again] asks anew, for the button under the words of a failure. */
class Reply<T>(val answer: Served<T>?, val again: () -> Unit)

/**
 * Asks for what a sheet shows, and again when [keys] change or somebody presses "Try again". What was here once stays through a later failure. [left]: whoever was asked for a PIN on the way thought
 * better of it, and then there is nothing for the sheet to be about.
 */
@Composable
fun <T> asksFor(vararg keys: Any?, left: () -> Unit = {}, ask: suspend () -> Served<T>): Reply<T> {
    var turn by remember { mutableIntStateOf(0) }
    var answer by remember { mutableStateOf<Served<T>?>(null) }
    LaunchedEffect(*keys, turn) {
        val a = ask()
        if ((a as? Failed)?.code == Failed.LEFT) left() else if (a is Good || answer !is Good) answer = a
    }
    return Reply(answer) {
        answer = null
        turn++
    }
}

/** What a sheet says that has nothing to choose, with a way out under the ring: a sheet without a place for the ring looks as if the remote had died. */
@Composable
fun NothingHere(say: String, close: () -> Unit) {
    Words(say, Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 4)
    ListRow("Close", close, Modifier.focusName("close", begins = true))
}

/** A sheet whose content is still on its way. A remote whose keys lead nowhere looks dead, so a way out is under the ring until then. */
@Composable
fun SheetWaiting(say: String = "Still looking", close: () -> Unit) {
    Waiting(say)
    ListRow("Close", close, Modifier.focusName("${WAITING}close"))
}

/** What the names of such rows begin with: when the content comes, the ring goes to where the sheet begins ([FocusMemory]). */
internal const val WAITING = "waiting/"
