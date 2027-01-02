package com.anamelyilma.proa

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import kotlinx.coroutines.launch
import java.time.LocalDate
import java.time.YearMonth
import java.time.format.TextStyle
import java.util.Locale

/** A month of either calendar, counted from year 0, so that months can be added. */
data class Month(val ethiopian: Boolean, val index: Int) {
    private val size = if (ethiopian) 13 else 12
    private val year = index / size
    private val month = index % size + 1

    val days: List<LocalDate> = (if (ethiopian) EthDate(year, month, 1).toGregorian() else LocalDate.of(year, month, 1)).let { first ->
        List(if (ethiopian) ethDaysInMonth(year, month) else YearMonth.of(year, month).lengthOfMonth()) { first.plusDays(it.toLong()) }
    }
    val name: String get() = if (ethiopian) "${ETH_MONTHS[month - 1]} $year" else "${monthName(days.first())} $year"

    val amharic: String get() = ETH_MONTHS_AM[month - 1]

    /** The months of the other calendar in it: "Tahsas, Tir 2019" */
    val other: String get() {
        val (a, b) = days.first() to days.last()
        if (ethiopian) return ETH_MONTHS_AM[month - 1] + "  ·  " + listOf(monthName(a), monthName(b)).distinct().joinToString(" and ") + " ${b.year}"
        val (c, d) = a.toEthiopian() to b.toEthiopian()
        return (c.month..(if (d.month < c.month) 13 else d.month)).plus(d.month).distinct().joinToString(", ") { ETH_MONTHS[it - 1] } + " ${d.year}"
    }

    private fun monthName(day: LocalDate) = day.month.getDisplayName(TextStyle.FULL, Locale.ENGLISH)

    companion object {
        fun of(day: LocalDate, ethiopian: Boolean) =
            if (ethiopian) day.toEthiopian().let { Month(true, it.year * 13 + it.month - 1) } else Month(false, day.year * 12 + day.monthValue - 1)
    }
}

private const val PAGES = 2400 // a hundred years each way

@Composable
fun MonthPager(start: LocalDate, today: LocalDate, big: Boolean, marks: (LocalDate) -> List<Color>, chosen: LocalDate?, head: @Composable (Month, go: (Int) -> Unit, home: () -> Unit) -> Unit, onDay: (LocalDate) -> Unit) {
    key(Prefs.ethiopian) {
        val base = remember { Month.of(start, Prefs.ethiopian) }
        val state = rememberPagerState(PAGES / 2) { PAGES }
        val scope = rememberCoroutineScope()
        val month = remember(state.currentPage) { Month(base.ethiopian, base.index + state.currentPage - PAGES / 2) }
        head(month, { scope.launch { state.animateScrollToPage(state.currentPage + it) } }, {
            scope.launch { state.scrollToPage(PAGES / 2 + Month.of(today, base.ethiopian).index - base.index) }
        })
        Row(Modifier.padding(horizontal = 12.dp).clearAndSetSemantics {}) {
            for (i in 0..6) Text(
                "SMTWTFS"[(i + Prefs.weekStart) % 7].toString(), Modifier.weight(1f).padding(vertical = 6.dp), pal.muted, 13.sp,
                textAlign = androidx.compose.ui.text.style.TextAlign.Center,
            )
        }
        HorizontalPager(state, Modifier.fillMaxWidth(), verticalAlignment = Alignment.Top) { page ->
            val shown = remember(page) { Month(base.ethiopian, base.index + page - PAGES / 2) }
            MonthGrid(shown, today, big, marks, chosen, onDay)
        }
    }
}

@Composable
private fun MonthGrid(month: Month, today: LocalDate, big: Boolean, marks: (LocalDate) -> List<Color>, chosen: LocalDate?, onDay: (LocalDate) -> Unit) {
    val before = (month.days.first().dayOfWeek.value % 7 - Prefs.weekStart + 7) % 7
    Column(Modifier.padding(horizontal = 12.dp).fillMaxWidth().clip(Round).background(pal.surface).padding(4.dp)) {
        for (week in 0 until (before + month.days.size + 6) / 7) Row(Modifier.height(IntrinsicSize.Min)) {
            for (i in 0..6) {
                val day = month.days.getOrNull(week * 7 + i - before)
                if (day == null) Spacer(Modifier.weight(1f))
                else DayCell(day, month.ethiopian, day == today, day == chosen, big, marks(day), Modifier.weight(1f)) { onDay(day) }
            }
        }
    }
}

