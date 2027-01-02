package com.anamelyilma.proa

import org.json.JSONArray
import org.json.JSONObject
import java.time.OffsetDateTime
import java.time.ZoneOffset
import java.time.temporal.ChronoUnit
import java.util.UUID

// The user's own PostgreSQL database holds a copy of the tasks, in the tables that the desktop's gio-test/cloud.go makes.
// Every changed row there gets a higher rev, so a device only asks for what is newer than what it has seen.

class CloudTable(val name: String, columns: String, own: String) {
    /** The columns of the desktop. A # marks a number. */
    private val shared = columns.split(" ")

    /** Columns that only the phone has. The desktop leaves them as they are. */
    val extra = own.split(" ").filter { it.isNotEmpty() }
    private val all = shared + extra
    val columns = all.map { it.removeSuffix("#") }
    private val numbers = all.filter { it.endsWith("#") }.map { it.removeSuffix("#") }.toSet()

    fun isNumber(column: String) = column in numbers
    fun type(column: String) = if (isNumber(column)) "bigint" else "text"
    val needed = shared.map { it.removeSuffix("#") }
}

/** Parents come before the rows that point at them. */
val cloudTables = listOf(
    CloudTable("lists", "id name sort_order# created_at updated_at deleted_at", ""),
    CloudTable(
        "tasks",
        "id title note date_type start_date end_date done# completed_at priority recurrence reminder_at reminder_sent# sort_order# parent_recur_id list_id recur_day# created_at updated_at deleted_at",
        "remind_every#",
    ),
    CloudTable(
        "subtasks", "id task_id title done# sort_order# created_at updated_at deleted_at",
        "note date_type start_date end_date reminder_at reminder_sent# remind_every#",
    ),
)

typealias Row = Map<String, String>

/** A row on this phone. base is how it was after the last sync, or null. */
data class LocalRow(val values: Row, val dirty: Boolean, val base: Row?)

/** Columns that only make sense together. */
private val together = listOf(
    setOf("date_type", "start_date", "end_date", "recur_day"), setOf("done", "completed_at"), setOf("reminder_at", "reminder_sent"),
)

private fun instant(text: String?) = runCatching { OffsetDateTime.parse(text).toInstant() }.getOrNull()

internal fun newer(a: String?, b: String?): Boolean {
    val x = instant(a) ?: return false
    val y = instant(b) ?: return true
    return x > y
}

/**
 * Joins two versions of a row that were both changed since base. A change of only one side is kept, whichever side it was.
 * When both changed the same thing, the later change wins. An edit also brings back a row that was deleted before it.
 */
fun merge(base: Row?, mine: Row, theirs: Row, now: String): Row {
    val later = if (newer(mine["updated_at"], theirs["updated_at"])) mine else theirs
    if (base == null) return later
    val out = HashMap<String, String>()
    for (column in theirs.keys) {
        if (column in out || column == "updated_at") continue
        val group = together.firstOrNull { column in it && column in base } ?: setOf(column)
        fun Row.part() = group.map { this[it] }
        val from = when {
            column == "deleted_at" -> later
            mine.part() == base.part() -> theirs
            theirs.part() == base.part() -> mine
            else -> later
        }
        for (c in group) from[c]?.let { out[c] = it }
    }
    if (theirs.all { (k, v) -> k == "updated_at" || out[k] == v }) return theirs
    out["updated_at"] = now
    return out
}

class NoTables : Exception("The database has no ProA tables")

/** What a sync found: how every row should be now, here and there. */
class CloudResult(val id: String, val rev: Long, val rows: List<Map<String, Row>>)

private const val LOCK = "7203115481" // the same on every device: one sync at a time

