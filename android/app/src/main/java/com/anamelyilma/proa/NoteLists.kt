package com.anamelyilma.proa

import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.input.TextFieldValue

// Lists in notes, by the rules of the desktop's gio-test/note.go: "• " and "1. ", with four spaces for each level.

private const val BULLET = "• "
private const val INDENT = "    " // one level of a sub-note

private class Line(val spaces: String, val mark: String, val rest: String, val number: Int) {
    val depth get() = spaces.length / INDENT.length
}

/** Splits a line into its spaces, its list mark and the rest. number is 0 for a bullet. */
private fun read(line: String): Line {
    val body = line.trimStart(' ')
    val spaces = line.substring(0, line.length - body.length)
    if (body.startsWith(BULLET)) return Line(spaces, BULLET, body.substring(2), 0)
    val digits = body.substringBefore(". ", "")
    val n = if (digits.length in 1..4 && digits.all { it in '0'..'9' }) digits.toInt() else 0
    return if (n > 0) Line(spaces, "$digits. ", body.substring(digits.length + 2), n) else Line(spaces, "", body, 0)
}

/** The last number used on each level of a list. */
private class Counter {
    private val last = ArrayList<Int>()

    fun set(depth: Int, n: Int) {
        while (last.size <= depth) last += 0
        while (last.size > depth + 1) last.removeAt(last.lastIndex) // forgets the levels below
        last[depth] = n
    }

    fun next(depth: Int): Int = ((last.getOrNull(depth) ?: 0) + 1).also { set(depth, it) }
    fun clear() = last.clear()
}

/** Corrects the numbers from line first to the end of its list, but at least to line last. */
private fun renumber(lines: MutableList<String>, first: Int, last: Int) {
    val count = Counter()
    for (i in lines.indices) {
        val l = read(lines[i])
        when {
            l.mark.isEmpty() && i > last -> return
            l.mark.isEmpty() -> count.clear()
            l.number > 0 && i >= first -> lines[i] = "${l.spaces}${count.next(l.depth)}. ${l.rest}"
            else -> count.set(l.depth, l.number)
        }
    }
}

private fun lineAt(text: String, at: Int) = text.substring(0, at).count { it == '\n' }
private fun startOf(lines: List<String>, line: Int) = lines.take(line).sumOf { it.length + 1 }

/** Makes the chosen lines sub-notes of the line above, or moves them back out. The sub-notes they have move along. */
fun shiftLines(note: TextFieldValue, out: Boolean): TextFieldValue {
    val lines = note.text.split("\n").toMutableList()
    val first = lineAt(note.text, note.selection.min)
    val selected = lineAt(note.text, note.selection.max)
    val depth = read(lines[first]).depth
    if (!out && (first == 0 || depth > read(lines[first - 1]).depth)) return note // nothing above it to belong to
    val start = startOf(lines, first)
    val fromEnd = start + lines[first].length - note.selection.start // the cursor keeps its distance to the end of the line
    var last = selected
    while (last + 1 < lines.size && lines[last + 1].isNotBlank() && read(lines[last + 1]).depth > depth) last++
    for (i in first..last) {
        if (out) lines[i] = lines[i].let { it.drop(minOf(INDENT.length, it.length - it.trimStart(' ').length)) }
        else if (first == last || lines[i].isNotBlank()) lines[i] = INDENT + lines[i]
    }
    renumber(lines, first, last)
    val text = lines.joinToString("\n")
    if (text == note.text) return note
    val selection = if (note.selection.collapsed) TextRange(start + maxOf(0, lines[first].length - fromEnd))
    else TextRange(start, startOf(lines, selected) + lines[selected].length)
    return TextFieldValue(text, selection)
}

/** Enter: goes on with a list or sub-note. On an empty item it goes one level out, or ends the list. */
private fun newLine(note: TextFieldValue): TextFieldValue {
    val (from, to) = note.selection.min to note.selection.max
    val before = note.text.substring(0, from)
    val after = note.text.substring(to)
    val start = before.lastIndexOf('\n') + 1
    val l = read(before.substring(start))
    val empty = (l.rest + after.substringBefore('\n')).isBlank()
    fun insert(s: String) = TextFieldValue(before + s + after, TextRange(from + s.length))
    return when {
        empty && l.depth > 0 -> shiftLines(note, true)
        l.mark.isEmpty() -> insert("\n" + l.spaces)
        empty -> TextFieldValue(before.substring(0, start) + after, TextRange(start))
        l.number == 0 -> insert("\n" + l.spaces + BULLET)
        else -> {
            val made = insert("\n${l.spaces}${l.number + 1}. ")
            val lines = made.text.split("\n").toMutableList()
            val i = lineAt(before, before.length) + 1
            renumber(lines, i, i)
            TextFieldValue(lines.joinToString("\n"), made.selection)
        }
    }
}

/** What typing made of a note: Enter goes on with a list, and "- " or "* " at the start of a line becomes a bullet. */
fun typedNote(before: TextFieldValue, after: TextFieldValue): TextFieldValue {
    val at = after.selection.start
    val grown = after.text.length - (before.text.length - before.selection.length)
    if (after.selection.collapsed && at > 0 && after.text[at - 1] == '\n' && after.text.count { it == '\n' } > before.text.replaceRange(before.selection.min, before.selection.max, "").count { it == '\n' }) {
        // A keyboard may correct the last word together with Enter
        if (grown == 1 || before.composition != null) return newLine(TextFieldValue(after.text.removeRange(at - 1, at), TextRange(at - 1)))
    }
    if (after.text.length <= before.text.length) return after // not while deleting
    val lines = after.text.split("\n").map { l -> read(l).let { if (it.mark.isEmpty() && (it.rest == "- " || it.rest == "* ")) it.spaces + BULLET else l } }
    val text = lines.joinToString("\n")
    return if (text == after.text) after else after.copy(text = text)
}

/** Turns the chosen lines into a list, or back into plain lines when they are one already. */
fun makeList(note: TextFieldValue, numbered: Boolean): TextFieldValue {
    val from = note.text.lastIndexOf('\n', note.selection.min - 1) + 1
    val to = note.text.indexOf('\n', note.selection.max).let { if (it < 0) note.text.length else it }
    val lines = note.text.substring(from, to).split("\n")
    fun skip(l: String) = lines.size > 1 && l.isBlank() // an empty line between items stays empty
    val already = lines.all { l -> skip(l) || read(l).let { it.mark.isNotEmpty() && it.number > 0 == numbered } }
    val count = Counter()
    val out = lines.joinToString("\n") { line ->
        val l = read(line)
        when {
            already -> l.spaces + l.rest
            skip(line) -> line
            numbered -> "${l.spaces}${count.next(l.depth)}. ${l.rest}"
            else -> l.spaces + BULLET + l.rest
        }
    }
    return TextFieldValue(note.text.replaceRange(from, to, out), TextRange(from + out.length))
}
