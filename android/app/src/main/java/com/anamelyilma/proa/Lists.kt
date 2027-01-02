package com.anamelyilma.proa

import android.content.Intent
import android.provider.Settings
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.zIndex
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

val Room = PaddingValues(bottom = 180.dp) // for the bar and a message above it

fun LazyListScope.tasks(ui: Ui, tasks: List<Task>, lists: Map<String, TaskList>, showDay: Boolean = true, named: Boolean = true, drag: DragOrder? = null) =
    itemsIndexed(tasks, key = { _, t -> t.id }, contentType = { _, _ -> 1 }) { i, t ->
        TaskRow(ui, t, lists[t.listId], ui.today, i == 0, i == tasks.lastIndex, 
            if (drag != null && drag.id == t.id) Modifier.zIndex(1f).graphicsLayer { translationY = drag.shift; alpha = .92f } else Modifier.animateItem(), showDay, named,
        )
    }

fun LazyListScope.finished(ui: Ui, tasks: List<Task>, lists: Map<String, TaskList>, open: Boolean, onOpen: () -> Unit) {
    if (tasks.isEmpty()) return
    fold("finished", "Finished, ${tasks.size}", open, onOpen)
    if (open) tasks(ui, tasks, lists, false)
}

private const val FAR = "More than 10 days away"

