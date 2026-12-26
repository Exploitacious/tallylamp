package tallylamp.tv.watch

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import tallylamp.core.keys.Action
import tallylamp.tv.frame.Layer
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.TakesKeys
import tallylamp.tv.kit.FocusArea
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.Plate
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** At what the channel list opens over the picture. [beside]: the picture is made smaller, so that nothing of it is covered. */
data class ListAt(val what: What = What.CHANNELS, val beside: Boolean = false) {
    enum class What { CHANNELS, GROUPS, PROGRAMS }

    companion object {
        fun of(action: Action) = when (action) {
            Action.CHANNELS_BESIDE -> ListAt(beside = true)
            Action.GROUPS_OVER -> ListAt(What.GROUPS)
            Action.GROUPS_BESIDE -> ListAt(What.GROUPS, beside = true)
            Action.SCHEDULE_OVER -> ListAt(What.PROGRAMS)
            Action.SCHEDULE_BESIDE -> ListAt(What.PROGRAMS, beside = true)
            else -> ListAt()
        }
    }
}

/**
 * The hook for the channel list over the picture: the page of the full picture opens it here with what a key asked for, and it closes itself with [close]. It has the keys while it is there
 * (a [TakesKeys] of its own on [Layer.OVER]).
 *
 * ponytail: this is a plain list of the channels the arrows go through, without groups, programs or a smaller picture. The guide's own list takes its place by being called here.
 */
@Composable
fun ChannelsOver(at: ListAt, close: () -> Unit) {
    val hub = LocalHub.current
    val lineup by hub.lineup.collectAsState()
    val s by hub.tuner.state.collectAsState()
    val space = look.space
    TakesKeys(null, Layer.OVER) { false }
    BackHandler(onBack = close)
    val cards = remember(lineup) { lineup?.let { l -> generateSequence(l.first()) { l.beside(it.key, 1) }.take(l.size).toList() }.orEmpty() }
    val here = cards.indexOfFirst { it.key == s.card?.key }.coerceAtLeast(0)
    FocusArea(closed = true) {
        Column(Modifier.fillMaxHeight().width(360.dp + space.gutterX - space.s32).background(look.tones.over).padding(start = space.gutterX - space.s12, end = space.s12, top = space.gutterY), Arrangement.spacedBy(space.s12)) {
            Words("Channels", Modifier.padding(start = space.s12), look.type.head)
            LazyColumn(state = rememberLazyListState((here - 3).coerceAtLeast(0))) {
                items(cards, key = { it.key }) { c ->
                    ListRow(
                        c.title, {
                            hub.tuner.play(c)
                            close()
                        },
                        Modifier.focusName("channel/${c.key}", begins = c.key == cards.getOrNull(here)?.key), sub = c.on?.title.orEmpty(), chosen = c.key == s.card?.key,
                        before = { Plate(c.title, c.logo, c.plate, c.hue, 48.dp) },
                    )
                }
            }
        }
    }
}
