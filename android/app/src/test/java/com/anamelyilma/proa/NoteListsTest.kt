package com.anamelyilma.proa

import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.input.TextFieldValue
import org.junit.Assert.assertEquals
import org.junit.Test

class NoteListsTest {
    /** | is the cursor. */
    private fun note(s: String) = TextFieldValue(s.replace("|", ""), TextRange(s.indexOf('|')))
    private fun TextFieldValue.show() = text.substring(0, selection.start) + "|" + text.substring(selection.start)
    private fun enter(s: String) = continueList(note(s), note(s.replace("|", "\n|"))).show()

    @Test
    fun enterGoesOnWithAList() {
        assertEquals("• milk\n• |", enter("• milk|"))
        assertEquals("a\n    9. x\n    10. |\nb", enter("a\n    9. x|\nb"))
        assertEquals("• mi\n• |lk", enter("• mi|lk"))
        assertEquals("plain\n|", enter("plain|"))
        assertEquals("• milk\n|", enter("• milk\n• |"))
    }

    @Test
    fun button() {
        assertEquals("a\n• b|", toggleBullet(note("a\nb|")).show())
        assertEquals("a\nb|", toggleBullet(note("a\n• b|")).show())
        assertEquals("• |", toggleBullet(note("|")).show())
    }

    @Test
    fun orders() {
        val tasks = listOf(Task("1", "b", startDate = "2027-01-02", priority = LOW, sortOrder = 2), Task("2", "C", priority = HIGH, sortOrder = 1), Task("3", "a", startDate = "2027-01-01", sortOrder = 3))
        assertEquals(listOf("312", "213", "231", "312"), listOf("date", "manual", "priority", "name").map { by -> sortTasks(tasks, by).joinToString("") { it.id } })
    }
}
