package tallylamp.tv.kit

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import tallylamp.tv.look.look

/**
 * The drawings of the web app (web/src/lib/ui/icons.ts), on their grid of 24: [line] is drawn with a pen of 1.75, [fill] is filled. A new one is drawn there first, so that a star
 * is the same star everywhere.
 */
enum class Icon(internal val line: String = "", internal val fill: String = "") {
    HOME("M3.6 11.4 12 4l8.4 7.4M6 9.4v10.4h12V9.4M10 19.8v-5.4h4v5.4"),
    GUIDE("M3.6 4.6h16.8v14.8H3.6zM8.8 4.6v14.8M8.8 9.5h11.6M8.8 14.5h11.6M14.8 4.6v4.9M12.6 14.5v4.9"),
    EVENTS("M6 3v18M6 4.6l13.2 4L6 12.6"),
    MOVIES("M3.8 5h16.4v14H3.8zM8 5v14M16 5v14M3.8 9.7H8M3.8 14.3H8M16 9.7h4.2M16 14.3h4.2"),
    SHOWS("M3.6 9.2h16.8v10.4H3.6zM6 6h12M8.6 3h6.8"),
    LIBRARY("M6.6 4h10.8v16L12 15.6 6.6 20z"),
    SEARCH("M10.6 4.4a6.2 6.2 0 1 0 0 12.4 6.2 6.2 0 0 0 0-12.4zM15.1 15.1l5.3 5.3"),
    MICROPHONE("M12 3.6a2.8 2.8 0 0 0-2.8 2.8v5a2.8 2.8 0 0 0 5.6 0v-5A2.8 2.8 0 0 0 12 3.6zM5.8 11.2a6.2 6.2 0 0 0 12.4 0M12 17.4v3M8.8 20.4h6.4"),
    SETTINGS("M12 3l7.8 4.5v9L12 21l-7.8-4.5v-9zM12 8.9a3.1 3.1 0 1 0 0 6.2 3.1 3.1 0 0 0 0-6.2z"),
    HOUSE("M3.6 11.4 12 4l8.4 7.4M6 9.4v10.4h12V9.4"),
    PLAY(fill = "M7 4.4v15.2L19.6 12z"),
    PAUSE(fill = "M6.4 5h3.9v14H6.4zM13.7 5h3.9v14h-3.9z"),
    STOP(fill = "M6 6h12v12H6z"),
    BACK_10("M4.6 12.6a7.4 7.4 0 1 0 2.5-5.5M7.4 3.2v4.2h4.2"),
    AHEAD_30("M19.4 12.6a7.4 7.4 0 1 1-2.5-5.5M16.6 3.2v4.2h-4.2"),
    NEXT("M18 5v14", fill = "M5.6 5v14l9.8-7z"),
    PREV("M6 5v14", fill = "M18.4 5v14L8.6 12z"),
    REWIND(fill = "M11.8 6v12L4 12zM20 6v12l-7.8-6z"),
    RESTART("M4.6 12.6a7.4 7.4 0 1 0 2.5-5.5M7.4 3.2v4.2h4.2", fill = "M10.3 9.4v6.4l5-3.2z"),
    VOLUME("M3.8 9.4v5.2h3.6l4.4 3.9v-13L7.4 9.4zM15 9.2a4 4 0 0 1 0 5.6M17.6 6.6a7.6 7.6 0 0 1 0 10.8"),
    VOLUME_LOW("M3.8 9.4v5.2h3.6l4.4 3.9v-13L7.4 9.4zM15 9.2a4 4 0 0 1 0 5.6"),
    MUTE("M3.8 9.4v5.2h3.6l4.4 3.9v-13L7.4 9.4zM15.4 9.5l5 5M20.4 9.5l-5 5"),
    FULL("M4 9V4.6h5M20 9V4.6h-5M4 15v4.4h5M20 15v4.4h-5"),
    UNFULL("M9 4.2V9H4M15 4.2V9h5M9 19.8V15H4M15 19.8V15h5"),
    PIP("M20.4 10.4V5H3.6v14h6.6", fill = "M12.4 12.6h8.8v6.8h-8.8z"),
    DOCK("M3.6 5h16.8v14H3.6z", fill = "M12.2 12.2h5.8v4.6h-5.8z"),
    TILES("M3.6 5h7.4v6.2H3.6zM13 5h7.4v6.2H13zM3.6 12.8h7.4V19H3.6zM13 12.8h7.4V19H13z"),
    EXPAND("M13.4 4.6h6v6M19.4 4.6l-7 7M10.6 19.4h-6v-6M4.6 19.4l7-7"),
    CAPTIONS("M3.6 5.4h16.8v13.2H3.6zM6.8 14.6h4.6M13.4 14.6h3.8M6.8 11h2.2M11 11h6.2"),
    AUDIO("M4.8 10v4M8.4 7v10M12 4.4v15.2M15.6 8v8M19.2 10.4v3.2"),
    QUALITY("M3.8 8h8.6M17 8h3.2M3.8 16H7M11.6 16h8.6M14.7 5.4v5.2M9.3 13.4v5.2"),
    CHANNELS("M3.8 6h3M10 6h10.2M3.8 12h3M10 12h10.2M3.8 18h3M10 18h10.2"),
    RECORD("M12 3.8a8.2 8.2 0 1 0 0 16.4 8.2 8.2 0 0 0 0-16.4z", fill = "M12 8.2a3.8 3.8 0 1 0 0 7.6 3.8 3.8 0 0 0 0-7.6z"),
    RECORD_PART("M12 3.8a8.2 8.2 0 1 0 0 16.4 8.2 8.2 0 0 0 0-16.4z"),
    CAST("M3.6 8.4V5h16.8v14h-6.2M3.6 12a7 7 0 0 1 7 7M3.6 15.8A3.2 3.2 0 0 1 6.8 19"),
    AIRPLAY("M6.4 16H3.6V5h16.8v11h-2.8M12 13.8l4.6 5.6H7.4z"),
    REEL("M7 5H3.8v14H7M17 5h3.2v14H17", fill = "M9.4 8.6h5.2v6.8H9.4z"),
    SHAPE("M3.6 5h16.8v14H3.6zM7.2 12h9.6M9.8 9.4L7.2 12l2.6 2.6M14.2 9.4l2.6 2.6-2.6 2.6"),
    SPEED("M4.4 17.4a8.4 8.4 0 1 1 15.2 0M12 13.6l3.8-4.8"),
    STAR("M12 3.6l2.55 5.25 5.75.82-4.17 4.05 1 5.73L12 16.72l-5.13 2.73 1-5.73L3.7 9.67l5.75-.82z"),
    STAR_ON("M12 3.6l2.55 5.25 5.75.82-4.17 4.05 1 5.73L12 16.72l-5.13 2.73 1-5.73L3.7 9.67l5.75-.82z", fill = "M12 3.6l2.55 5.25 5.75.82-4.17 4.05 1 5.73L12 16.72l-5.13 2.73 1-5.73L3.7 9.67l5.75-.82z"),
    PLUS("M12 4.8v14.4M4.8 12h14.4"),
    CHECK("M4.4 12.6l5 5L19.6 7"),
    THUMB("M3.8 10.4h3.6v9.2H3.8zM7.4 10.4 11 3.8c2 0 2.8 1.8 2 5h7l-2 10.8H7.4"),
    THUMB_DOWN("M3.8 13.6h3.6V4.4H3.8zM7.4 13.6 11 20.2c2 0 2.8-1.8 2-5h7L18 4.4H7.4"),
    BELL("M6.4 16.6v-5.4a5.6 5.6 0 0 1 11.2 0v5.4l1.6 2H4.8zM9.8 21.2h4.4"),
    BELL_ON("M6.4 16.6v-5.4a5.6 5.6 0 0 1 11.2 0v5.4l1.6 2H4.8zM9.8 21.2h4.4", fill = "M6.4 16.6v-5.4a5.6 5.6 0 0 1 11.2 0v5.4l1.6 2H4.8z"),
    IN_HOUSE("M3.6 11.4 12 4l8.4 7.4M6 9.4v10.4h12V9.4M8.8 13.8l2.4 2.4 4.2-4.6"),
    FETCH("M12 3.8v10.6M7.4 10.2l4.6 4.6 4.6-4.6M4.6 19.4h14.8"),
    LOCK("M5.8 11h12.4v9H5.8zM8.4 11V8a3.6 3.6 0 0 1 7.2 0v3"),
    /** The same with its shackle open. */
    UNLOCK("M5.8 11h12.4v9H5.8zM8.4 11V7a3.6 3.6 0 0 1 7.1-.9"),