/** A line that opens and closes what is under it. */
private fun LazyListScope.fold(key: String, title: String, open: Boolean, onOpen: () -> Unit) =
    item(key) {
        Row(
            Modifier.padding(horizontal = 12.dp).fillMaxWidth().clip(Round).clickable(onClick = onOpen).padding(horizontal = 8.dp).heightIn(min = 48.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Small(title, Modifier.weight(1f))
            Icon(if (open) Icons.Up else Icons.Down, if (open) "Hide" else "Show", Modifier.size(18.dp), pal.muted)
        }
    }

@Composable
fun TopIcons(ui: Ui) {
    IconButton(Icons.Search, "Search") { ui.open(Page.Search) }
    IconButton(Icons.Settings, "Settings") { ui.open(Page.Settings) }
}

@Composable
fun HomePage(ui: Ui, data: Data) {
    val lists = remember(data) { data.lists.associateBy { it.id } }
    var only by remember { mutableStateOf<String?>(null) } // one list in All tasks
    if (only != null && only !in lists) only = null
    var showDone by remember { mutableStateOf(false) }
    val today = ui.today

    val shown = remember(data, only, ui.all) { if (ui.all && only != null) data.tasks.filter { it.listId == only } else data.tasks }
    val late = remember(shown, today) { shown.filter { it.isLate(today) }.sortedBy { it.lastDay } }
    val mine = ui.all && Prefs.sort != "date" // one list in the chosen order, instead of groups by date
    val scroll = rememberLazyListState()
    val drag = remember { DragOrder(scroll) }
    val far = parseDay(today)!!.plusDays(10).toString()
    var showFar by remember { mutableStateOf(false) }
    val groups = remember(shown, today, ui.all, Prefs.sort) {
        val open = shown.filter { !it.done && !it.isLate(today) }
        val tomorrow = parseDay(today)!!.plusDays(1).toString()
        val now = open.filter { it.isOn(today) }
        if (!ui.all) listOf("Today" to now)
        else if (mine) listOf("Open" to sortTasks(shown.filter { !it.done }, Prefs.sort))
        else {
            val later = open.filter { it.startDate > today }.sortedBy { it.startDate }
            listOf(
                "Today" to now, "Tomorrow" to later.filter { it.startDate == tomorrow },
                "Later" to later.filter { it.startDate > tomorrow && it.startDate <= far }, "No date" to open.filter { it.startDate.isEmpty() },
                FAR to later.filter { it.startDate > far },
            )
        }.filter { it.second.isNotEmpty() }
    }
    val subtasks = remember(data, today, ui.all) {
        if (ui.all) emptyList()
        else data.tasks.filter { !it.done && !it.isOn(today) && !it.isLate(today) }.flatMap { t -> t.subtasks.filter { !it.done && (it.isOn(today) || it.isLate(today)) }.map { Ring(t, it) } }
    }
    val done = remember(shown, today, ui.all) { shown.filter { it.done && (ui.all || it.isOn(today)) }.sortedByDescending { it.completedAt } }
    val left = groups.sumOf { it.second.size }
    val ordered = mine && Prefs.sort == "manual"

    LazyColumn(Modifier.fillMaxSize().dragToOrder(drag, if (ordered) groups.flatMap { g -> g.second.map { it.id } } else emptyList(), ordered), scroll, contentPadding = Room, userScrollEnabled = drag.id == null) {
        item("title") {
            val day = ui.now.toLocalDate()
            PageTitle(if (ui.all) "All tasks" else "Today", fullDay(day)) { TopIcons(ui) }
        }
        item("switch") { Choices(listOf("Today", "All tasks"), if (ui.all) 1 else 0, Modifier.padding(horizontal = 12.dp)) { ui.all = it == 1 } }
        if (!ui.all && left + done.size > 0) item("progress") { Progress(done.size, left + done.size) }
        if (ui.all) item("filter") {
            Row(Modifier.padding(horizontal = 12.dp).fillMaxWidth()) {
                if (data.lists.isNotEmpty()) ListFilter(data.lists, lists[only]) { only = it }
                Spacer(Modifier.weight(1f))
                SortMenu()
            }
        }
        if (late.isNotEmpty() && !mine) {
            item("late") {
                GroupTitle("Late, ${late.size}", pal.late) {
                    TextButton("Move to today") {
                        val before = late
                        Store.change<Unit> { move(before.map { it.id }, today) }
                        ui.say("Moved to today") { Store.change<Unit> { before.forEach { put(it) } } }
                    }
                }
            }
            tasks(ui, late, lists)
        }
        for ((name, tasks) in groups) {
            if (name == FAR) {
                fold("far", "$FAR, ${tasks.size}", showFar) { showFar = !showFar }
                if (showFar) tasks(ui, tasks, lists)
                continue
            }
            if (mine) {
                item(name) { if (ordered) Small("Hold a task and drag it to change the order.", Modifier.padding(horizontal = 20.dp, vertical = 8.dp)) }
                tasks(ui, drag.arranged(tasks), lists, drag = drag)
                continue
            }
            if (ui.all || late.isNotEmpty()) item(name) { GroupTitle("$name, ${tasks.size}") } else item(name) { Spacer(Modifier.height(4.dp)) }
            tasks(ui, tasks, lists, showDay = name == "Later" || tasks.any { it.dateType == RANGE })
        }
        subtasks(ui, subtasks, lists)
        if ((late.isEmpty() || mine) && groups.isEmpty() && subtasks.isEmpty()) item("empty") {
            if (done.isNotEmpty()) Empty("All done", "Nothing is left ${if (ui.all) "here" else "for today"}.")
            else Empty(if (ui.all) "No tasks yet" else "Nothing for today", "Tap + and type, for example: Call Abel tomorrow 3pm")
        }
        finished(ui, done, lists, showDone) { showDone = !showDone }
    }
}

@Composable
private fun Progress(done: Int, total: Int) = Row(Modifier.padding(horizontal = 20.dp, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
    Box(Modifier.weight(1f).height(6.dp).clip(Round).background(pal.line)) {
        Box(Modifier.fillMaxWidth(done / total.toFloat()).fillMaxHeight().background(pal.accent))
    }
    Small("$done of $total done", Modifier.padding(start = 12.dp))
}

@Composable
private fun ListFilter(lists: List<TaskList>, chosen: TaskList?, onChoose: (String?) -> Unit) {
    var open by remember { mutableStateOf(false) }
    Box {
        Row(Modifier.clip(Round).clickable { open = true }.padding(horizontal = 8.dp).heightIn(min = 48.dp), verticalAlignment = Alignment.CenterVertically) {
            Text(chosen?.name ?: "All lists", color = if (chosen == null) pal.text else pal.list(chosen), fontSize = 15.sp)
            Icon(Icons.Down, "Choose a list", Modifier.padding(start = 4.dp).size(18.dp), pal.muted)
        }
        ListMenu(open, { open = false }, lists, "All lists", onChoose)
    }
}

@Composable
fun ListMenu(open: Boolean, onClose: () -> Unit, lists: List<TaskList>, none: String, onChoose: (String?) -> Unit) = DropdownMenu(open, onClose) {
    DropdownMenuItem({ Body(none) }, { onClose(); onChoose(null) })
    for (l in lists) DropdownMenuItem({ Body(l.name, color = pal.list(l)) }, { onClose(); onChoose(l.id) })
}

@Composable
fun DayPage(ui: Ui, data: Data, day: String) {
    val lists = remember(data) { data.lists.associateBy { it.id } }
    val tasks = remember(data, day) { data.tasks.filter { it.isOn(day) } }
    val date = parseDay(day)!!
    Column {
        BackBar(ui)
        LazyColumn(Modifier.fillMaxSize(), contentPadding = Room) {
            item("title") { PageTitle(if (Prefs.both || !Prefs.ethiopian) longDay(date) else ethDay(date), if (Prefs.both) "${ethDay(date)}  ·  ${ethDayAmharic(date)}" else if (Prefs.ethiopian) ethDayAmharic(date) else "${date.year}") }
            tasks(ui, tasks.filter { !it.done }, lists, tasks.any { it.dateType != SPECIFIC })
            val subtasks = data.tasks.filter { !it.done && !it.isOn(day) }.flatMap { t -> t.subtasks.filter { !it.done && it.isOn(day) }.map { Ring(t, it) } }
            subtasks(ui, subtasks, lists)
            if (tasks.none { !it.done } && subtasks.isEmpty()) item("empty") { Empty(if (tasks.isEmpty()) "Nothing on this day" else "All done", "Tap + to add a task here.") }
            finished(ui, tasks.filter { it.done }, lists, true) {}
        }
    }
}

@Composable
fun RemindersPage(ui: Ui, data: Data) {
    val lists = remember(data) { data.lists.associateBy { it.id } }
    val (missed, coming) = remember(data, ui.now) {
        data.rings.filter { it.next != null }.sortedBy { if (it.waiting) it.at else it.next }.partition { it.waiting || it.next!! <= ui.now }
    }
    val context = LocalContext.current
    LazyColumn(Modifier.fillMaxSize(), contentPadding = Room) {
        item("title") { PageTitle("Reminders", "${coming.size} coming  ·  ${missed.size} waiting for your yes") { TopIcons(ui) } }
        if (!ui.canNotify && missed.size + coming.size > 0) item("off") {
            Column(Modifier.padding(horizontal = 12.dp).fillMaxWidth().clip(Round).background(pal.surface).padding(start = 4.dp, top = 14.dp, end = 4.dp, bottom = 4.dp)) {
                Body("Notifications are off, so reminders stay silent.", Modifier.padding(horizontal = 12.dp))
                TextButton("Turn on") {
                    context.startActivity(Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName))
                }
            }
        }
        if (missed.isNotEmpty()) {
            item("missed") { GroupTitle("Do you remember these?", pal.late) }
            reminders(ui, missed, lists, true)
        }
        if (coming.isNotEmpty()) {
            item("coming") { GroupTitle("Coming up") }
            reminders(ui, coming, lists, false)
        }
        if (missed.size + coming.size == 0) item("empty") { Empty("No reminders", "Type a time when you add a task, for example: Take medicine 8am") }
    }
}

private fun LazyListScope.reminders(ui: Ui, rows: List<Ring>, lists: Map<String, TaskList>, missed: Boolean) =
    itemsIndexed(rows, key = { _, r -> r.id }) { i, ring ->
        val time = (if (missed) ring.at else ring.next)!!
        Column(Modifier.animateItem().padding(horizontal = 12.dp).clip(groupShape(i == 0, i == rows.lastIndex)).background(pal.surface)) {
            Row(Modifier.padding(horizontal = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                Circle(false, pal.list(lists[ring.task.listId]), ring.title) { if (ring.sub != null) ui.toggle(ring.sub) else ui.toggle(ring.task, ui.today) }
                Row(
                    Modifier.weight(1f).heightIn(min = 60.dp).clickable { ui.open(if (ring.sub != null) Page.Sub(ring.task.id, ring.sub.id) else Page.Details(ring.task.id)) }.padding(vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(Modifier.weight(1f)) {
                        Body(ring.title, lines = 2)
                        val day = shortDay(time.toLocalDate().toString(), ui.today)
                        val repeat = repeatText(ring.task.recurrence).takeIf { ring.sub == null && it.isNotEmpty() }
                        Small(
                            listOfNotNull(if (missed) "$day, ${clock(time)}" else day, repeat, ring.sub?.let { "In ${ring.task.title}" }).joinToString("  ·  "),
                            color = if (missed) pal.late else pal.muted,
                        )
                    }
                    if (!missed) Body(clock(time), Modifier.padding(horizontal = 12.dp))
                }
            }
            if (missed) Box(Modifier.padding(horizontal = 12.dp)) { AnswerButtons(ring) { ui.answer(ring, it) } }
            if (i != rows.lastIndex) Line()
        }
    }

/** Sub-tasks with their own day, when their task is not in the same list. */
private fun LazyListScope.subtasks(ui: Ui, rows: List<Ring>, lists: Map<String, TaskList>) {
    if (rows.isEmpty()) return
    item("subtasks") { GroupTitle("Sub-tasks, ${rows.size}") }
    itemsIndexed(rows, key = { _, r -> r.id }) { i, r ->
        Box(Modifier.animateItem().padding(horizontal = 12.dp).clip(groupShape(i == 0, i == rows.lastIndex)).background(pal.surface).padding(horizontal = 4.dp, vertical = 6.dp)) {
            SubtaskRow(ui, r.task, r.sub!!, pal.list(lists[r.task.listId]), parent = true)
        }
    }
}

@Composable
fun SearchPage(ui: Ui, data: Data) {
    var text by remember { mutableStateOf("") }
    val lists = remember(data) { data.lists.associateBy { it.id } }
    val focus = remember { FocusRequester() }
    LaunchedEffect(Unit) { focus.requestFocus() }
    val found = remember(data, text) {
        val q = text.trim()
        if (q.isEmpty()) emptyList()
        else data.tasks.filter { t -> t.title.contains(q, true) || t.note.contains(q, true) || t.subtasks.any { it.title.contains(q, true) } }.sortedBy { it.done }
    }
    Column {
        Row(Modifier.padding(start = 8.dp, end = 12.dp, top = 8.dp, bottom = 12.dp), verticalAlignment = Alignment.CenterVertically) {
            IconButton(Icons.Back, "Back") { ui.back() }
            BasicTextField(
                text, { text = it }, Modifier.weight(1f).clip(Round).background(pal.surface).padding(horizontal = 16.dp, vertical = 14.dp).focusRequester(focus),
                textStyle = TextStyle(pal.text, 16.sp), singleLine = true, cursorBrush = SolidColor(pal.accent),
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                decorationBox = { field -> Box { if (text.isEmpty()) Body("Search tasks and notes", color = pal.muted); field() } },
            )
        }
        LazyColumn(Modifier.fillMaxSize(), contentPadding = Room) {
            tasks(ui, found, lists)
            if (found.isEmpty() && text.isNotBlank()) item { Empty("Nothing found", "No task, note or sub-task has these words.") }
        }
    }
}
