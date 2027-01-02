package com.anamelyilma.proa

import java.time.LocalDate
import java.time.LocalDateTime
import java.time.format.DateTimeFormatter
import java.time.temporal.ChronoUnit
import java.util.Locale

private val dayMonth = DateTimeFormatter.ofPattern("EEE d MMM", Locale.ENGLISH)
private val dayMonthYear = DateTimeFormatter.ofPattern("d MMM yyyy", Locale.ENGLISH)
private val longDay = DateTimeFormatter.ofPattern("EEEE d MMMM", Locale.ENGLISH)
private val clock12 = DateTimeFormatter.ofPattern("h:mm a", Locale.ENGLISH)
private val clock24 = DateTimeFormatter.ofPattern("HH:mm", Locale.ENGLISH)

fun longDay(day: LocalDate): String = day.format(longDay)

/** "Tahsas 24" */
fun ethDay(day: LocalDate): String = day.toEthiopian().let { "${ETH_MONTHS[it.month - 1]} ${it.day}" }

/** "ታኅሣሥ 24, 2019" */
fun ethDayAmharic(day: LocalDate): String = day.toEthiopian().let { "${ETH_MONTHS_AM[it.month - 1]} ${it.day}, ${it.year}" }

/** The day in both calendars, or only in the chosen one. */
fun fullDay(day: LocalDate): String = listOfNotNull(
    longDay(day).takeIf { Prefs.both || !Prefs.ethiopian }, ethDayAmharic(day).takeIf { Prefs.both || Prefs.ethiopian },
).joinToString("  ·  ")

/** A short date in the calendar the user chose. */
fun shortDay(iso: String, today: String): String {
    val day = parseDay(iso) ?: return "No date"
    val now = parseDay(today)!!
    val days = ChronoUnit.DAYS.between(now, day)
    return when (days) {
        0L -> "Today"
        1L -> "Tomorrow"
        -1L -> "Yesterday"
        else -> when {
            Prefs.ethiopian -> ethDay(day) + if (day.toEthiopian().year == now.toEthiopian().year) "" else ", ${day.toEthiopian().year}"
            day.year == now.year || days in -180..180 -> day.format(dayMonth)
            else -> day.format(dayMonthYear)
        }
    }
}

/** Whether the phone shows 24 hours. Asked once per visit: asking for every row is slow. */
var hours24 = false

fun clock(time: LocalDateTime): String = time.format(if (hours24) clock24 else clock12)

/** "Today" for one day, "Mon 4 Jan to Thu 7 Jan" for a range, "Due Tomorrow" for a deadline. */
fun Task.dateText(today: String): String = planText(plan, today)

fun planText(p: Plan, today: String): String = with(p) { when {
    startDate.isEmpty() -> "No date"
    dateType == RANGE && endDate != startDate -> shortDay(startDate, today) + " to " + shortDay(endDate, today)
    dateType == DEADLINE -> "Due " + shortDay(startDate, today).replaceFirstChar { if (it in "TY") it.lowercaseChar() else it }
    else -> shortDay(startDate, today)
} }
