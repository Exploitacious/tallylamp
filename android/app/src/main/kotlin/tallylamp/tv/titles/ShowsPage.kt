package tallylamp.tv.titles

import androidx.compose.runtime.Composable
import tallylamp.core.browse.Kind
import tallylamp.tv.cards.Browsing

/** Shows: the same as movies. */
@Composable
fun ShowsPage() = Browsing { Landing(Kind.SHOWS) }
