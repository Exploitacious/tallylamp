package tallylamp.core.guide

import tallylamp.core.settings.All
import tallylamp.core.settings.Settings

/** Something has to say which channel a row of the guide is: with names and numbers hidden, logos are required. */
fun logosRequired(s: Settings): Boolean = !s[All.Guide.names] && !s[All.Guide.numbers]

/** Whether the guide shows logos: chosen, or required. The switch in Settings says the same. */
fun logosShown(s: Settings): Boolean = s[All.Guide.logos] || logosRequired(s)
