package tallylamp.tv.guide

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import tallylamp.core.keys.Action
import tallylamp.core.keys.Place
import tallylamp.core.pages.Page
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.SmallPicture
import tallylamp.tv.frame.TakesKeys
import tallylamp.tv.kit.Words
import tallylamp.tv.look.look

/**
 * The guide: at the left what the program in focus is about, at the right the picture that goes on, and under both the grid. The grid, the groups and their menus come in this package, over
 * tallylamp.core.guide; here are the frame of the page and its two ways out, the picture (OK) and Back.
 */
@Composable
fun GuidePage() {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val s by hub.tuner.state.collectAsState()
    TakesKeys(Place.GUIDE) { run ->
        if (run.action == Action.SELECT) tv.open(Page.Watching)
        run.action == Action.SELECT
    }
    val space = look.space
    Column(Modifier.fillMaxSize().padding(horizontal = space.gutterX, vertical = space.gutterY)) {
        Row(Modifier.fillMaxWidth(), Arrangement.SpaceBetween) {
            Column(Modifier.weight(1f).padding(end = space.s24), Arrangement.spacedBy(space.s8)) {
                Words("Guide", style = look.type.title)
                Words(s.program?.t ?: s.card?.title ?: "Nothing is on", color = look.tones.ink2, lines = 2)
            }
            SmallPicture(Modifier.size(space.pictureWidth, space.pictureHeight))
        }
    }
}
