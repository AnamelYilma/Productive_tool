package com.anamelyilma.proa

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.Orientation
import androidx.compose.foundation.gestures.draggable
import androidx.compose.foundation.gestures.rememberDraggableState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.isShiftPressed
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlin.math.abs

val Round = RoundedCornerShape(16.dp)

/** The shape of a row inside a group: only the first and the last have round corners. */
fun groupShape(first: Boolean, last: Boolean): Shape {
    val top = if (first) 16.dp else 0.dp
    val bottom = if (last) 16.dp else 0.dp
    return RoundedCornerShape(top, top, bottom, bottom)
}

@Composable
fun Body(text: String, modifier: Modifier = Modifier, color: Color = pal.text, weight: FontWeight? = null, lines: Int = Int.MAX_VALUE) =
    Text(text, modifier, color, 16.sp, fontWeight = weight, lineHeight = 22.sp, maxLines = lines, overflow = TextOverflow.Ellipsis)

@Composable
fun Small(text: String, modifier: Modifier = Modifier, color: Color = pal.muted, weight: FontWeight? = null, lines: Int = Int.MAX_VALUE) =
    Text(text, modifier, color, 13.sp, fontWeight = weight, lineHeight = 18.sp, maxLines = lines, overflow = TextOverflow.Ellipsis)

@Composable
fun IconButton(icon: ImageVector, label: String, tint: Color = pal.muted, size: Int = 22, onClick: () -> Unit) =
    Box(Modifier.size(48.dp).clip(CircleShape).clickable(role = Role.Button, onClick = onClick), Alignment.Center) {
        Icon(icon, label, Modifier.size(size.dp), tint)
    }

@Composable
fun TextButton(text: String, color: Color = pal.accent, onClick: () -> Unit) =
    Box(Modifier.heightIn(min = 48.dp).clip(Round).clickable(role = Role.Button, onClick = onClick).padding(horizontal = 12.dp), Alignment.Center) {
        Text(text, color = color, fontSize = 15.sp, fontWeight = FontWeight.Medium)
    }

@Composable
fun PageTitle(title: String, sub: String, actions: @Composable RowScope.() -> Unit = {}) =
    Row(Modifier.fillMaxWidth().padding(start = 20.dp, end = 8.dp, top = 12.dp, bottom = 12.dp), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            Text(title, Modifier.semantics { heading() }, pal.text, 30.sp, fontWeight = FontWeight.SemiBold, lineHeight = 36.sp)
            if (sub.isNotEmpty()) Text(sub, color = pal.muted, fontSize = 14.sp, lineHeight = 20.sp)
        }
        actions()
    }

/** The bar at the top of a page that was opened from another one. */
@Composable
fun BackBar(ui: Ui, actions: @Composable RowScope.() -> Unit = {}) =
    Row(Modifier.fillMaxWidth().padding(horizontal = 8.dp), verticalAlignment = Alignment.CenterVertically) {
        IconButton(Icons.Back, "Back") { ui.back() }
        Spacer(Modifier.weight(1f))
        actions()
    }

/** A switch between a few choices. */
@Composable
fun Choices(options: List<String>, chosen: Int, modifier: Modifier = Modifier, onChoose: (Int) -> Unit) =
    Row(modifier.fillMaxWidth().clip(Round).background(pal.line).padding(4.dp).height(IntrinsicSize.Min)) {
        options.forEachIndexed { i, name ->
            val on = i == chosen
            Box(
                Modifier.weight(1f).fillMaxHeight().heightIn(min = 44.dp).clip(RoundedCornerShape(12.dp))
                    .background(if (on) pal.accent else Color.Transparent)
                    .selectable(on, role = Role.Tab) { onChoose(i) }.padding(horizontal = 4.dp),
                Alignment.Center,
            ) { Text(name, color = if (on) pal.onAccent else pal.text, fontSize = 15.sp, fontWeight = FontWeight.Medium) }
        }
    }

