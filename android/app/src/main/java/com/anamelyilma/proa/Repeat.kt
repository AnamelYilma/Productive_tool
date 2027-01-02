package com.anamelyilma.proa

import java.time.LocalDate
import java.time.LocalDateTime
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.temporal.ChronoUnit

// Ported from internal/model/task.go and internal/store/sqlite.go.

/**
 * Splits a repeat into its kind and chosen days: "weekly:1,3" is Monday and Wednesday (0 = Sunday),
 * "monthly:1,15" those days of the month. Without chosen days, the task's own date decides.
 */
fun repeatDays(recurrence: String): Pair<String, List<Int>> {
    val kind = recurrence.substringBefore(':')
    val allowed = when (kind) {
        NONE, DAILY, YEARLY -> IntRange.EMPTY
        WEEKLY -> 0..6
        MONTHLY -> 1..31
        else -> throw IllegalArgumentException("invalid recurrence $recurrence")
    }
    if (':' !in recurrence) return kind to emptyList()
    return kind to recurrence.substringAfter(':').split(',').map { text ->
        val day = text.toIntOrNull()
        require(day != null && day in allowed) { "invalid day $text in recurrence $recurrence" }
        day
    }
}

/** Whether date is one of the chosen days. A day that a month does not have falls on its last day. */
fun repeatsOn(kind: String, days: List<Int>, date: LocalDate): Boolean {
    if (kind == WEEKLY) return date.dayOfWeek.value % 7 in days
    val last = date.dayOfMonth == date.lengthOfMonth()
    return days.any { it == date.dayOfMonth || last && it > date.dayOfMonth }
}

/** The start and end of the first repeat after the task's own date that is not already in the past. */
fun nextDates(t: Task, today: String): Pair<String, String> {
    val start = requireNotNull(parseDay(t.startDate)) { "invalid start date ${t.startDate}" }
    val (kind, days) = repeatDays(t.recurrence)
    require(kind != NONE) { "the task does not repeat" }
    val day = t.aimedDay()
    val next = generateSequence(1L) { it + 1 }
        .map { i ->
            when {
                days.isNotEmpty() || kind == DAILY -> start.plusDays(i)
                kind == WEEKLY -> start.plusWeeks(i)
                kind == MONTHLY -> start.plusMonthsOnDay(i, day)
                else -> start.plusMonthsOnDay(12 * i, day)
            }
        }
        .first { (days.isEmpty() || repeatsOn(kind, days, it)) && it.toString() >= today }

    if (t.dateType != RANGE || t.endDate.isEmpty()) return next.toString() to ""
    val end = requireNotNull(parseDay(t.endDate)) { "invalid end date ${t.endDate}" }
    val span = ChronoUnit.DAYS.between(start, end).coerceAtLeast(0)
    return next.toString() to next.plusDays(span).toString()
}

/** The day of the month a repeating task aims for, even after a shorter month moved it earlier. */
fun Task.aimedDay(): Int = if (recurDay > 0) recurDay else parseDay(startDate)?.dayOfMonth ?: 0

private fun LocalDate.plusMonthsOnDay(months: Long, day: Int): LocalDate {
    val first = withDayOfMonth(1).plusMonths(months)
    return first.withDayOfMonth(minOf(day, first.lengthOfMonth()))
}

/** Moves a reminder by as many days as the task moved. "" when there is nothing valid to move. */
fun shiftReminder(reminderAt: String, oldStart: String, newStart: String): String {
    val old = parseDay(oldStart) ?: return ""
    val new = parseDay(newStart) ?: return ""
    val days = ChronoUnit.DAYS.between(old, new)
    runCatching { LocalDateTime.parse(reminderAt) }.getOrNull()?.let {
        return it.toLocalDate().plusDays(days).toString() + reminderAt.drop(10)
    }
    val time = runCatching { OffsetDateTime.parse(reminderAt) }.getOrNull() ?: return ""
    // A time in the phone's own zone keeps its clock time when the move crosses a daylight saving change.
    val zone = ZoneId.systemDefault()
    val zoned = if (zone.rules.getOffset(time.toInstant()) == time.offset) time.atZoneSameInstant(zone) else time.toZonedDateTime()
    return zoned.plusDays(days).truncatedTo(ChronoUnit.SECONDS).format(DateTimeFormatter.ISO_OFFSET_DATE_TIME)
}

private val weekdays = listOf(1 to "Mon", 2 to "Tue", 3 to "Wed", 4 to "Thu", 5 to "Fri", 6 to "Sat", 0 to "Sun")

fun repeatText(recurrence: String): String {
    val (kind, days) = runCatching { repeatDays(recurrence) }.getOrNull() ?: return recurrence // from a newer desktop
    return when (kind) {
        DAILY -> "Every day"
        WEEKLY -> if (days.isEmpty()) "Every week" else weekdays.filter { it.first in days }.joinToString { it.second }
        MONTHLY -> if (days.isEmpty()) "Every month" else "Monthly on " + days.distinct().sorted().joinToString()
        YEARLY -> "Every year"
        else -> ""
    }
}
