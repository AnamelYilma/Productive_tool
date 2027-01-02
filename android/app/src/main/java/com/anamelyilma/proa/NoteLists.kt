package com.anamelyilma.proa

import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.input.TextFieldValue

// Lists in notes, written like on the desktop: "• " or "1. ", with four spaces for each level.

private val mark = Regex("""^( *)(?:(• )|(\d+)\. )?(.*)$""")

/** What typing made of a note. Enter goes on with a list; on an empty item it ends the list. */
fun continueList(before: TextFieldValue, after: TextFieldValue): TextFieldValue {
    val at = after.selection.start
    val typedEnter = after.selection.collapsed && at > 0 && after.text.length == before.text.length + 1 && before.selection.collapsed &&
        before.selection.start == at - 1 && after.text[at - 1] == '\n'
    if (!typedEnter) return after
    val start = after.text.lastIndexOf('\n', at - 2) + 1
    val (spaces, bullet, number, rest) = mark.find(after.text.substring(start, at - 1))!!.destructured
    if (bullet.isEmpty() && number.isEmpty()) return after
    if (rest.isBlank()) return TextFieldValue(after.text.removeRange(start, at), TextRange(start))
    val next = spaces + bullet.ifEmpty { "${number.toLong() + 1}. " }
    return TextFieldValue(after.text.substring(0, at) + next + after.text.substring(at), TextRange(at + next.length))
}

/** Makes the line of the cursor a list item, or a plain line again. */
fun toggleBullet(note: TextFieldValue): TextFieldValue {
    val at = note.selection.start
    val start = note.text.lastIndexOf('\n', at - 1) + 1
    val end = note.text.indexOf('\n', start).let { if (it < 0) note.text.length else it }
    val (spaces, bullet, _, rest) = mark.find(note.text.substring(start, end))!!.destructured
    val line = if (bullet.isEmpty()) "$spaces• $rest" else spaces + rest
    return TextFieldValue(note.text.replaceRange(start, end, line), TextRange((at + line.length - (end - start)).coerceIn(start, start + line.length)))
}
