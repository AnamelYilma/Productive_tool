package com.anamelyilma.proa

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.activity.compose.BackHandler
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

private val priorities = listOf(LOW to "Low", MEDIUM to "Medium", HIGH to "High")
private val repeats = listOf(NONE to "Never", DAILY to "Every day", WEEKLY to "Every week", MONTHLY to "Every month", YEARLY to "Every year")

/** Type, press Enter, saved. It stays open for the next task. */
@Composable
fun AddSheet(ui: Ui, data: Data) {
    val first = remember { if (ui.addList != null) "" else ui.addDay }
    val today = ui.today
    var text by remember { mutableStateOf("") }
    var day by remember { mutableStateOf(first) }
    var reminder by remember { mutableStateOf("") }
    var every by remember { mutableIntStateOf(ASK_SETTINGS) }
    var priority by remember { mutableStateOf(MEDIUM) }
    var list by remember { mutableStateOf(ui.addList) }
    var repeat by remember { mutableStateOf(NONE) }
    var until by remember { mutableStateOf("") } // the last day of a range
    var note by remember { mutableStateOf<String?>(null) } // null while its box is closed
    var round by remember { mutableIntStateOf(0) } // goes up with each saved task, so that the next one starts with an empty note
    var plain by remember { mutableStateOf(false) } // the user wants the text as typed
    var added by remember { mutableStateOf("") }
    var open by remember { mutableStateOf("") } // the menu or dialog that is open
    val focus = remember { FocusRequester() }
    LaunchedEffect(open) { if (open.isEmpty()) focus.requestFocus() } // also back from a menu, which closes the keyboard
    var reminded by remember { mutableStateOf(false) }
    // Asked when the sheet closes: a question in between would catch the keys of the next task
    DisposableEffect(Unit) { onDispose { if (reminded) ui.reminderSet() } }
    BackHandler { ui.adding = false }

    val smart = remember(text, day, plain, ui.now) { if (plain) null else parseSmartDate(text, today, day, "%02d:%02d".format(ui.now.hour, ui.now.minute)) }
    val date = smart?.date ?: day
    val end = until.takeIf { date.isNotEmpty() && it > date } ?: ""
    val remind = if (smart != null && smart.time.isNotEmpty()) smart.date + "T" + smart.time else reminder

    fun save() {
        val title = (smart?.title ?: text).trim()
        if (title.isEmpty()) return
        val task = Task(
            "", title, note ?: "", if (end.isEmpty()) SPECIFIC else RANGE, if (repeat == NONE) date else date.ifEmpty { today }, end, recurrence = repeat, priority = priority, reminderAt = remind, listId = list ?: "", remindEvery = every,
        )
        Store.change<Unit> { add(task) }
        focus.requestFocus() // from the note back to the title, so that the keyboard stays for the next task
        if (remind.isNotEmpty()) reminded = true
        added = "Added: $title" + if (date.isEmpty()) "" else ", " + shortDay(date, today).replaceFirstChar { if (it in "TY") it.lowercaseChar() else it }
        text = ""; day = first; reminder = ""; every = ASK_SETTINGS; priority = MEDIUM; plain = false; repeat = NONE; until = ""; note = note?.let { "" }; round++ // the list stays, for several tasks in a row
    }

    Box(Modifier.fillMaxSize().background(Color(0x73000000)).pointerInput(Unit) { detectTapGestures { ui.adding = false } }.imePadding(), Alignment.BottomCenter) {
        Column(
            Modifier.fillMaxWidth().widthIn(max = 600.dp).clip(RoundedCornerShape(topStart = 24.dp, topEnd = 24.dp)).background(pal.raised)
                .pointerInput(Unit) { detectTapGestures {} }.navigationBarsPadding().padding(top = 20.dp, bottom = 8.dp),
        ) {
            BasicTextField(
                text, { text = it; if (it.isEmpty()) plain = false }, Modifier.fillMaxWidth().padding(horizontal = 20.dp).focusRequester(focus).semantics { contentDescription = "New task" },
                textStyle = TextStyle(pal.text, 18.sp, lineHeight = 24.sp), singleLine = true, cursorBrush = SolidColor(pal.accent),
                keyboardOptions = KeyboardOptions(KeyboardCapitalization.Sentences, imeAction = ImeAction.Done),
                keyboardActions = KeyboardActions(onDone = { save() }),
                decorationBox = { field -> Box { if (text.isEmpty()) Text("New task", color = pal.muted, fontSize = 18.sp, lineHeight = 24.sp); field() } },
            )
            note?.let {
                val mine = round
                key(mine) {
                    NoteField(it, Modifier.padding(top = 10.dp).heightIn(max = 240.dp).verticalScroll(rememberScrollState()), pal.bg, 3, wait = 0) { text -> if (mine == round && note != null) note = text }
                }
            }
            val time = parseReminder(remind)
            val info = (if (date.isEmpty()) "No date" else shortDay(date, today) + if (end.isEmpty()) "" else " to " + shortDay(end, today)) +
                (if (time == null) "" else ", " + clock(time)) + (if (repeat == NONE) "" else "  ·  " + repeatText(repeat)) +
                (data.lists.find { it.id == list }?.let { "  ·  " + it.name } ?: "")
            if (smart != null) Row(
                Modifier.padding(horizontal = 12.dp).clip(Round).clickable(onClickLabel = "Keep the text as typed") { plain = true }.padding(horizontal = 8.dp).heightIn(min = 44.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Small(info, color = pal.blue, weight = FontWeight.Medium)
                Icon(Icons.Close, "Keep the text as typed", Modifier.padding(start = 6.dp).size(14.dp), pal.blue)
            }
            else Box(Modifier.padding(horizontal = 20.dp).heightIn(min = 44.dp), Alignment.CenterStart) {
                Small(if (text.isEmpty() && added.isNotEmpty()) added else info)
            }
            Row(Modifier.padding(horizontal = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                IconButton(Icons.Calendar, "Date", if (date.isEmpty()) pal.muted else pal.blue) { open = "day" }
                IconButton(Icons.Bell, "Reminder", if (remind.isEmpty()) pal.muted else pal.purple) { open = "reminder" }
                Box {
                    IconButton(Icons.Flag, "Priority", if (priority == HIGH) pal.ochre else pal.muted) { open = "priority" }
                    DropdownMenu(open == "priority", { open = "" }) {
                        for ((value, name) in priorities) DropdownMenuItem({ Body(name, weight = if (value == priority) FontWeight.SemiBold else null) }, { priority = value; open = "" })
                    }
                }
                Box {
                    IconButton(Icons.Repeat, "Repeat", if (repeat == NONE) pal.muted else pal.accent) { open = "repeat" }
                    DropdownMenu(open == "repeat", { open = "" }) {
                        for ((value, name) in repeats) DropdownMenuItem({ Body(name, weight = if (value == repeat) FontWeight.SemiBold else null) }, { repeat = value; open = "" })
                    }
                }
                IconButton(Icons.Note, "Note", if (note.isNullOrBlank()) pal.muted else pal.accent) { note = if (note == null) "" else if (note!!.isBlank()) null else note }
                val chosen = data.lists.find { it.id == list }
                Box(Modifier.weight(1f)) {
                    IconButton(Icons.List, "List", pal.list(chosen)) { open = "list" }
                    ListMenu(open == "list", { open = "" }, data.lists, "No list") { list = it }
                }
                Box(Modifier.size(48.dp).clip(CircleShape).background(if (text.isBlank()) pal.line else pal.accent).clickable(role = Role.Button) { save() }, Alignment.Center) {
                    Icon(Icons.Send, "Save task", Modifier.size(22.dp), if (text.isBlank()) pal.muted else pal.onAccent)
                }
            }
        }
    }
    if (open == "day") DayPicker(date, ui.now.toLocalDate(), true, { open = "" }, onRange = if (date.isEmpty()) null else { { open = "until" } }) {
        if (smart != null) { text = smart.title; if (smart.time.isNotEmpty()) reminder = smart.date + "T" + smart.time }
        reminder = shiftReminder(reminder, date, it).ifEmpty { reminder }
        day = it
    }
    if (open == "until") DayPicker(end.ifEmpty { date }, ui.now.toLocalDate(), false, { open = "" }, "Until which day?") { until = it }
    if (open == "reminder") ReminderDialog(remind, every, date, ui, { open = "" }) { picked, again ->
        if (smart != null) { text = smart.title; day = smart.date }
        reminder = picked
        every = again
    }
}

@Composable
fun DetailsPage(ui: Ui, data: Data, id: String) {
    val found = data.tasks.find { it.id == id }
    var kept by remember { mutableStateOf(found) } // still drawn while a deleted task slides away
    if (found != null) kept = found
    val task = found ?: kept.takeIf { ui.pages.lastOrNull() != Page.Details(id) }
    if (task == null) { // finished long ago or deleted
        Column { BackBar(ui); Empty("This task is gone", "It was deleted, or finished more than 7 days ago.") }
        return
    }
    val list = data.lists.find { it.id == task.listId }
    val today = ui.now.toLocalDate()
    val color = pal.list(list)
    var open by remember { mutableStateOf("") }
    fun edit(change: (Task) -> Task) = Store.change<Unit> { edit(id, change) }

    Column {
        BackBar(ui) { IconButton(Icons.Trash, "Delete task") { ui.back(); ui.delete(task) } }
        Column(Modifier.verticalScroll(rememberScrollState()).padding(bottom = 120.dp)) {
            Row(Modifier.padding(start = 8.dp, end = 16.dp, bottom = 12.dp)) {
                Circle(task.done, color, if (task.done) "Reopen" else "Finish", 24) { ui.toggle(task, ui.today) }
                EditText(
                    task.title, "Title", Modifier.weight(1f).padding(top = 9.dp), TextStyle(fontSize = 22.sp, lineHeight = 29.sp, fontWeight = FontWeight.SemiBold), oneLine = false,
                ) { text -> if (text.isNotBlank()) edit { it.copy(title = text.replace('\n', ' ')) } }
            }
            Answer(ui, Ring(task))
            PlanKinds(ui, task.plan) { change -> edit { it.with(change(it.plan)) } }
            Group {
                PlanFields(ui, task.plan, task.recurrence == NONE) { change -> edit { it.with(change(it.plan)) } }
                val day = parseDay(task.startDate)
                Field(Icons.Repeat, pal.accent, "Repeat", repeatText(task.recurrence).ifEmpty { "Never" }, set = task.recurrence != NONE, menu = {
                    DropdownMenu(open == "repeat", { open = "" }) {
                        for ((value, name) in repeats) DropdownMenuItem({ Body(name) }, {
                            open = ""
                            // A repeat needs a day to count from
                            edit { it.copy(recurrence = value, startDate = if (value == NONE) it.startDate else it.startDate.ifEmpty { today.toString() }) }
                        })
                    }
                }) { open = "repeat" }
                if (task.recurrence.startsWith(WEEKLY) && day != null) WeekDays(task, day.dayOfWeek.value % 7) { days ->
                    edit { it.copy(recurrence = "$WEEKLY:" + days.sorted().joinToString(",")) }
                }
                if (task.recurrence.startsWith(MONTHLY) && day != null) MonthDays(task, day.dayOfMonth) { days ->
                    edit { it.copy(recurrence = "$MONTHLY:" + days.sorted().joinToString(",")) }
                }
                Field(Icons.Flag, pal.ochre, "Priority", priorities.first { it.first == task.priority }.second, set = task.priority == HIGH, menu = {
                    DropdownMenu(open == "priority", { open = "" }) {
                        for ((value, name) in priorities) DropdownMenuItem({ Body(name) }, { open = ""; edit { it.copy(priority = value) } })
                    }
                }) { open = "priority" }
                Field(Icons.List, color, "List", list?.name ?: "No list", last = true, set = list != null, menu = {
                    ListMenu(open == "list", { open = "" }, data.lists, "No list") { l -> edit { it.copy(listId = l ?: "") } }
                }) { if (data.lists.isEmpty()) { ui.pages.clear(); ui.tab = LISTS } else open = "list" }
            }
            GroupTitle(if (task.subtasks.isEmpty()) "Sub-tasks" else "Sub-tasks, ${task.subtasks.count { it.done }}/${task.subtasks.size}", modifier = Modifier.padding(top = 8.dp))
            Group { Subtasks(ui, task, color, false, Modifier.padding(horizontal = 4.dp)) }
            NoteField(task.note, Modifier.padding(top = 8.dp)) { text -> edit { it.copy(note = text) } }
        }
    }
}

@Composable
private fun RowScope.DayChoice(text: String, name: String, on: Boolean, onClick: () -> Unit) = Box(
    Modifier.weight(1f).height(44.dp).clip(CircleShape).clickable(role = Role.Checkbox, onClick = onClick).semantics { selected = on; contentDescription = name }, Alignment.Center,
) {
    Box(Modifier.size(36.dp).clip(CircleShape).background(if (on) pal.accent else pal.surface), Alignment.Center) {
        Text(text, color = if (on) pal.onAccent else pal.muted, fontSize = 15.sp)
    }
}

@Composable
private fun WeekDays(task: Task, own: Int, onChange: (List<Int>) -> Unit) {
    val days = repeatDays(task.recurrence).second.ifEmpty { listOf(own) }
    val names = listOf("Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday")
    Row(Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 4.dp)) {
        for (i in 0..6) {
            val d = (i + Prefs.weekStart) % 7
            DayChoice("SMTWTFS"[d].toString(), names[d], d in days) { if (d !in days) onChange(days + d) else if (days.size > 1) onChange(days - d) }
        }
    }
    Line()
}

/** A day that a month does not have falls on its last day, as on the desktop. */
@Composable
private fun MonthDays(task: Task, own: Int, onChange: (List<Int>) -> Unit) {
    val days = repeatDays(task.recurrence).second.ifEmpty { listOf(own) }
    Column(Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 4.dp)) {
        for (week in 0..4) Row {
            for (d in week * 7 + 1..week * 7 + 7)
                if (d > 31) Spacer(Modifier.weight(1f))
                else DayChoice("$d", "Day $d", d in days) { if (d !in days) onChange(days + d) else if (days.size > 1) onChange(days - d) }
        }
    }
    Line()
}