/** Brings the database up to date and returns what this phone has to change. cloudId and rev are of the last sync. */
fun exchange(pg: Postgres, local: List<Map<String, LocalRow>>, cloudId: String, lastRev: Long, now: String = nowUtc()): CloudResult {
    val found = pg.query("SELECT table_name || '.' || column_name FROM information_schema.columns WHERE table_schema = 'todo_calendar'").map { it[0] }.toSet()
    if ("info.id" !in found || cloudTables.any { t -> (t.needed + "rev").any { "${t.name}.$it" !in found } }) throw NoTables()
    for (t in cloudTables) for (c in t.extra.map { it.removeSuffix("#") }) if ("${t.name}.$c" !in found) addColumn(pg, t, c)

    pg.query("BEGIN")
    pg.query("SELECT pg_advisory_xact_lock($1)", LOCK)
    val id = pg.query("SELECT id FROM todo_calendar.info LIMIT 1")[0][0]
    val known = id == cloudId
    val since = if (known) lastRev else 0
    var rev = since
    val results = cloudTables.mapIndexed { i, t ->
        val mine = local[i]
        val final = HashMap<String, Row>()
        val push = ArrayList<Row>()
        for (r in pg.query("SELECT ${t.columns.joinToString()}, rev FROM todo_calendar.${t.name} WHERE rev > $1", "$since")) {
            rev = maxOf(rev, r.last().toLong())
            val theirs = t.columns.zip(r).toMap()
            val here = mine[theirs["id"]]
            val row = if (here == null || known && !here.dirty) theirs else merge(here.base, here.values, theirs, now)
            final[theirs["id"]!!] = row
            if (row != theirs) push += row
        }
        for ((key, r) in mine) if ((r.dirty || !known) && key !in final) { final[key] = r.values; push += r.values }
        rev = maxOf(rev, push(pg, t, push))
        final
    }
    // As on the desktop: what was finished or deleted long ago goes for good
    val old = OffsetDateTime.now(ZoneOffset.UTC).minusDays(90).truncatedTo(ChronoUnit.SECONDS).toString()
    pg.query("DELETE FROM todo_calendar.tasks WHERE (done = 1 AND completed_at <> '' AND completed_at < $1) OR (deleted_at <> '' AND deleted_at < $1)", old)
    pg.query("DELETE FROM todo_calendar.subtasks s WHERE (deleted_at <> '' AND deleted_at < $1) OR NOT EXISTS (SELECT 1 FROM todo_calendar.tasks t WHERE t.id = s.task_id)", old)
    pg.query("DELETE FROM todo_calendar.lists WHERE deleted_at <> '' AND deleted_at < $1", old)
    pg.query("COMMIT")
    return CloudResult(id, rev, results)
}

private fun push(pg: Postgres, t: CloudTable, rows: List<Row>): Long {
    var top = 0L
    for (part in rows.chunked(500)) {
        val json = JSONArray(part.map { r -> JSONObject().apply { for (c in t.columns) put(c, r[c].orEmpty().replace("\u0000", "").let { if (t.isNumber(c)) it.toLong() else it }) } })
        val names = t.columns.joinToString()
        top = pg.query(
            "WITH sent AS (INSERT INTO todo_calendar.${t.name} ($names, rev) SELECT $names, nextval('todo_calendar.revs') " +
                "FROM json_to_recordset($1::text::json) AS r(${t.columns.joinToString { "$it ${t.type(it)}" }}) " +
                "ON CONFLICT (id) DO UPDATE SET ${t.columns.drop(1).joinToString { "$it = excluded.$it" }}, rev = excluded.rev RETURNING rev) SELECT max(rev) FROM sent",
            json.toString(),
        )[0][0].toLong()
    }
    return top
}

private fun default(t: CloudTable, column: String) = when {
    column == "remind_every" -> "-1"
    column == "date_type" && t.name == "subtasks" -> "'specific'"
    t.isNumber(column) || column == "rev" -> "0"
    else -> "''"
}

private fun addColumn(pg: Postgres, t: CloudTable, column: String) {
    pg.query("ALTER TABLE todo_calendar.${t.name} ADD COLUMN IF NOT EXISTS $column ${if (column == "rev") "bigint" else t.type(column)} NOT NULL DEFAULT ${default(t, column)}")
}

/** Makes the tables as the desktop does. It never changes or removes anything that is there. */
fun createTables(pg: Postgres) {
    pg.query("BEGIN")
    pg.query("SELECT pg_advisory_xact_lock($1)", LOCK)
    pg.query("CREATE SCHEMA IF NOT EXISTS todo_calendar")
    pg.query("CREATE SEQUENCE IF NOT EXISTS todo_calendar.revs")
    pg.query("CREATE TABLE IF NOT EXISTS todo_calendar.info (id text PRIMARY KEY)")
    pg.query("ALTER TABLE todo_calendar.info ENABLE ROW LEVEL SECURITY")
    for (t in cloudTables) {
        pg.query("CREATE TABLE IF NOT EXISTS todo_calendar.${t.name} (id text PRIMARY KEY)")
        for (c in t.columns.drop(1) + "rev") addColumn(pg, t, c)
        pg.query("CREATE INDEX IF NOT EXISTS ${t.name}_rev ON todo_calendar.${t.name} (rev)")
        pg.query("ALTER TABLE todo_calendar.${t.name} ENABLE ROW LEVEL SECURITY")
    }
    pg.query("INSERT INTO todo_calendar.info (id) SELECT $1 WHERE NOT EXISTS (SELECT 1 FROM todo_calendar.info)", UUID.randomUUID().toString())
    pg.query("COMMIT")
}