@Composable
fun GroupTitle(text: String, color: Color = pal.muted, modifier: Modifier = Modifier, action: @Composable () -> Unit = {}) =
    Row(modifier.fillMaxWidth().padding(start = 20.dp, end = 8.dp).heightIn(min = 44.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(text, Modifier.weight(1f).semantics { heading() }, color, 14.sp, fontWeight = FontWeight.Medium)
        action()
    }

@Composable
fun Line(start: Int = 52) = Box(Modifier.padding(start = start.dp).fillMaxWidth().height(1.dp).background(pal.line))

/** The round check box. Its touch area is 48dp wide. */
@Composable
fun Circle(done: Boolean, color: Color, label: String, size: Int = 22, height: Int = 48, onToggle: () -> Unit) {
    val touch = LocalHapticFeedback.current
    Box(
        Modifier.size(48.dp, height.dp).clip(CircleShape)
            .toggleable(done, role = Role.Checkbox) { touch.performHapticFeedback(HapticFeedbackType.LongPress); onToggle() }
            .semantics { contentDescription = label },
        Alignment.Center,
    ) {
        Box(
            Modifier.size(size.dp).then(if (done) Modifier.background(color, CircleShape) else Modifier.border(2.dp, color, CircleShape)),
            Alignment.Center,
        ) { if (done) Icon(Icons.Check, null, Modifier.size((size - 7).dp), pal.surface) }
    }
}

/**
 * A text that is edited in place. It saves half a second after the last key, and also when it closes,
 * so nothing typed is lost.
 */
@Composable
fun EditText(
    value: String, hint: String, modifier: Modifier = Modifier, style: TextStyle = TextStyle(fontSize = 16.sp, lineHeight = 22.sp),
    oneLine: Boolean = true, control: NoteControl? = null, wait: Long = 500, onLeave: (() -> Unit)? = null, onSave: (String) -> Unit,
) {
    var field by remember { mutableStateOf(TextFieldValue(value, TextRange(value.length))) }
    val text = field.text
    control?.let { c -> SideEffect { c.value = field; c.change = { edit -> field = edit(field) } } }
    var focused by remember { mutableStateOf(false) }
    val current by rememberUpdatedState(value)
    val save by rememberUpdatedState(onSave)
    val leave by rememberUpdatedState(onLeave)
    val requester = remember { FocusRequester() }
    val manager = LocalFocusManager.current
    if (onLeave != null) LaunchedEffect(Unit) { requester.requestFocus() } // opened to be edited, and closed after that
    fun commit() { if (field.text.trim() != current) save(field.text) }

    LaunchedEffect(value) { if (!focused) field = TextFieldValue(value) }
    LaunchedEffect(text) { delay(wait); commit() }
    DisposableEffect(Unit) { onDispose { commit() } }

    BasicTextField(
        field, { new -> if (new.text.length <= 20_000) field = if (control != null) typedNote(field, new) else new },
        modifier.focusRequester(requester).onFocusChanged {
            if (focused && !it.isFocused) { commit(); leave?.invoke() }
            focused = it.isFocused
        }.semantics { contentDescription = hint },
        textStyle = style.copy(color = pal.text), singleLine = oneLine, cursorBrush = SolidColor(pal.accent),
        keyboardOptions = KeyboardOptions(KeyboardCapitalization.Sentences, imeAction = if (oneLine) ImeAction.Done else ImeAction.Default),
        keyboardActions = KeyboardActions(onDone = { manager.clearFocus() }),
        decorationBox = { inner -> Box { if (text.isEmpty()) Text(hint, color = pal.muted, style = style); inner() } },
    )
}

/** Lets the buttons above a note change its text. */
class NoteControl {
    var value by mutableStateOf(TextFieldValue())
    var change: ((TextFieldValue) -> TextFieldValue) -> Unit = {}
}

/** A note with the list buttons of the desktop: bullets, numbers, and one level in or out (Tab on a keyboard). */
@Composable
fun NoteField(note: String, modifier: Modifier = Modifier, ground: Color = pal.surface, lines: Int = 5, wait: Long = 500, onSave: (String) -> Unit) = Column(modifier) {
    val control = remember { NoteControl() }
    val focus = remember { FocusRequester() }
    @Composable
    fun tool(icon: ImageVector, name: String, edit: (TextFieldValue) -> TextFieldValue) =
        // Dim when it would change nothing, such as "in" on the first line
        IconButton(icon, name, if (edit(control.value).text == control.value.text) pal.line else pal.text, 20) { focus.requestFocus(); control.change(edit) }
    Row(Modifier.padding(start = 20.dp, end = 8.dp), verticalAlignment = Alignment.CenterVertically) {
        Text("Note", Modifier.weight(1f).semantics { heading() }, pal.muted, 14.sp, fontWeight = FontWeight.Medium)
        tool(Icons.List, "Bullets") { makeList(it, false) }
        tool(Icons.Numbers, "Numbers") { makeList(it, true) }
        tool(Icons.Out, "One level out") { shiftLines(it, true) }
        tool(Icons.In, "One level in, under the line above") { shiftLines(it, false) }
    }
    EditText(
        note, "Write a note",
        Modifier.padding(horizontal = 12.dp).fillMaxWidth().clip(Round).background(ground).heightIn(min = (lines * 23).dp).padding(16.dp).focusRequester(focus)
            .onPreviewKeyEvent { e -> (e.key == Key.Tab && e.type == KeyEventType.KeyDown).also { if (it) control.change { n -> shiftLines(n, e.isShiftPressed) } } },
        TextStyle(fontSize = 16.sp, lineHeight = 23.sp), oneLine = false, control = control, wait = wait, onSave = onSave,
    )
}

/** An empty line that adds something on Enter and stays open for the next one. */
@Composable
fun AddLine(hint: String, modifier: Modifier = Modifier, focus: Boolean = false, onAdd: (String) -> Unit) {
    var typing by remember { mutableStateOf(focus) }
    if (!typing) { // a real text field in every task would make long lists slow
        Box(Modifier.fillMaxWidth().clickable(role = Role.Button) { typing = true }) { Text(hint, modifier, pal.accent, 15.sp, lineHeight = 20.sp) }
        return
    }
    var text by remember { mutableStateOf("") }
    var focused by remember { mutableStateOf(false) }
    val add by rememberUpdatedState(onAdd)
    val requester = remember { FocusRequester() }
    fun commit() { if (text.isNotBlank()) { add(text); text = "" } }
    DisposableEffect(Unit) { onDispose { commit() } }
    LaunchedEffect(Unit) { requester.requestFocus() }
    BasicTextField(
        text, { text = it },
        modifier.focusRequester(requester).onFocusChanged {
            if (focused && !it.isFocused) { commit(); typing = false }
            focused = it.isFocused
        }.semantics { contentDescription = hint },
        textStyle = TextStyle(pal.text, 15.sp, lineHeight = 20.sp), singleLine = true, cursorBrush = SolidColor(pal.accent),
        keyboardOptions = KeyboardOptions(KeyboardCapitalization.Sentences, imeAction = ImeAction.Done),
        keyboardActions = KeyboardActions(onDone = { commit() }),
        decorationBox = { field -> Box { if (text.isEmpty()) Text(hint, color = pal.accent, fontSize = 15.sp, lineHeight = 20.sp); field() } },
    )
}

@Composable
fun Subtasks(ui: Ui, task: Task, color: Color, focusAdd: Boolean, modifier: Modifier = Modifier) = Column(modifier) {
    for (s in task.subtasks) key(s.id) { SubtaskRow(ui, task, s, color) }
    AddLine("+ Add sub-task", Modifier.fillMaxWidth().padding(start = 14.dp, top = 12.dp, bottom = 14.dp), focusAdd) { text ->
        Store.change<Unit> { addSubtask(task.id, text) }
    }
}

/** A title in a list. A tap on the words renames it right there; the space around them belongs to the row, which opens it. */
@Composable
private fun Title(text: String, done: Boolean, size: Int, onRename: (String) -> Unit) {
    var renaming by remember { mutableStateOf(false) }
    val style = TextStyle(fontSize = size.sp, lineHeight = (size + 6).sp)
    if (renaming && !done) EditText(text, "Title", Modifier.fillMaxWidth().padding(vertical = 4.dp), style, onLeave = { renaming = false }) { new -> if (new.isNotBlank()) onRename(new) }
    else Text(
        text, (if (done) Modifier else Modifier.clip(RoundedCornerShape(6.dp)).clickable(onClickLabel = "Rename") { renaming = true }).widthIn(min = 40.dp).padding(vertical = 4.dp),
        if (done) pal.muted else pal.text, style = style, textDecoration = if (done) TextDecoration.LineThrough else null, maxLines = 3, overflow = TextOverflow.Ellipsis,
    )
}

/** The start of a note under its title, as on the desktop. */
@Composable
private fun NoteLine(note: String, done: Boolean) {
    if (note.isNotEmpty() && !done) Small(remember(note) { note.take(200).split(Regex("\\s+")).joinToString(" ").trim() }, lines = 1)
}

/** A sub-task. A tap beside its words opens its own page with dates, reminder and note. */
@Composable
fun SubtaskRow(ui: Ui, task: Task, s: Subtask, color: Color, parent: Boolean = false) = Row(verticalAlignment = Alignment.CenterVertically) {
    Circle(s.done, color, s.title, 18, 42) { ui.toggle(s) }
    Row(
        Modifier.weight(1f).heightIn(min = 42.dp).clickable(onClickLabel = "Open") { ui.open(Page.Sub(task.id, s.id)) }.padding(vertical = 2.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Title(s.title, s.done, 15) { new -> Store.change<Unit> { editSubtask(s.id) { it.copy(title = new) } } }
            val late = s.isLate(ui.today)
            val facts = listOfNotNull(
                "In ${task.title}".takeIf { parent }, planText(s.plan, ui.today).takeIf { s.startDate.isNotEmpty() && !s.done },
            )
            if (facts.isNotEmpty()) Small(facts.joinToString("  ·  "), color = if (late) pal.late else pal.muted)
            NoteLine(s.note, s.done)
        }
        if (!s.done) parseReminder(s.reminderAt)?.let { Small(clock(it), Modifier.padding(horizontal = 8.dp)) }
    }
}

/** One task in a list. Swipe right finishes it, swipe left deletes it. */
@Composable
fun TaskRow(ui: Ui, task: Task, list: TaskList?, today: String, first: Boolean, last: Boolean, modifier: Modifier = Modifier, showDay: Boolean = true, named: Boolean = true) {
    val color = pal.list(list)
    val scope = rememberCoroutineScope()
    val offset = remember { Animatable(0f) }
    var width by remember { mutableFloatStateOf(1f) }
    val late = task.isLate(today)
    val open = !task.done && (ui.addingTo == task.id || task.subtasks.isNotEmpty() && Prefs.showSubtasks != (task.id in Prefs.flipped))

    fun swiped(right: Boolean) = scope.launch {
        offset.animateTo(if (right) width else -width, tween(160))
        if (right) ui.toggle(task, today) else ui.delete(task)
        delay(400) // the row is normally gone by now; if not, it comes back
        offset.snapTo(0f)
    }

    // Clipping costs time in a long list, so only rows that need it get it
    val shape = if (first || last || offset.value != 0f) Modifier.clip(groupShape(first, last)) else Modifier
    Box(modifier.padding(horizontal = 12.dp).then(shape).onSizeChanged { width = it.width.toFloat() }) {
        if (offset.value != 0f) {
            val right = offset.value > 0
            Row(
                Modifier.matchParentSize().background(if (right) pal.accent else pal.late).padding(horizontal = 20.dp),
                if (right) Arrangement.Start else Arrangement.End, Alignment.CenterVertically,
            ) {
                Icon(if (right) Icons.Check else Icons.Trash, null, Modifier.size(22.dp), pal.onAccent)
                Text(if (!right) "Delete" else if (task.done) "Reopen" else "Done", Modifier.padding(start = 8.dp), pal.onAccent, 15.sp)
            }
        }
        Column(
            Modifier.offset { IntOffset(offset.value.toInt(), 0) }.background(pal.surface).draggable(
                rememberDraggableState { d -> scope.launch { offset.snapTo(offset.value + d) } }, Orientation.Horizontal,
                onDragStopped = { speed ->
                    val x = offset.value
                    if (abs(x) > width * .35f || abs(speed) > 2500 && x * speed > 0 && abs(x) > width * .1f) swiped(x > 0)
                    else offset.animateTo(0f, tween(160))
                },
            ),
        ) {
            Row(Modifier.padding(start = 4.dp, end = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                Circle(task.done, color, task.title) { ui.toggle(task, today) }
                Row(
                    Modifier.weight(1f).heightIn(min = 60.dp).clickable(onClickLabel = "Open") { ui.open(Page.Details(task.id)) }.padding(vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(Modifier.weight(1f)) {
                        Title(task.title, task.done, 16) { new -> Store.change<Unit> { edit(task.id) { it.copy(title = new) } } }
                        NoteLine(task.note, task.done)
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                            if (named && list != null) Small(list.name, color = color, weight = FontWeight.Medium)
                            if (!task.done && (showDay || late) && task.startDate.isNotEmpty()) Small(task.dateText(today), color = if (late) pal.late else pal.muted)
                            if (task.subtasks.isNotEmpty()) Small("${task.subtasks.count { it.done }}/${task.subtasks.size}")
                            if (task.recurrence != NONE && !task.done) Icon(Icons.Repeat, "Repeats", Modifier.size(14.dp), pal.muted)
                        }
                    }
                    if (!task.done) {
                        if (task.priority == HIGH) Icon(Icons.Flag, "High priority", Modifier.padding(start = 8.dp).size(18.dp), pal.ochre)
                        parseReminder(task.reminderAt)?.let { Small(clock(it), Modifier.padding(start = 8.dp)) }
                    }
                }
                if (task.done) Spacer(Modifier.width(12.dp))
                else IconButton(if (open) Icons.Up else Icons.Down, if (open) "Hide sub-tasks" else "Show sub-tasks", size = 18) {
                    when {
                        task.subtasks.isEmpty() -> ui.addingTo = if (open) null else task.id
                        else -> { // what was open only for adding may be open by itself by now
                            val shown = Prefs.showSubtasks != (task.id in Prefs.flipped)
                            if (shown == open) Prefs.flip(task.id)
                            ui.addingTo = null
                        }
                    }
                }
            }
            if (open) Subtasks(ui, task, color, ui.addingTo == task.id && task.subtasks.isEmpty(), Modifier.padding(start = 40.dp, end = 4.dp))
            if (!last) Line()
        }
    }
}

@Composable
fun Empty(title: String, text: String) = Column(Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 40.dp)) {
    Body(title, weight = FontWeight.Medium)
    Text(text, Modifier.padding(top = 4.dp), pal.muted, 15.sp, lineHeight = 21.sp)
}
