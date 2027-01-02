package com.anamelyilma.proa

import java.time.LocalDate
import java.time.LocalDateTime
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter
import java.time.temporal.ChronoUnit

// The same fields, texts and rules as internal/model/task.go on the desktop, so both can share one database later.
// Dates are Gregorian YYYY-MM-DD texts; "" means no date.

data class Task(
    val id: String,
    val title: String,
    val note: String = "",
    val dateType: String = SPECIFIC,
    val startDate: String = "",
    val endDate: String = "",
    val done: Boolean = false,
    val completedAt: String = "",
    val priority: String = MEDIUM,
    val recurrence: String = NONE,
    val reminderAt: String = "",
    val reminderSent: Boolean = false,
    val sortOrder: Int = 0,
    val parentRecurId: String = "",
    val listId: String = "",
    val recurDay: Int = 0,
    val createdAt: String = "",
    val updatedAt: String = "",
    val remindEvery: Int = ASK_SETTINGS,
    val ringAt: String = "",
    val subtasks: List<Subtask> = emptyList(),
) {
    val plan get() = Plan(dateType, startDate, endDate, reminderAt, remindEvery)
    fun with(p: Plan) = copy(dateType = p.dateType, startDate = p.startDate, endDate = p.endDate, reminderAt = p.reminderAt, remindEvery = p.remindEvery)

    /** The last day of the task, or "" without a date. */
    val lastDay: String get() = endDate.ifEmpty { startDate }

    fun isLate(today: String) = !done && lastDay.isNotEmpty() && lastDay < today

    fun isOn(day: String) = startDate.isNotEmpty() && if (dateType == RANGE) day in startDate..endDate else day == startDate
}

data class Subtask(
    val id: String,
    val taskId: String,
    val title: String,
    val done: Boolean = false,
    val sortOrder: Int = 0,
    val createdAt: String = "",
    val updatedAt: String = "",
    // The desktop has none of these yet. It leaves them out of a backup and ignores them in one.
    val note: String = "",
    val dateType: String = SPECIFIC,
    val startDate: String = "",
    val endDate: String = "",
    val reminderAt: String = "",
    val reminderSent: Boolean = false,
    val remindEvery: Int = ASK_SETTINGS,
    val ringAt: String = "",
) {
    val plan get() = Plan(dateType, startDate, endDate, reminderAt, remindEvery)
    fun with(p: Plan) = copy(dateType = p.dateType, startDate = p.startDate, endDate = p.endDate, reminderAt = p.reminderAt, remindEvery = p.remindEvery)
    val lastDay: String get() = endDate.ifEmpty { startDate }
    fun isLate(today: String) = !done && lastDay.isNotEmpty() && lastDay < today
    fun isOn(day: String) = startDate.isNotEmpty() && if (dateType == RANGE) day in startDate..endDate else day == startDate
}

/** When something is, and when to remind of it: the part that tasks and sub-tasks share. */
data class Plan(val dateType: String, val startDate: String, val endDate: String, val reminderAt: String, val remindEvery: Int) {
    fun checked(): Plan {
        val p = if (dateType == RANGE) this else copy(endDate = "")
        require(p.dateType in listOf(SPECIFIC, DEADLINE, RANGE)) { "invalid date type $dateType" }
        require(p.startDate.isEmpty() && p.dateType != RANGE || parseDay(p.startDate) != null) { "invalid start date $startDate" }
        if (p.dateType == RANGE) require(parseDay(p.endDate) != null && p.endDate >= p.startDate) { "invalid end date $endDate" }
        require(p.reminderAt.isEmpty() || parseReminder(p.reminderAt) != null) { "invalid reminder $reminderAt" }
        return p
    }
}

/** Something to remind of: a task, or one of its sub-tasks. */
data class Ring(val task: Task, val sub: Subtask? = null) {
    val id get() = sub?.id ?: task.id
    val title get() = sub?.title ?: task.title
    val at: LocalDateTime? get() = parseReminder(sub?.reminderAt ?: task.reminderAt)
    val every get() = sub?.remindEvery ?: task.remindEvery
    private val sent get() = sub?.reminderSent ?: task.reminderSent
    private val ringAt get() = sub?.ringAt ?: task.ringAt

    /** It rang, and waits for the answer. "Later" is an answer: then it only waits for its new time. */
    val waiting get() = sent && ringAt.isNotEmpty()

    /** When it rings next: the time of "later", or again because there was no answer, or its own time. null when it is settled. */
    val next: LocalDateTime? get() = parseReminder(ringAt) ?: at.takeIf { !sent }
    /** It rings a day or more before the day it is about, so there is time. */
    val early: Boolean get() {
        val day = sub?.startDate?.ifEmpty { null } ?: task.startDate
        return day.isNotEmpty() && at?.toLocalDate()?.toString()?.let { it < day } == true
    }
}

data class TaskList(
    val id: String,
    val name: String,
    val sortOrder: Int = 0,
    val createdAt: String = "",
    val updatedAt: String = "",
)

/** Everything that is not deleted. */
data class Data(val tasks: List<Task> = emptyList(), val lists: List<TaskList> = emptyList()) {
    /** Every open reminder. */
    val rings: List<Ring> by lazy {
        tasks.filter { !it.done }.flatMap { t -> listOf(Ring(t)) + t.subtasks.filter { !it.done }.map { Ring(t, it) } }.filter { it.at != null }
    }
}

/** remindEvery: minutes between rings until the answer, 0 for a single ring, or as the settings say. */
const val ASK_SETTINGS = -1

/** ringAt of a reminder that waits for an answer without ringing again. */
const val NO_MORE_RINGS = "9999-12-31T00:00"

const val SPECIFIC = "specific"
const val DEADLINE = "deadline"
const val RANGE = "range"

const val LOW = "low"
const val MEDIUM = "medium"
const val HIGH = "high"

const val NONE = "none"
const val DAILY = "daily"
const val WEEKLY = "weekly"
const val MONTHLY = "monthly"
const val YEARLY = "yearly"

private val localMinute = DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm")

/** The current time as the desktop writes it: RFC3339 in UTC, whole seconds. */
fun nowUtc(): String = OffsetDateTime.now(ZoneOffset.UTC).truncatedTo(ChronoUnit.SECONDS).format(DateTimeFormatter.ISO_OFFSET_DATE_TIME)

/** Reads a date, or null when it is not a real YYYY-MM-DD day. */
fun parseDay(iso: String): LocalDate? = if (iso.length != 10) null else runCatching { LocalDate.parse(iso) }.getOrNull()

/** A reminder is either an RFC3339 time or a local YYYY-MM-DDTHH:MM[:SS]. */
fun parseReminder(raw: String): LocalDateTime? =
    runCatching { LocalDateTime.parse(raw) }.getOrNull()
        ?: runCatching { OffsetDateTime.parse(raw).atZoneSameInstant(ZoneId.systemDefault()).toLocalDateTime() }.getOrNull()

fun reminderText(time: LocalDateTime): String = time.format(localMinute)

/** Trims the task and checks it by the desktop's rules. Throws IllegalArgumentException when it cannot be saved. */
fun Task.checked(): Task {
    val t = with(plan.checked()).copy(title = title.trim(), note = note.trim())
    require(t.title.isNotEmpty()) { "title is required" }
    require(t.priority in listOf(LOW, MEDIUM, HIGH)) { "invalid priority ${t.priority}" }
    repeatDays(t.recurrence)
    return t
}
