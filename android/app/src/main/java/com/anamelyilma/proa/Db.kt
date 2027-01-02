package com.anamelyilma.proa

import android.content.ContentValues
import android.content.Context
import android.database.Cursor
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper
import org.json.JSONObject
import java.io.File
import java.time.LocalDateTime
import java.time.OffsetDateTime
import java.time.ZoneOffset
import java.time.temporal.ChronoUnit
import java.util.UUID

/**
 * The tasks on this phone, in the same tables as the desktop's internal/store/sqlite.go.
 * Changed rows get dirty = 1 and deleted ones keep their row with deleted_at, as sync will need.
 * All calls come from the one thread of Store.
 */
class Db(context: Context, name: String = "proa.db") : SQLiteOpenHelper(
    context, name, null, 3,
    // Android's own handler deletes a damaged file. Keep it: it may still be repaired.
    { broken ->
        val file = File(broken.path)
        runCatching { broken.close() }
        file.renameTo(File(file.path + ".damaged-" + System.currentTimeMillis()))
    },
) {
    override fun onConfigure(db: SQLiteDatabase) = db.setForeignKeyConstraintsEnabled(true)

    override fun onCreate(db: SQLiteDatabase) {
        db.execSQL(
            """CREATE TABLE tasks (
            id TEXT PRIMARY KEY, title TEXT NOT NULL, note TEXT NOT NULL DEFAULT '',
            date_type TEXT NOT NULL DEFAULT 'specific', start_date TEXT NOT NULL, end_date TEXT NOT NULL DEFAULT '',
            done INTEGER NOT NULL DEFAULT 0, completed_at TEXT NOT NULL DEFAULT '',
            priority TEXT NOT NULL DEFAULT 'medium', recurrence TEXT NOT NULL DEFAULT 'none',
            reminder_at TEXT NOT NULL DEFAULT '', reminder_sent INTEGER NOT NULL DEFAULT 0,
            sort_order INTEGER NOT NULL DEFAULT 0, parent_recur_id TEXT NOT NULL DEFAULT '',
            list_id TEXT NOT NULL DEFAULT '', recur_day INTEGER NOT NULL DEFAULT 0,
            created_at TEXT NOT NULL, updated_at TEXT NOT NULL, deleted_at TEXT NOT NULL DEFAULT '',
            dirty INTEGER NOT NULL DEFAULT 1)""",
        )
        db.execSQL(
            """CREATE TABLE subtasks (
            id TEXT PRIMARY KEY, task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
            title TEXT NOT NULL, done INTEGER NOT NULL DEFAULT 0, sort_order INTEGER NOT NULL DEFAULT 0,
            created_at TEXT NOT NULL, updated_at TEXT NOT NULL, deleted_at TEXT NOT NULL DEFAULT '',
            dirty INTEGER NOT NULL DEFAULT 1)""",
        )
        db.execSQL("CREATE INDEX idx_subtasks_task_id ON subtasks(task_id)")
        addReminderColumns(db)
        db.execSQL(
            """CREATE TABLE lists (
            id TEXT PRIMARY KEY, name TEXT NOT NULL, sort_order INTEGER NOT NULL DEFAULT 0,
            created_at TEXT NOT NULL, updated_at TEXT NOT NULL, deleted_at TEXT NOT NULL DEFAULT '',
            dirty INTEGER NOT NULL DEFAULT 1)""",
        )
        addSync(db)
    }

    // A later version adds its columns here, step by step. It must never drop a table: these are the user's tasks.
    override fun onUpgrade(db: SQLiteDatabase, old: Int, new: Int) {
        if (old < 2) addReminderColumns(db)
        if (old < 3) addSync(db)
    }

    /** Version 3: base is a row as it was after the last sync, and meta says what that sync has seen. */
    private fun addSync(db: SQLiteDatabase) {
        for (t in cloudTables) db.execSQL("ALTER TABLE ${t.name} ADD COLUMN base TEXT NOT NULL DEFAULT ''")
        db.execSQL("CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)")
    }

    /** Version 2: reminders that ring until they are answered, and sub-tasks with a note, dates and a reminder. */
    private fun addReminderColumns(db: SQLiteDatabase) {
        for (table in listOf("tasks", "subtasks")) {
            db.execSQL("ALTER TABLE $table ADD COLUMN remind_every INTEGER NOT NULL DEFAULT -1")
            db.execSQL("ALTER TABLE $table ADD COLUMN ring_at TEXT NOT NULL DEFAULT ''")
        }
        for (column in listOf("note", "start_date", "end_date", "reminder_at")) db.execSQL("ALTER TABLE subtasks ADD COLUMN $column TEXT NOT NULL DEFAULT ''")
        db.execSQL("ALTER TABLE subtasks ADD COLUMN date_type TEXT NOT NULL DEFAULT 'specific'")
        db.execSQL("ALTER TABLE subtasks ADD COLUMN reminder_sent INTEGER NOT NULL DEFAULT 0")
    }

    fun load(): Data {
        val subtasks = rows("SELECT * FROM subtasks WHERE deleted_at = '' ORDER BY sort_order, created_at") { subtask() }.groupBy { it.taskId }
        val tasks = rows("SELECT * FROM tasks WHERE deleted_at = '' ORDER BY sort_order, created_at") { task() }
            .map { t -> subtasks[t.id]?.let { t.copy(subtasks = it) } ?: t }
        val lists = rows("SELECT * FROM lists WHERE deleted_at = '' ORDER BY sort_order, created_at") {
            TaskList(text("id"), text("name"), int("sort_order"), text("created_at"), text("updated_at"))
        }
        return Data(tasks, lists)
    }

    fun task(id: String): Task? = rows("SELECT * FROM tasks WHERE id = ? AND deleted_at = ''", id) { task() }.firstOrNull()
        ?.copy(subtasks = rows("SELECT * FROM subtasks WHERE task_id = ? AND deleted_at = '' ORDER BY sort_order, created_at", id) { subtask() })

    fun add(task: Task): Task {
        val now = nowUtc()
        val t = task.checked().copy(
            id = UUID.randomUUID().toString(), sortOrder = nextOrder("tasks"),
            listId = task.listId.takeIf { it.isEmpty() || hasList(it) } ?: "", createdAt = now, updatedAt = now,
        )
        writableDatabase.insertOrThrow("tasks", null, t.values())
        return t
    }

    /** Changes the saved task, not an older copy of it, so two quick edits never undo each other. */
    fun edit(id: String, change: (Task) -> Task) {
        val old = task(id) ?: return
        var t = change(old).checked()
        if (t == old) return
        if (t.startDate != old.startDate) {
            t = t.copy(recurDay = 0)
            if (t.reminderAt == old.reminderAt) { // a reminder moves with its task
                val moved = shiftReminder(old.reminderAt, old.startDate, t.startDate)
                if (moved.isNotEmpty()) t = t.copy(reminderAt = moved)
            }
        }
        if (t.reminderAt != old.reminderAt) t = t.copy(reminderSent = false, ringAt = "")
        if (t.listId.isNotEmpty() && !hasList(t.listId)) t = t.copy(listId = "")
        put(t)
    }

    /** Writes the task as it is; used for edits and to undo them. */
    fun put(t: Task) = update("tasks", t.id, t.copy(updatedAt = nowUtc()).values())

    /** Finishes or reopens a task. Finishing a repeating one returns the id of the next one it made. */
    fun toggle(id: String, today: String): String? = transaction {
        val old = task(id) ?: return@transaction null
        val now = nowUtc()
        put(old.copy(done = !old.done, completedAt = if (old.done) "" else now, ringAt = ""))
        if (old.done || old.recurrence == NONE || old.startDate.isEmpty()) return@transaction null

        val (start, end) = nextDates(old, today)
        val root = old.parentRecurId.ifEmpty { old.id }
        if (rows("SELECT id FROM tasks WHERE parent_recur_id = ? AND start_date = ? AND done = 0 AND deleted_at = ''", root, start) { 1 }.isNotEmpty())
            return@transaction null
        val next = old.copy(
            id = UUID.randomUUID().toString(), startDate = start, endDate = end, done = false, completedAt = "",
            reminderAt = shiftReminder(old.reminderAt, old.startDate, start), reminderSent = false, ringAt = "",
            sortOrder = nextOrder("tasks"), parentRecurId = root, recurDay = old.aimedDay(), createdAt = now, updatedAt = now,
        )
        writableDatabase.insertOrThrow("tasks", null, next.values())
        for (s in old.subtasks) {
            val days = ChronoUnit.DAYS.between(parseDay(old.startDate), parseDay(start))
            fun later(day: String) = parseDay(day)?.plusDays(days)?.toString() ?: ""
            val fresh = s.copy(
                id = UUID.randomUUID().toString(), taskId = next.id, done = false, createdAt = now, updatedAt = now,
                startDate = later(s.startDate), endDate = later(s.endDate),
                reminderAt = shiftReminder(s.reminderAt, old.startDate, start), reminderSent = false, ringAt = "",
            )
            writableDatabase.insertOrThrow("subtasks", null, fresh.values())
        }
        next.id
    }

    /** Takes back a toggle, and the next repeat that it made. */
    fun undoToggle(id: String, next: String?) = transaction {
        val t = task(id)
        if (t != null) put(t.copy(done = !t.done, completedAt = if (t.done) "" else nowUtc()))
        if (next != null) delete("tasks", next)
    }

    /** Moves tasks to start on a day, keeping the length of a range. */
    fun move(ids: List<String>, day: String) = transaction {
        for (id in ids) edit(id) { t ->
            val days = if (t.dateType == RANGE) ChronoUnit.DAYS.between(parseDay(t.startDate), parseDay(t.endDate)) else 0
            t.copy(startDate = day, endDate = if (t.dateType == RANGE) parseDay(day)!!.plusDays(days).toString() else "")
        }
    }

    fun delete(table: String, id: String) {
        val now = nowUtc()
        update(table, id, ContentValues().apply { put("deleted_at", now); put("updated_at", now) })
    }

    fun restore(table: String, id: String) =
        update(table, id, ContentValues().apply { put("deleted_at", ""); put("updated_at", nowUtc()) })

    fun addSubtask(taskId: String, title: String) {
        if (title.isBlank() || task(taskId) == null) return
        val now = nowUtc()
        val order = rows("SELECT COALESCE(MAX(sort_order), -1) + 1 AS n FROM subtasks WHERE task_id = ? AND deleted_at = ''", taskId) { int("n") }.first()
        writableDatabase.insertOrThrow("subtasks", null, Subtask(UUID.randomUUID().toString(), taskId, title.trim(), false, order, now, now).values())
    }

    fun editSubtask(id: String, change: (Subtask) -> Subtask) {
        val old = rows("SELECT * FROM subtasks WHERE id = ? AND deleted_at = ''", id) { subtask() }.firstOrNull() ?: return
        var s = change(old).let { it.with(it.plan.checked()).copy(title = it.title.trim().ifEmpty { old.title }, note = it.note.trim()) }
        if (s == old) return
        if (s.startDate != old.startDate && s.reminderAt == old.reminderAt) { // a reminder moves with its day
            val moved = shiftReminder(old.reminderAt, old.startDate, s.startDate)
            if (moved.isNotEmpty()) s = s.copy(reminderAt = moved)
        }
        if (s.reminderAt != old.reminderAt) s = s.copy(reminderSent = false, ringAt = "")
        if (s.done) s = s.copy(ringAt = "")
        update("subtasks", id, s.copy(updatedAt = nowUtc()).values())
    }

    fun addList(name: String): String {
        require(name.isNotBlank()) { "list name is required" }
        val now = nowUtc()
        val list = TaskList(UUID.randomUUID().toString(), name.trim(), nextOrder("lists"), now, now)
        writableDatabase.insertOrThrow("lists", null, list.values())
        return list.id
    }

    fun renameList(id: String, name: String) {
        if (name.isNotBlank()) update("lists", id, ContentValues().apply { put("name", name.trim()); put("updated_at", nowUtc()) })
    }

    /** Deletes a list and keeps its tasks. */
    fun deleteList(id: String) = transaction {
        delete("lists", id)
        val out = ContentValues().apply { put("list_id", ""); put("updated_at", nowUtc()); put("dirty", 1) }
        writableDatabase.update("tasks", out, "list_id = ?", arrayOf(id))
    }

    /** Finished tasks go for good after 7 days, as on the desktop. */
    fun purgeFinished(now: OffsetDateTime = OffsetDateTime.now(ZoneOffset.UTC), syncing: Boolean = false) {
        val limit = now.minusDays(7).truncatedTo(ChronoUnit.SECONDS).toString()
        val heard = if (syncing) " AND dirty = 0" else "" // the PC must hear of it first
        writableDatabase.delete("tasks", "done = 1 AND completed_at != '' AND completed_at < ?$heard", arrayOf(limit))
    }

    private fun rings(): List<Ring> {
        val tasks = rows("SELECT * FROM tasks WHERE deleted_at = '' AND done = 0") { task() }.associateBy { it.id }
        val subtasks = rows("SELECT * FROM subtasks WHERE deleted_at = '' AND done = 0 AND reminder_at != ''") { subtask() }
        return tasks.values.filter { it.reminderAt.isNotEmpty() }.map { Ring(it) } + subtasks.mapNotNull { s -> tasks[s.taskId]?.let { Ring(it, s) } }
    }

    fun dueReminders(now: LocalDateTime): List<Ring> = rings().filter { r -> r.next?.let { it <= now } == true }

    fun nextReminder(now: LocalDateTime): LocalDateTime? = rings().mapNotNull { it.next }.filter { it > now && it.year < 9999 }.minOrNull()

    /** Notes that it rang, and when to ring again. This is no edit, so updated_at stays: it must not win over a real edit when syncing. */
    fun rang(ring: Ring, again: String) = mark(ring.id, again)

    fun later(id: String, minutes: Int, now: LocalDateTime = LocalDateTime.now()) = mark(id, reminderText(now.plusMinutes(minutes.toLong())), rang = 0)

    /** The user said yes: no more rings for this reminder. */
    fun answer(id: String) = mark(id, "")

    private fun mark(id: String, ringAt: String, rang: Int = 1) {
        for (table in listOf("tasks", "subtasks")) update(table, id, ContentValues().apply { put("reminder_sent", rang); put("ring_at", ringAt) })
    }

    /** Adds back what is missing or deleted here. Anything that still exists stays as it is. Returns the number of tasks added. */
    fun import(backup: Data): Int = transaction {
        fun free(table: String, id: String): Boolean {
            writableDatabase.delete(table, "id = ? AND deleted_at != ''", arrayOf(id))
            return rows("SELECT id FROM $table WHERE id = ?", id) { 1 }.isEmpty()
        }
        for (l in backup.lists) if (free("lists", l.id)) writableDatabase.insertOrThrow("lists", null, l.values())
        var added = 0
        val now = LocalDateTime.now()
        fun past(reminder: String) = parseReminder(reminder)?.let { it <= now } == true
        for (t in backup.tasks) {
            if (free("tasks", t.id)) {
                // Old reminders in a backup must not all ring at once
                writableDatabase.insertOrThrow("tasks", null, t.copy(reminderSent = t.reminderSent || past(t.reminderAt)).values())
                added++
            }
            for (s in t.subtasks) if (free("subtasks", s.id)) writableDatabase.insertOrThrow("subtasks", null, s.copy(taskId = t.id, reminderSent = s.reminderSent || past(s.reminderAt)).values())
        }
        writableDatabase.execSQL("UPDATE tasks SET list_id = '' WHERE list_id != '' AND list_id NOT IN (SELECT id FROM lists WHERE deleted_at = '')")
        added
    }

    /** Gives these tasks this order. Tasks that are not among them keep their places. */
    fun reorder(ids: List<String>) = transaction {
        val now = nowUtc()
        val all = rows("SELECT id, sort_order FROM tasks WHERE deleted_at = '' ORDER BY done, sort_order, created_at") { text("id") to int("sort_order") }
        val orders = all.toMap()
        val moved = ids.filter { it in orders }.distinct()
        val queue = moved.iterator()
        val places = moved.toSet()
        all.forEachIndexed { i, (id, _) ->
            val next = if (id in places) queue.next() else id
            if (orders[next] != i) update("tasks", next, ContentValues().apply { put("sort_order", i); put("updated_at", now) })
        }
    }

    class CloudState(val rows: List<Map<String, LocalRow>>, val cloudId: String, val rev: Long)

    private fun meta(key: String) = rows("SELECT value FROM meta WHERE key = ?", key) { text("value") }.firstOrNull() ?: ""

    /** Every row, with the deleted ones, as the database in the cloud has them. */
    fun cloudState() = CloudState(
        cloudTables.map { t ->
            rows("SELECT * FROM ${t.name}") {
                val base = text("base").takeIf { it.isNotEmpty() }?.let { JSONObject(it) }?.let { b -> b.keys().asSequence().associateWith { b.getString(it) } }
                val values = t.columns.associateWithTo(HashMap()) { text(it) }
                // The PC must not ring for what already rang here. And what rang there without an answer here is no change of ours.
                if ("reminder_sent" in values && (text("ring_at").isNotEmpty() || base?.get("reminder_sent") == "1" && base["reminder_at"] == values["reminder_at"]))
                    values["reminder_sent"] = "1"
                LocalRow(values, int("dirty") == 1, base)
            }.associateBy { it.values["id"]!! }
        },
        meta("cloud_id"), meta("cloud_rev").toLongOrNull() ?: 0,
    )

    /** Takes over what a sync found. A row that was edited meanwhile keeps that edit, and goes up with the next sync. */
    fun applyCloud(before: CloudState, result: CloudResult, now: LocalDateTime) = transaction {
        val current = cloudState().rows
        cloudTables.forEachIndexed { i, t ->
            for ((id, final) in result.rows[i]) {
                val was = before.rows[i][id]
                val here = current[i][id]
                if (here == null && was != null) continue // gone for good meanwhile: finished long ago
                val edited = here != null && (was == null || here.values != was.values)
                val row = if (edited) merge(was?.values, here!!.values, final, nowUtc()) else final
                if (t.name == "subtasks" && rows("SELECT id FROM tasks WHERE id = ?", row["task_id"]!!) { 1 }.isEmpty()) continue
                val values = ContentValues()
                for ((c, v) in row) if (t.isNumber(c)) values.put(c, v.toLong()) else values.put(c, v)
                values.put("dirty", if (edited && row != final) 1 else 0)
                values.put("base", JSONObject(final).toString())
                if ("reminder_at" in row) {
                    if (here != null && here.values["reminder_at"] == row["reminder_at"]) values.remove("reminder_sent") // whether it rang here is this phone's own matter
                    else {
                        val past = parseReminder(row["reminder_at"]!!)?.let { it <= now } == true
                        values.put("reminder_sent", if (past) 1 else 0) // old reminders must not all ring at once
                        values.put("ring_at", "")
                    }
                }
                if (here == null) writableDatabase.insertOrThrow(t.name, null, values)
                else writableDatabase.update(t.name, values, "id = ?", arrayOf(id))
            }
        }
        // Both devices finished the same repeat while apart: each made the next one. Keep the first.
        val next = rows("SELECT * FROM tasks WHERE parent_recur_id != '' AND done = 0 AND deleted_at = '' ORDER BY created_at, id") { task() }
        for (copies in next.groupBy { it.parentRecurId to it.startDate }.values) copies.drop(1).forEach { delete("tasks", it.id) }
        for ((k, v) in listOf("cloud_id" to result.id, "cloud_rev" to result.rev.toString()))
            writableDatabase.execSQL("INSERT OR REPLACE INTO meta (key, value) VALUES (?, ?)", arrayOf(k, v))
    }

    private fun update(table: String, id: String, values: ContentValues) {
        values.put("dirty", 1)
        writableDatabase.update(table, values, "id = ?", arrayOf(id))
    }

    private fun hasList(id: String) = rows("SELECT id FROM lists WHERE id = ? AND deleted_at = ''", id) { 1 }.isNotEmpty()

    private fun nextOrder(table: String) =
        rows("SELECT COALESCE(MAX(sort_order), -1) + 1 AS n FROM $table WHERE deleted_at = ''") { int("n") }.first()

    private fun <T> transaction(work: () -> T): T {
        val db = writableDatabase
        db.beginTransaction()
        try {
            return work().also { db.setTransactionSuccessful() }
        } finally {
            db.endTransaction()
        }
    }

    private fun <T> rows(sql: String, vararg args: String, read: Cursor.() -> T): List<T> =
        writableDatabase.rawQuery(sql, args).use { c -> buildList(c.count) { while (c.moveToNext()) add(c.read()) } }

    private fun Cursor.text(name: String): String = getString(getColumnIndexOrThrow(name))
    private fun Cursor.int(name: String): Int = getInt(getColumnIndexOrThrow(name))

    private fun Cursor.task() = Task(
        text("id"), text("title"), text("note"), text("date_type"), text("start_date"), text("end_date"),
        int("done") == 1, text("completed_at"), text("priority"), text("recurrence"), text("reminder_at"),
        int("reminder_sent") == 1, int("sort_order"), text("parent_recur_id"), text("list_id"), int("recur_day"),
        text("created_at"), text("updated_at"), int("remind_every"), text("ring_at"),
    )

    private fun Cursor.subtask() = Subtask(
        text("id"), text("task_id"), text("title"), int("done") == 1, int("sort_order"), text("created_at"), text("updated_at"),
        text("note"), text("date_type"), text("start_date"), text("end_date"), text("reminder_at"), int("reminder_sent") == 1, int("remind_every"), text("ring_at"),
    )

    private fun Task.values() = ContentValues().apply {
        put("id", id); put("title", title); put("note", note); put("date_type", dateType)
        put("start_date", startDate); put("end_date", endDate); put("done", if (done) 1 else 0); put("completed_at", completedAt)
        put("priority", priority); put("recurrence", recurrence); put("reminder_at", reminderAt)
        put("reminder_sent", if (reminderSent) 1 else 0); put("sort_order", sortOrder); put("parent_recur_id", parentRecurId)
        put("list_id", listId); put("recur_day", recurDay); put("created_at", createdAt); put("updated_at", updatedAt)
        put("remind_every", remindEvery); put("ring_at", ringAt); put("dirty", 1)
    }

    private fun Subtask.values() = ContentValues().apply {
        put("id", id); put("task_id", taskId); put("title", title); put("done", if (done) 1 else 0)
        put("sort_order", sortOrder); put("created_at", createdAt); put("updated_at", updatedAt); put("dirty", 1)
        put("note", note); put("date_type", dateType); put("start_date", startDate); put("end_date", endDate)
        put("reminder_at", reminderAt); put("reminder_sent", if (reminderSent) 1 else 0); put("remind_every", remindEvery); put("ring_at", ringAt)
    }

    private fun TaskList.values() = ContentValues().apply {
        put("id", id); put("name", name); put("sort_order", sortOrder); put("created_at", createdAt); put("updated_at", updatedAt)
        put("dirty", 1)
    }
}
