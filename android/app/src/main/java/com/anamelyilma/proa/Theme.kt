package com.anamelyilma.proa

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.graphics.vector.addPathNodes
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.unit.dp

/** All colors of the app. Calm ones: no pure white, no red, and text at 4.5:1 or more (see ThemeTest). */
class Palette(
    val dark: Boolean,
    val bg: Color,
    val surface: Color,
    val raised: Color,
    val line: Color,
    val text: Color,
    val muted: Color,
    val accent: Color,
    val onAccent: Color,
    val late: Color,
    val lists: List<Color>,
) {
    val blue get() = lists[0]
    val purple get() = lists[2]
    val ochre get() = lists[3]

    /** The desktop keeps no list colors, so a list's place in the order picks one. */
    fun list(list: TaskList?): Color = if (list == null) muted else lists[list.sortOrder.mod(lists.size)]
}

val LightPalette = Palette(
    dark = false,
    bg = Color(0xFFE6E9ED), surface = Color(0xFFF4F6F8), raised = Color(0xFFFAFBFC), line = Color(0xFFD5DAE1),
    text = Color(0xFF1B2027), muted = Color(0xFF535B69), accent = Color(0xFF2B6A52), onAccent = Color(0xFFF4F8F6),
    late = Color(0xFF8A5712),
    lists = listOf(0xFF3A60A6, 0xFF256C76, 0xFF67509F, 0xFF8A5712, 0xFF8C4674, 0xFF56682A, 0xFF4B5E78).map { Color(it) },
)

val DarkPalette = Palette(
    dark = true,
    bg = Color(0xFF11151B), surface = Color(0xFF1B2129), raised = Color(0xFF252C36), line = Color(0xFF313945),
    text = Color(0xFFD8DDE5), muted = Color(0xFF9CA5B4), accent = Color(0xFF6BA88D), onAccent = Color(0xFF0B1611),
    late = Color(0xFFCDA265),
    lists = listOf(0xFF8CA8DB, 0xFF72B2BB, 0xFFAF9CD8, 0xFFCDA265, 0xFFCC93B8, 0xFFA5B672, 0xFF9FB0C8).map { Color(it) },
)

private val LocalPalette = staticCompositionLocalOf { LightPalette }
val pal: Palette @Composable get() = LocalPalette.current

@Composable
fun isDark() = when (Prefs.theme) { "light" -> false; "dark" -> true; else -> isSystemInDarkTheme() }

@Composable
fun ProATheme(content: @Composable () -> Unit) {
    val p = if (isDark()) DarkPalette else LightPalette
    val scheme = (if (p.dark) darkColorScheme() else lightColorScheme()).copy(
        primary = p.accent, onPrimary = p.onAccent, primaryContainer = p.accent, onPrimaryContainer = p.onAccent,
        secondary = p.accent, tertiary = p.accent, tertiaryContainer = p.accent, onTertiaryContainer = p.onAccent,
        background = p.bg, onBackground = p.text, surface = p.surface, onSurface = p.text, onSurfaceVariant = p.muted,
        surfaceContainer = p.raised, surfaceContainerHigh = p.raised, surfaceContainerHighest = p.line,
        outline = p.muted, outlineVariant = p.line,
    )
    CompositionLocalProvider(LocalPalette provides p) { MaterialTheme(scheme) { CompositionLocalProvider(LocalTextStyle provides TextStyle.Default, content = content) } }
}

/** Line icons on a 24 by 24 grid, after Lucide (ISC license). */
object Icons {
    private fun icon(name: String, vararg paths: String) = lazy(LazyThreadSafetyMode.NONE) {
        ImageVector.Builder(name, 24.dp, 24.dp, 24f, 24f).apply {
            for (p in paths) addPath(
                addPathNodes(p), stroke = SolidColor(Color.Black), strokeLineWidth = 1.8f,
                strokeLineCap = StrokeCap.Round, strokeLineJoin = StrokeJoin.Round,
            )
        }.build()
    }

    private fun circle(x: Int, y: Int, r: Int) = "M$x ${y - r}a$r $r 0 1 0 0 ${2 * r}a$r $r 0 1 0 0 ${-2 * r}z"

    val Home by icon("home", "M15 21v-8a1 1 0 0 0-1-1h-4a1 1 0 0 0-1 1v8", "M3 10a2 2 0 0 1 .709-1.528l7-5.999a2 2 0 0 1 2.582 0l7 5.999A2 2 0 0 1 21 10v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z")
    val Calendar by icon("calendar", "M8 2v4M16 2v4M3 10h18", "M5 4h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2z")
    val Bell by icon("bell", "M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9", "M10.3 21a1.94 1.94 0 0 0 3.4 0")
    val Search by icon("search", circle(11, 11, 8), "M21 21l-4.3-4.3")
    val Settings by icon("settings", "M4 6h10M18 6h2M4 12h4M12 12h8M4 18h10M18 18h2", circle(16, 6, 2), circle(10, 12, 2), circle(16, 18, 2))
    val Plus by icon("plus", "M5 12h14M12 5v14")
    val Check by icon("check", "M20 6L9 17l-5-5")
    val Down by icon("down", "M6 9l6 6 6-6")
    val Up by icon("up", "M18 15l-6-6-6 6")
    val Left by icon("left", "M15 18l-6-6 6-6")
    val Right by icon("right", "M9 18l6-6-6-6")
    val Back by icon("back", "M12 19l-7-7 7-7M19 12H5")
    val Trash by icon("trash", "M3 6h18M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2")
    val Flag by icon("flag", "M4 15s1-1 4-1 5 2 8 2 4-1 4-1V3s-1 1-4 1-5-2-8-2-4 1-4 1zM4 22v-7")
    val List by icon("list", "M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01")
    val Numbers by icon("numbers", "M10 6h11M10 12h11M10 18h11M4 6h1v4M4 10h2", "M6 18H4c0-1 2-2 2-3s-1-1.5-2-1")
    val In by icon("in", "M3 8l4 4-4 4M21 12H11M21 6H11M21 18H11")
    val Out by icon("out", "M7 8l-4 4 4 4M21 12H11M21 6H11M21 18H11")
    val Note by icon("note", "M15 3H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V9zM15 3v6h6M7 13h8M7 17h5")
    val Repeat by icon("repeat", "M17 2l4 4-4 4M3 11v-1a4 4 0 0 1 4-4h14M7 22l-4-4 4-4M21 13v1a4 4 0 0 1-4 4H3")
    val Close by icon("close", "M18 6L6 18M6 6l12 12")
    val Send by icon("send", "M5 12l7-7 7 7M12 19V5")
    val Undo by icon("undo", "M9 14L4 9l5-5M4 9h10a6 6 0 0 1 0 12h-3")
}
