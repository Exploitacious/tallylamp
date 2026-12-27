package tallylamp.tv.frame

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.wire.AppOffer
import tallylamp.tv.BuildConfig
import tallylamp.tv.box.Tv
import tallylamp.tv.box.Updates
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Passed
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.Words
import tallylamp.tv.look.look

private const val UPDATE = "update"

/** A newer app is there. It is asked once for each version, and never over a picture that somebody watches: then it waits until they go to a page. */
internal fun offersUpdate(tv: Tv, s: Updates.State) {
    when (s) {
        is Updates.State.Offered -> if (tv.pages.top != Page.Watching && tv.settings.now[All.ThisTv.updates] && tv.known.update < s.app.versionCode) {
            tv.sheets.show(UPDATE, closed = { tv.knows(tv.known.copy(update = s.app.versionCode)) }) { UpdateSheet() }
        }
        Updates.State.None -> tv.sheets.close(UPDATE)
        else -> Unit // the sheet says how far it is
    }
}

/** What the update is doing, and what somebody can do about it. Also opened from the settings. */
@Composable
fun UpdateSheet() {
    val tv = LocalTv.current
    val s by tv.updates.state.collectAsState()
    UpdateQuestion(s, tv.updates, later = { tv.sheets.close(UPDATE) })
}

/** Nothing goes on before this is done: the house does not understand this app any more. */
@Composable
internal fun MustUpdate(s: Updates.State) {
    val tv = LocalTv.current
    if (s == Updates.State.None) {
        QuestionSheet(
            "This app is too old for the house",
            "It is version ${BuildConfig.VERSION_NAME}, and the house has no newer one to give. Put one into its app folder, or install one here by hand.",
            listOf(Answer("Look again", primary = true) { tv.hub.value?.greet() }, Answer("Leave") { tv.leave() }),
        )
    } else UpdateQuestion(s, tv.updates, later = null)
}

/** [later]: null when there is no later. */
@Composable
private fun UpdateQuestion(s: Updates.State, updates: Updates, later: (() -> Unit)?) {
    fun size(app: AppOffer) = "${maxOf(1, app.size / 1_000_000)} MB"
    fun answers(vararg a: Answer) = listOfNotNull(*a, later?.let { Answer("Later", onPress = it) })
    when (s) {
        Updates.State.None -> QuestionSheet("This is the newest version", "Version ${BuildConfig.VERSION_NAME}.", listOf(Answer("OK") { later?.invoke() }))
        is Updates.State.Offered -> QuestionSheet(
            if (s.must) "This app has to be updated first" else "There is a new version of Tallylamp",
            "Version ${s.app.versionName}, ${size(s.app)}, from your house. This TV asks once before it puts it in, and what you chose stays.",
            answers(Answer("Update", primary = true, onPress = updates::start)),
        )
        is Updates.State.Fetching -> QuestionSheet("Fetching version ${s.app.versionName}", answers = answers()) {
            Passed(s.far, look.tones.ink1, Modifier.fillMaxWidth(), 4.dp)
        }
        is Updates.State.NotAllowed -> QuestionSheet(
            "This TV has to allow it first",
            // Android 11 ends an app at the moment it is allowed this. The offer is there again after the start.
            "Turn Tallylamp on in the list of apps that may install others. The TV may close the app when you do: open it again after that.",
            answers(Answer("Open that list", primary = true) { updates.allow() }, Answer("I did", onPress = updates::start)),
        )
        is Updates.State.Installing -> QuestionSheet("Ready to install", "This TV asks whether to put it in: go to Install there and press OK. Tallylamp starts anew after that. If it doesn't by itself, open it again.", answers(Answer("Ask again", onPress = updates::start)))
        is Updates.State.Failed -> QuestionSheet("The update did not work", s.say, answers(Answer("Try again", primary = true, onPress = updates::start)))
    }
}

/** What the remote sends and what becomes of it, for a key that does nothing or the wrong thing (Settings, About). */
@Composable
internal fun KeyPanel(keys: List<Heard>, modifier: Modifier = Modifier) = Box(modifier.fillMaxSize(), Alignment.TopStart) {
    Column(Modifier.widthIn(min = 260.dp).background(look.tones.over, RoundedCornerShape(look.space.control)).padding(look.space.s12), Arrangement.spacedBy(2.dp)) {
        Words("Press a key", style = look.type.small, color = look.tones.ink3)
        for (k in keys.takeLast(8)) Words(if (k.secret) "A digit of a PIN: ${k.became}" else "${k.key.label}${if (k.repeat > 0) " (${k.repeat})" else ""}, ${k.name.removePrefix("KEYCODE_")} ${k.code}: ${k.became}", style = look.type.small)
    }
}
