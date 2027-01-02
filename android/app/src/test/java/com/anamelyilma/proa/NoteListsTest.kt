package com.anamelyilma.proa

import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.input.TextFieldValue
import org.junit.Assert.assertEquals
import org.junit.Test

/** The cases of the desktop's gio-test/note_test.go, so that both devices write notes the same way. */
class NoteListsTest {
    /** | is the cursor; two of them are the ends of a selection. */
    private fun note(s: String): TextFieldValue {
        val a = s.indexOf('|')
        val b = s.lastIndexOf('|')
        return TextFieldValue(s.replace("|", ""), if (a == b) TextRange(a) else TextRange(a, b - 1))
    }
    private fun TextFieldValue.show() = if (selection.collapsed) text.replaceRange(selection.start, selection.start, "|")
    else text.substring(0, selection.min) + "|" + text.substring(selection.min, selection.max) + "|" + text.substring(selection.max)
    private fun type(s: String, keys: String): String = keys.fold(note(s)) { n, k ->
        val (a, b) = n.selection.min to n.selection.max
        typedNote(n, TextFieldValue(n.text.replaceRange(a, b, "$k"), TextRange(a + 1)))
    }.show()
    private fun into(s: String) = shiftLines(note(s), false).show()
    private fun out(s: String) = shiftLines(note(s), true).show()

    @Test
    fun typing() {
        assertEquals("• bread and tea\n• eggs|", type("|", "- bread and tea\neggs"))
        assertEquals("• a|", type("|", "* a"))
        assertEquals("• bread and tea\n• eggs\n|", type("• bread and tea\n• eggs|", "\n\n")) // an empty item ends the list
        assertEquals("1. bread and tea\n2. jam|\n3. eggs\n", type("1. bread and tea|\n2. eggs\n", "\njam"))
        assertEquals("1. a\n2. |\n3. b\n    1. c\n4. d", type("1. a|\n2. b\n    1. c\n3. d", "\n"))
        assertEquals("plain\n|", type("plain|", "\n"))
        assertEquals("ሰላም\n• ዓለም|", type("ሰላም|", "\n- ዓለም"))
        assertEquals("a - b|", type("a |", "- b")) // not in the middle of a line
    }

    @Test
    fun subNotes() {
        assertEquals("food|", into("food|")) // nothing above it
        assertEquals("food\n    |", into("food\n|"))
        assertEquals("food\n    |", into(into("food\n|"))) // only one level below the line above
        assertEquals("food\n    • bread\n    • milk|", type("food\n    |", "- bread\nmilk"))
        assertEquals("food\n    • bread\n• milk|", out("food\n    • bread\n    • milk|"))
        assertEquals("food\n    • bread\n    • milk\n• |", type("food\n    • bread\n    • milk|", "\n\n")) // an empty one goes out
        assertEquals("1. a\n    1.| b\n        1. c\n2. d", into("1. a\n2.| b\n    1. c\n3. d")) // takes its sub-note along
        assertEquals("1. a\n2.| b\n    1. c\n3. d", out("1. a\n    1.| b\n        1. c\n2. d"))
        assertEquals("a\n|    b\n    c|", into("a\n|b\nc|"))
        assertEquals("|a", out("|a"))
    }

    @Test
    fun buttons() {
        assertEquals("1. bread and tea\n2. eggs|\n", makeList(note("|• bread and tea\n• eggs|\n"), true).show())
        assertEquals("bread and tea\neggs|\n", makeList(note("|1. bread and tea\n2. eggs|\n"), true).show())
        assertEquals("a\n• b|", makeList(note("a\nb|"), false).show())
        assertEquals("• |", makeList(note("|"), false).show())
        assertEquals("1. a\n\n2. b|", makeList(note("|a\n\nb|"), true).show())
    }

    @Test
    fun orders() {
        val tasks = listOf(Task("1", "b", startDate = "2027-01-02", priority = LOW, sortOrder = 2), Task("2", "C", priority = HIGH, sortOrder = 1), Task("3", "a", startDate = "2027-01-01", sortOrder = 3))
        assertEquals(listOf("312", "213", "231", "312"), listOf("date", "manual", "priority", "name").map { by -> sortTasks(tasks, by).joinToString("") { it.id } })
    }
}
