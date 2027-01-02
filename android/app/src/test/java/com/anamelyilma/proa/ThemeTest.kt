package com.anamelyilma.proa

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import org.junit.Assert.assertTrue
import org.junit.Test

class ThemeTest {
    private fun contrast(a: Color, b: Color): Float {
        val (x, y) = listOf(a.luminance(), b.luminance()).sortedDescending()
        return (x + .05f) / (y + .05f)
    }

    @Test
    fun textIsReadable() {
        for (p in listOf(LightPalette, DarkPalette)) {
            for (ground in listOf(p.bg, p.surface, p.raised)) for (ink in listOf(p.text, p.muted, p.accent, p.late) + p.lists)
                assertTrue("dark=${p.dark} $ink on $ground: ${contrast(ink, ground)}", contrast(ink, ground) >= 4.5f)
            assertTrue(contrast(p.onAccent, p.accent) >= 4.5f)
            assertTrue(contrast(p.onAccent, p.late) >= 4.5f)
            assertTrue(contrast(p.text, p.line) >= 4.5f)
        }
    }
}