    /** A closed eye: what is watched goes into no history. The web app says it in words alone, so this one is drawn here. */
    PRIVATE("M3.6 10.4C6 13.4 8.8 14.9 12 14.9s6-1.5 8.4-4.5M5.6 12.7l-1.8 2.5M9.4 14.6l-.8 2.9M14.6 14.6l.8 2.9M18.4 12.7l1.8 2.5"),
    WARN("M12 4.2l8.8 15.4H3.2zM12 10v4.6M12 16.4v1.6"),
    INFO("M12 3.8a8.2 8.2 0 1 0 0 16.4 8.2 8.2 0 0 0 0-16.4zM12 11v5.4M12 7.4v1.8"),
    HELP("M12 3.8a8.2 8.2 0 1 0 0 16.4 8.2 8.2 0 0 0 0-16.4zM9.4 9.6a2.6 2.6 0 1 1 3.9 2.3c-.8.5-1.3 1-1.3 2M12 15.6v1.7"),
    CLOCK("M12 3.8a8.2 8.2 0 1 0 0 16.4 8.2 8.2 0 0 0 0-16.4zM12 7.4V12l3.2 2"),
    CALENDAR("M4 6h16v14H4zM4 10.6h16M8.4 3.4v4.4M15.6 3.4v4.4"),
    LOOP("M4 11V7.6h13.4M14.4 4.2l3.4 3.4-3.4 3.4M20 13v3.4H6.6M9.6 19.8l-3.4-3.4L9.6 13"),
    CLOSE("M5.8 5.8l12.4 12.4M18.2 5.8L5.8 18.2"),
    BACK("M20 12H4.8M11 5.4L4.4 12l6.6 6.6"),
    LEFT("M14.8 5.4L8.2 12l6.6 6.6"),
    RIGHT("M9.2 5.4l6.6 6.6-6.6 6.6"),
    UP("M5.4 14.8L12 8.2l6.6 6.6"),
    DOWN("M5.4 9.2l6.6 6.6 6.6-6.6"),
    MORE(fill = "M7 12a1.7 1.7 0 1 1-3.4 0A1.7 1.7 0 0 1 7 12zM13.7 12a1.7 1.7 0 1 1-3.4 0 1.7 1.7 0 0 1 3.4 0zM20.4 12a1.7 1.7 0 1 1-3.4 0 1.7 1.7 0 0 1 3.4 0z"),
    FILTER("M4 6.4h16M7 12h10M10 17.6h4"),
    GRIP("M5 9h14M5 15h14"),
    TO_TOP("M5 4.6h14M12 20V9.4M6.6 14.4L12 9l5.4 5.4"),
    DENSITY("M4 5.4h16M4 9.8h16M4 14.2h16M4 18.6h16"),
    SORT("M7.4 5v13.6M3.8 15.2l3.6 3.6 3.6-3.6M13.4 7h7M13.4 12h5M13.4 17h3"),
    EDIT("M4.8 19.2l1-4.2L16.2 4.6l3.2 3.2L9 18.2z"),
    TRASH("M4.8 7h14.4M9.4 7V4h5.2v3M6.8 7l.9 13h8.6l.9-13"),
    REFRESH("M19.4 12a7.4 7.4 0 1 1-2.2-5.3M19.6 3.4v4.4h-4.4"),
    SIGN_OUT("M10 4.6H4.6v14.8H10M9.4 12h11M15.8 7.4l4.6 4.6-4.6 4.6"),
    COPY("M8.6 8.6h10.8v10.8H8.6zM15.4 8.4V4.6H4.6v10.8h3.8"),
    OUTSIDE("M10 5H4.8v14.2H19V14M13.4 4.8h5.8v5.8M19.2 4.8l-8 8"),
    SUN("M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM12 2.6v2.6M12 18.8v2.6M2.6 12h2.6M18.8 12h2.6M5.4 5.4l1.8 1.8M16.8 16.8l1.8 1.8M18.6 5.4l-1.8 1.8M7.2 16.8l-1.8 1.8"),
    MOON("M19.6 14.4A8 8 0 1 1 9.8 4.2a6.4 6.4 0 0 0 9.8 10.2z"),
    KEYBOARD("M2.8 6.4h18.4v11.2H2.8zM6 10h1.6M9.4 10H11M12.8 10h1.6M16.4 10H18M7.6 14h8.8"),
    GLOBE("M12 3.8a8.2 8.2 0 1 0 0 16.4 8.2 8.2 0 0 0 0-16.4zM3.8 12h16.4M12 3.8c4.6 5.2 4.6 11.2 0 16.4M12 3.8c-4.6 5.2-4.6 11.2 0 16.4"),
    PIN("M12 20.6c-4.4-4.6-6.2-7.6-6.2-10.6a6.2 6.2 0 0 1 12.4 0c0 3-1.8 6-6.2 10.6zM12 7.8a2.2 2.2 0 1 0 0 4.4 2.2 2.2 0 0 0 0-4.4z"),
    PERSON("M12 4.4a3.8 3.8 0 1 0 0 7.6 3.8 3.8 0 0 0 0-7.6zM4.8 20c.4-4 3.2-5.6 7.2-5.6s6.8 1.6 7.2 5.6"),
    PEOPLE("M9 5a3.4 3.4 0 1 0 0 6.8A3.4 3.4 0 0 0 9 5zM2.6 19.4c.3-3.6 2.7-5 6.4-5s6.1 1.4 6.4 5M15.6 5.2a3.4 3.4 0 0 1 0 6.4M17.6 14.8c2.4.6 3.6 2 3.8 4.6"),
    TV("M3.4 5h17.2v11.6H3.4zM7.6 20h8.8"),
    DESKTOP("M4.8 5h14.4v10.4H4.8zM2.4 19.2h19.2"),
    TABLET("M5 3.4h14v17.2H5zM10.6 17.6h2.8"),
    PHONE("M7.2 2.8h9.6v18.4H7.2zM10.8 18.2h2.4"),
}

/** The sign of a device by its kind (Screen.kind). */
fun iconOf(kind: String) = when (kind) {
    "tv" -> Icon.TV
    "phone" -> Icon.PHONE
    "tablet" -> Icon.TABLET
    else -> Icon.DESKTOP
}

@Composable
fun Drawing(icon: Icon, modifier: Modifier = Modifier, size: Dp = 20.dp, color: Color = look.tones.ink1) {
    val paths = remember(icon) { listOf(icon.line, icon.fill).map { if (it.isEmpty()) null else PathParser().parsePathString(it).toPath() } }
    Canvas(modifier.size(size)) {
        scale(this.size.width / GRID, pivot = androidx.compose.ui.geometry.Offset.Zero) {
            paths[1]?.let { drawPath(it, color) }
            paths[0]?.let { drawPath(it, color, style = Stroke(PEN, join = StrokeJoin.Round)) }
        }
    }
}

private const val GRID = 24f
private const val PEN = 1.75f