@Composable
private fun DayCell(day: LocalDate, ethiopian: Boolean, now: Boolean, chosen: Boolean, big: Boolean, marks: List<Color>, modifier: Modifier, onClick: () -> Unit) {
    val eth = day.toEthiopian()
    val ink = if (now) pal.onAccent else pal.text
    val label = (if (Prefs.both || !ethiopian) longDay(day) else "") + (if (Prefs.both) ", " else "") + (if (Prefs.both || ethiopian) ethDay(day) else "") + if (marks.isEmpty()) "" else ", has tasks"
    Column(
        modifier.fillMaxHeight().heightIn(min = if (big) 66.dp else 48.dp).padding(1.dp).clip(RoundedCornerShape(12.dp))
            .background(if (now) pal.accent else if (chosen) pal.line else Color.Transparent)
            .clickable(onClick = onClick).clearAndSetSemantics { contentDescription = label; onClick { onClick(); true } }.padding(vertical = 6.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Text("${if (ethiopian) eth.day else day.dayOfMonth}", color = ink, fontSize = 17.sp, lineHeight = 21.sp, fontWeight = if (now) FontWeight.SemiBold else null)
        if (Prefs.both) Text("${if (ethiopian) day.dayOfMonth else eth.day}", color = if (now) pal.onAccent else pal.muted, fontSize = 12.sp, lineHeight = 15.sp)
        if (marks.isNotEmpty()) Row(Modifier.padding(top = 5.dp), Arrangement.spacedBy(3.dp)) {
            for (c in marks.take(3)) Box(Modifier.size(6.dp).background(if (now) pal.onAccent else c, CircleShape))
        }
    }
}

@Composable
fun CalendarPage(ui: Ui, data: Data) {
    val p = pal
    val lists = remember(data) { data.lists.associateBy { it.id } }
    val marks = remember(data, p) {
        val days = HashMap<LocalDate, MutableSet<Color>>()
        for (t in data.tasks) {
            if (t.done) continue
            for (plan in listOf(t.plan) + t.subtasks.filter { !it.done }.map { it.plan }) {
                val from = parseDay(plan.startDate) ?: continue
                val to = (if (plan.dateType == RANGE) parseDay(plan.endDate) else null) ?: from
                var d = from
                while (d <= to && d < from.plusYears(2)) { // shortcut: a longer range shows no dots after two years
                    days.getOrPut(d) { LinkedHashSet() }.add(p.list(lists[t.listId]))
                    d = d.plusDays(1)
                }
            }
        }
        days.mapValues { it.value.toList() }
    }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(bottom = 180.dp)) {
        val today = ui.now.toLocalDate()
        MonthPager(today, today, true, { marks[it].orEmpty() }, null, { month, go, home ->
            PageTitle(month.name, if (Prefs.both) month.other else if (month.ethiopian) month.amharic else "") {
                IconButton(Icons.Search, "Search") { ui.open(Page.Search) }
                IconButton(Icons.Settings, "Settings") { ui.open(Page.Settings) }
            }
            Choices(listOf("Gregorian", "Ethiopian"), if (Prefs.ethiopian) 1 else 0, Modifier.padding(horizontal = 12.dp)) { Prefs.ethiopian(it == 1) }
            Row(Modifier.padding(horizontal = 8.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                IconButton(Icons.Left, "Month before") { go(-1) }
                Box(Modifier.weight(1f), Alignment.Center) { if (month != Month.of(today, month.ethiopian)) TextButton("Back to today", onClick = home) }
                IconButton(Icons.Right, "Next month") { go(1) }
            }
        }) { ui.open(Page.Day(it.toString())) }
    }
}

@Composable
fun Panel(onClose: () -> Unit, content: @Composable ColumnScope.() -> Unit) = Dialog(onClose) {
    Column(Modifier.clip(RoundedCornerShape(24.dp)).background(pal.bg).verticalScroll(rememberScrollState()).padding(vertical = 12.dp), content = content)
}

/** Picks a day in the user's calendar. The other one is always shown too. */
@Composable
fun DayPicker(now: String, today: LocalDate, clear: Boolean, onClose: () -> Unit, title: String = "", onRange: (() -> Unit)? = null, onPick: (String) -> Unit) = Panel(onClose) {
    if (title.isNotEmpty()) Body(title, Modifier.padding(start = 20.dp, top = 4.dp, bottom = 4.dp), weight = FontWeight.Medium)
    fun pick(day: String) { onClose(); onPick(day) }
    MonthPager(parseDay(now) ?: today, today, false, { emptyList() }, parseDay(now), { month, go, _ ->
        Row(Modifier.padding(horizontal = 4.dp), verticalAlignment = Alignment.CenterVertically) {
            IconButton(Icons.Left, "Month before") { go(-1) }
            Column(Modifier.weight(1f), horizontalAlignment = Alignment.CenterHorizontally) { Body(month.name, weight = FontWeight.Medium); if (Prefs.both) Small(month.other) }
            IconButton(Icons.Right, "Next month") { go(1) }
        }
    }) { pick(it.toString()) }
    Row(Modifier.padding(horizontal = 8.dp).padding(top = 8.dp)) {
        TextButton("Today") { pick(today.toString()) }
        TextButton("Tomorrow") { pick(today.plusDays(1).toString()) }
        Spacer(Modifier.weight(1f))
        if (onRange != null) TextButton("Until…", onClick = onRange)
        if (clear) TextButton("No date") { pick("") }
    }
}
