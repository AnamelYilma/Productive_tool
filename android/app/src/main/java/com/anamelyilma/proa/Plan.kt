package com.anamelyilma.proa

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.material3.TimePicker
import androidx.compose.material3.rememberTimePickerState
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.temporal.ChronoUnit

// What the pages of a task and of a sub-task share: dates, reminder, and the answer to a reminder.

val rings = listOf(10 to "Every 10 minutes", 30 to "Every 30 minutes", 60 to "Every hour", 180 to "Every 3 hours", 0 to "Only once")

fun againText(every: Int): String {
    val minutes = if (every == ASK_SETTINGS) Prefs.remindEvery else every
    return rings.firstOrNull { it.first == minutes }?.second ?: "Every $minutes minutes"
}

@Composable
fun Field(icon: ImageVector, tint: Color, name: String, value: String, last: Boolean = false, set: Boolean = true, menu: @Composable () -> Unit = {}, onClick: () -> Unit) = Box {
    Column {
        Row(Modifier.fillMaxWidth().clickable(role = Role.Button, onClick = onClick).heightIn(min = 54.dp).padding(horizontal = 16.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
            Icon(icon, null, Modifier.size(20.dp), tint)
            Body(name, Modifier.padding(start = 16.dp, end = 12.dp))
            Text(value, Modifier.weight(1f), if (set) pal.text else pal.muted, 15.sp, lineHeight = 20.sp, textAlign = TextAlign.End, fontWeight = if (set) FontWeight.Medium else null)
        }
        if (!last) Line()
    }
    Box(Modifier.align(Alignment.BottomEnd)) { menu() }
}

@Composable
fun Group(content: @Composable ColumnScope.() -> Unit) =
    Column(Modifier.padding(horizontal = 12.dp).fillMaxWidth().clip(Round).background(pal.surface), content = content)

@Composable
fun PlanKinds(ui: Ui, plan: Plan, onChange: ((Plan) -> Plan) -> Unit) =
    Choices(listOf("Day", "Deadline", "Range"), listOf(SPECIFIC, DEADLINE, RANGE).indexOf(plan.dateType), Modifier.padding(horizontal = 12.dp).padding(bottom = 12.dp)) { i ->
        onChange {
            when (i) {
                2 -> it.startDate.ifEmpty { ui.today }.let { d -> it.copy(dateType = RANGE, startDate = d, endDate = maxOf(it.endDate, d)) }
                else -> it.copy(dateType = if (i == 0) SPECIFIC else DEADLINE)
            }
        }
    }

@Composable
fun PlanFields(ui: Ui, plan: Plan, canClear: Boolean, last: Boolean = false, onChange: ((Plan) -> Plan) -> Unit) {
    var open by remember { mutableStateOf("") }
    val today = ui.now.toLocalDate()
    fun both(iso: String) = (parseDay(iso) ?: today).let { "${shortDay(iso, ui.today)}\n${if (Prefs.ethiopian) longDay(it) else ethDay(it)}" }

    Field(
        Icons.Calendar, pal.blue, when (plan.dateType) { RANGE -> "From"; DEADLINE -> "Due"; else -> "Date" },
        if (plan.startDate.isEmpty()) "No date" else both(plan.startDate), set = plan.startDate.isNotEmpty(),
    ) { open = "start" }
    if (plan.dateType == RANGE) Field(Icons.Calendar, pal.blue, "Until", both(plan.endDate)) { open = "end" }
    val time = parseReminder(plan.reminderAt)
    Field(
        Icons.Bell, pal.purple, "Remind me",
        if (time == null) "No" else {
            val day = time.toLocalDate().toString()
            (if (day == plan.startDate) "" else shortDay(day, ui.today) + ", ") + clock(time) + "\n" + againText(plan.remindEvery)
        },
        last, time != null,
    ) { open = "reminder" }

    when (open) {
        "start" -> DayPicker(plan.startDate, today, plan.dateType != RANGE && canClear, { open = "" }) { d ->
            onChange {
                if (it.dateType == RANGE) { // the whole range moves
                    val length = ChronoUnit.DAYS.between(parseDay(it.startDate), parseDay(it.endDate))
                    it.copy(startDate = d, endDate = parseDay(d)!!.plusDays(length).toString())
                } else it.copy(startDate = d)
            }
        }
        "end" -> DayPicker(plan.endDate, today, false, { open = "" }) { d -> onChange { if (d < it.startDate) it.copy(startDate = d, endDate = d) else it.copy(endDate = d) } }
        "reminder" -> ReminderDialog(plan.reminderAt, plan.remindEvery, plan.startDate, ui, { open = "" }) { at, every ->
            onChange { it.copy(reminderAt = at, remindEvery = every) }
            if (at.isNotEmpty()) ui.reminderSet()
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ReminderDialog(now: String, every: Int, taskDay: String, ui: Ui, onClose: () -> Unit, onSet: (String, Int) -> Unit) {
    val old = parseReminder(now)
    val start = old ?: ui.now.plusHours(1).withMinute(0)
    var day by remember { mutableStateOf(old?.toLocalDate()?.toString() ?: taskDay.ifEmpty { start.toLocalDate().toString() }) }
    var again by remember { mutableIntStateOf(every) }
    var open by remember { mutableStateOf("") }
    val clock = rememberTimePickerState(start.hour, start.minute, hours24)
    val at = LocalDateTime.of(parseDay(day)!!, LocalTime.of(clock.hour, clock.minute))
    val past = at <= ui.now

    val due = parseDay(taskDay)
    val before = listOf(0 to "On the day", 1 to "1 day before", 2 to "2 days before", 7 to "1 week before")
    val lead = if (due == null) null else before.firstOrNull { due.minusDays(it.first.toLong()).toString() == day }?.second

    Panel(onClose) {
        Group {
            Field(Icons.Calendar, pal.blue, "Day", listOfNotNull(lead, shortDay(day, ui.today)).joinToString("\n"), menu = {
                DropdownMenu(open == "day", { open = "" }) {
                    if (due != null) for ((days, name) in before) DropdownMenuItem({ Body(name) }, { day = due.minusDays(days.toLong()).toString(); open = "" })
                    DropdownMenuItem({ Body("Pick a day") }, { open = "pick" })
                }
            }) { open = if (due == null) "pick" else "day" }
            Field(Icons.Repeat, pal.accent, "Until I say yes", againText(again), last = true, menu = {
                DropdownMenu(open == "again", { open = "" }) {
                    for ((minutes, name) in rings) DropdownMenuItem({ Body(name) }, { again = minutes; open = "" })
                }
            }) { open = "again" }
        }
        Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp).padding(top = 16.dp), horizontalAlignment = Alignment.CenterHorizontally) {
            TimePicker(clock)
            if (past) Small("This time has passed", color = pal.late)
        }
        Row(Modifier.padding(horizontal = 8.dp)) {
            if (old != null) TextButton("Remove") { onClose(); onSet("", ASK_SETTINGS) }
            Spacer(Modifier.weight(1f))
            TextButton("Cancel", pal.muted, onClose)
            TextButton("Set", if (past) pal.muted else pal.accent) { if (!past) { onClose(); onSet(reminderText(at), again) } }
        }
    }
    if (open == "pick") DayPicker(day, ui.now.toLocalDate(), false, { open = "" }) { day = it }
}

val laters = listOf(5, 10, 30, 60, 180, 240)

fun minutesText(minutes: Int) = when {
    minutes < 60 -> "$minutes minutes"
    minutes == 60 -> "1 hour"
    else -> "${minutes / 60} hours"
}

/** "Yes, I remember" or "Later". How long later is depends on how early the reminder is; another time can be picked. */
@Composable
fun AnswerButtons(ring: Ring, onAnswer: (Int?) -> Unit) = Column(Modifier.fillMaxWidth()) {
    var open by remember { mutableStateOf(false) }
    val later = Prefs.later(ring)
    Row(Modifier.height(IntrinsicSize.Min), Arrangement.spacedBy(8.dp)) {
        Box(
            Modifier.weight(1f).fillMaxHeight().heightIn(min = 52.dp).clip(Round).background(pal.accent).clickable(role = Role.Button) { onAnswer(null) }.padding(8.dp), Alignment.Center,
        ) { Text("Yes, I remember", color = pal.onAccent, fontSize = 15.sp, fontWeight = FontWeight.Medium, textAlign = TextAlign.Center) }
        Column(
            Modifier.weight(1f).fillMaxHeight().heightIn(min = 52.dp).clip(Round).background(pal.line).clickable(role = Role.Button) { onAnswer(later) }.padding(8.dp),
            Arrangement.Center, Alignment.CenterHorizontally,
        ) {
            Text("Later", color = pal.text, fontSize = 15.sp, fontWeight = FontWeight.Medium)
            Small("in ${minutesText(later)}", color = pal.text)
        }
    }
    Box(Modifier.align(Alignment.End)) {
        TextButton("Another time") { open = true }
        DropdownMenu(open, { open = false }) { for (m in laters) DropdownMenuItem({ Body("In ${minutesText(m)}") }, { open = false; onAnswer(m) }) }
    }
}

/** The question of a reminder that rang, until it is answered. */
@Composable
fun Answer(ui: Ui, ring: Ring) {
    if (!ring.waiting) return
    Column(Modifier.padding(horizontal = 12.dp).padding(bottom = 12.dp).fillMaxWidth().clip(Round).background(pal.surface).padding(start = 12.dp, top = 14.dp, end = 12.dp)) {
        Body("Do you remember this?", Modifier.padding(start = 4.dp, bottom = 12.dp), weight = FontWeight.Medium)
        AnswerButtons(ring) { ui.answer(ring, it) }
    }
}

@Composable
fun SubtaskPage(ui: Ui, data: Data, page: Page.Sub) {
    val task = data.tasks.find { it.id == page.task }
    val found = task?.subtasks?.find { it.id == page.id }
    var kept by remember { mutableStateOf(if (task != null && found != null) Ring(task, found) else null) } // still drawn while it slides away
    if (task != null && found != null) kept = Ring(task, found)
    val ring = kept.takeIf { found != null || ui.pages.lastOrNull() != page }
    val s = ring?.sub
    if (ring == null || s == null) {
        Column { BackBar(ui); Empty("This sub-task is gone", "It or its task was deleted.") }
        return
    }
    val color = pal.list(data.lists.find { it.id == ring.task.listId })
    fun edit(change: (Subtask) -> Subtask) = Store.change<Unit> { editSubtask(s.id, change) }

    Column {
        BackBar(ui) { IconButton(Icons.Trash, "Delete sub-task") { ui.back(); ui.delete(s) } }
        Column(Modifier.verticalScroll(rememberScrollState()).padding(bottom = 120.dp)) {
            Row(Modifier.padding(start = 8.dp, end = 16.dp)) {
                Circle(s.done, color, if (s.done) "Reopen" else "Finish", 24) { ui.toggle(s) }
                EditText(s.title, "Title", Modifier.weight(1f).padding(top = 9.dp), TextStyle(fontSize = 22.sp, lineHeight = 29.sp, fontWeight = FontWeight.SemiBold), oneLine = false) { text ->
                    if (text.isNotBlank()) edit { it.copy(title = text.replace('\n', ' ')) }
                }
            }
            Row(
                Modifier.padding(start = 44.dp, bottom = 8.dp).clip(Round).clickable(onClickLabel = "Open the task") {
                    if (ui.pages.getOrNull(ui.pages.lastIndex - 1) == Page.Details(ring.task.id)) ui.back() else ui.open(Page.Details(ring.task.id))
                }.padding(horizontal = 12.dp).heightIn(min = 44.dp), verticalAlignment = Alignment.CenterVertically,
            ) { Small("In ${ring.task.title}", color = color, weight = FontWeight.Medium) }
            Answer(ui, ring)
            PlanKinds(ui, s.plan) { change -> edit { it.with(change(it.plan)) } }
            Group { PlanFields(ui, s.plan, true, last = true) { change -> edit { it.with(change(it.plan)) } } }
            GroupTitle("Note", modifier = Modifier.padding(top = 8.dp))
            Group {
                EditText(s.note, "Write a note", Modifier.fillMaxWidth().heightIn(min = 140.dp).padding(16.dp), TextStyle(fontSize = 16.sp, lineHeight = 23.sp), oneLine = false, lists = true) { text ->
                    edit { it.copy(note = text) }
                }
            }
        }
    }
}
