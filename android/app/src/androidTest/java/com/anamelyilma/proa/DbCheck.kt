package com.anamelyilma.proa

import android.app.Activity
import android.app.Instrumentation
import android.os.Bundle
import java.time.LocalDateTime
import java.time.OffsetDateTime
import java.time.ZoneOffset

/** Checks the database on a real phone without any test library. Run: adb shell am instrument -w com.anamelyilma.proa.debug.test/com.anamelyilma.proa.DbCheck */
class DbCheck : Instrumentation() {
    private val report = StringBuilder()
    private var failed = 0

    override fun onCreate(arguments: Bundle?) {
        super.onCreate(arguments)
        start()
    }

    private fun check(name: String, work: (Db) -> Unit) {
        targetContext.deleteDatabase("check.db")
        val db = Db(targetContext, "check.db")
        try {
            work(db)
            report.append("ok    $name\n")
        } catch (e: Throwable) {
            failed++
            report.append("FAIL  $name: $e at ${e.stackTrace.firstOrNull { it.className.contains("DbCheck") }}\n")
        } finally {
            db.close()
            targetContext.deleteDatabase("check.db")
        }
    }

    private fun <T> same(want: T, got: T) { if (want != got) throw AssertionError("want $want, got $got") }

    override fun onStart() {
        val day = "2027-01-31"
        check("saved after closing") { db ->
            db.add(Task("", "  ግዢ \"milk\"  ", "a\nb", startDate = day, priority = HIGH))
            db.close()
            val again = Db(targetContext, "check.db")
            val t = again.load().tasks.single()
            again.close()
            same("ግዢ \"milk\"", t.title); same("a\nb", t.note); same(HIGH, t.priority); same(36, t.id.length)
        }
        check("blank title refused") { db -> same(true, runCatching { db.add(Task("", "  ")) }.isFailure); same(0, db.load().tasks.size) }
        check("delete and undo") { db ->
            val t = db.add(Task("", "x"))
            db.addSubtask(t.id, "s")
            db.delete("tasks", t.id); same(0, db.load().tasks.size)
            db.restore("tasks", t.id); same(1, db.load().tasks.single().subtasks.size)
        }
        check("sub-tasks") { db ->
            val t = db.add(Task("", "x"))
            db.addSubtask(t.id, "a"); db.addSubtask(t.id, "b"); db.addSubtask(t.id, " ")
            val (a, b) = db.task(t.id)!!.subtasks
            db.editSubtask(a.id) { it.copy(done = true) }; db.editSubtask(b.id) { it.copy(title = "c") }; db.editSubtask(b.id) { it.copy(title = " ") }
            same(listOf("a" to true, "c" to false), db.task(t.id)!!.subtasks.map { it.title to it.done })
        }
        check("repeat makes the next, undo takes it back") { db ->
            val t = db.add(Task("", "rent", startDate = day, recurrence = MONTHLY, reminderAt = "${day}T09:00"))
            db.addSubtask(t.id, "pay")
            db.editSubtask(db.task(t.id)!!.subtasks[0].id) { it.copy(done = true, note = "n", startDate = "2027-01-30", reminderAt = "2027-01-30T08:00") }
            val next = db.toggle(t.id, day)!!
            val n = db.task(next)!!
            same("2027-02-28", n.startDate); same("2027-02-28T09:00", n.reminderAt); same(false, n.subtasks.single().done)
            same("n 2027-02-27 2027-02-27T08:00", n.subtasks.single().run { "$note $startDate $reminderAt" })
            same("2027-03-31", db.task(db.toggle(next, day)!!)!!.startDate)
            val last = db.load().tasks.single { !it.done }
            db.undoToggle(next, last.id)
            same(listOf(next), db.load().tasks.filter { !it.done }.map { it.id })
            db.toggle(t.id, day); same(null, db.toggle(t.id, day)) // reopened and finished again: no second copy
        }
        check("late tasks move to today") { db ->
            val t = db.add(Task("", "trip", dateType = RANGE, startDate = "2027-01-01", endDate = "2027-01-04", reminderAt = "2027-01-01T08:00"))
            db.move(listOf(t.id), "2027-01-10")
            val m = db.task(t.id)!!
            same("2027-01-10 2027-01-13 2027-01-10T08:00", "${m.startDate} ${m.endDate} ${m.reminderAt}")
            db.put(t); same("2027-01-01", db.task(t.id)!!.startDate)
        }
        check("list deleted, tasks kept") { db ->
            val l = db.addList("Work")
            val t = db.add(Task("", "x", listId = l))
            same(l, t.listId); db.deleteList(l); same("", db.task(t.id)!!.listId)
        }
        check("finished tasks go after 7 days") { db ->
            val t = db.add(Task("", "x")); db.add(Task("", "y")); db.toggle(t.id, day)
            val now = OffsetDateTime.now(ZoneOffset.UTC)
            db.purgeFinished(now.plusDays(6)); same(2, db.load().tasks.size)
            db.purgeFinished(now.plusDays(8)); same("y", db.load().tasks.single().title)
        }
        check("reminders") { db ->
            val now = LocalDateTime.parse("2027-01-10T12:00")
            val a = db.add(Task("", "a", reminderAt = "2027-01-10T12:00"))
            val b = db.add(Task("", "b", reminderAt = "2027-01-10T12:01"))
            val before = db.task(a.id)!!.updatedAt
            same(listOf(a.id), db.dueReminders(now).map { it.id }); same("2027-01-10T12:01", db.nextReminder(now).toString())
            db.rang(db.dueReminders(now).single(), "2027-01-10T13:00")
            same(0, db.dueReminders(now).size); same(listOf(b.id, a.id), db.dueReminders(now.plusHours(1)).map { it.id }.sortedBy { it == a.id })
            db.rang(db.dueReminders(now.plusHours(1)).first { it.id == a.id }, NO_MORE_RINGS)
            same(true, Ring(db.task(a.id)!!).waiting); same("2027-01-10T12:01", db.nextReminder(now).toString())
            val at = LocalDateTime.parse("2027-01-10T14:00")
            db.later(a.id, 5, at); same(false, Ring(db.task(a.id)!!).waiting); same(0, db.dueReminders(at).count { it.id == a.id })
            same(a.id, db.dueReminders(at.plusMinutes(5)).first { it.id == a.id }.id)
            db.rang(Ring(db.task(a.id)!!), "2027-01-10T15:05"); same(true, Ring(db.task(a.id)!!).waiting)
            db.answer(a.id); same(false, Ring(db.task(a.id)!!).waiting); same(before, db.task(a.id)!!.updatedAt)
            db.edit(a.id) { it.copy(reminderAt = "2027-01-10T11:00") }; same(1, db.dueReminders(now).size)
            db.toggle(b.id, day); same(null, db.nextReminder(now))
        }
        check("sub-task with dates, note and reminder") { db ->
            val t = db.add(Task("", "trip")); db.addSubtask(t.id, "bags")
            val id = db.task(t.id)!!.subtasks.single().id
            db.editSubtask(id) { it.copy(note = "red one", dateType = RANGE, startDate = "2027-01-10", endDate = "2027-01-12", reminderAt = "2027-01-09T18:00", remindEvery = 30) }
            db.editSubtask(id) { it.copy(startDate = "2027-01-11", endDate = "2027-01-13") }
            val s = db.task(t.id)!!.subtasks.single()
            same("red one 2027-01-11 2027-01-13 2027-01-10T18:00 30", "${s.note} ${s.startDate} ${s.endDate} ${s.reminderAt} ${s.remindEvery}")
            same(true, runCatching { db.editSubtask(id) { it.copy(endDate = "2027-01-01") } }.isFailure)
            same(id, db.dueReminders(LocalDateTime.parse("2027-01-10T18:00")).single().id)
            same(s.copy(createdAt = "", updatedAt = ""), parseBackup(exportJson(db.load(), Prefs.json())).tasks.single().subtasks.single().copy(createdAt = "", updatedAt = ""))
            db.toggle(t.id, day); same(null, db.nextReminder(LocalDateTime.parse("2027-01-01T00:00")))
        }
        check("order") { db ->
            val ids = List(5) { db.add(Task("", "t$it")).id }
            db.reorder(listOf(ids[4], ids[1], ids[2]))
            same("t0 t4 t1 t3 t2", db.load().tasks.joinToString(" ") { it.title })
        }
        check("sync") { db ->
            val now = LocalDateTime.parse("2027-01-10T12:00")
            val t = db.add(Task("", "mine", startDate = day, reminderAt = "2027-01-10T11:00")); db.addSubtask(t.id, "s")
            db.rang(db.dueReminders(now).single(), "2027-01-10T13:00")
            val before = db.cloudState()
            same("1", before.rows[1][t.id]!!.values["reminder_sent"]); same(null, before.rows[1][t.id]!!.base); same(true, before.rows[1][t.id]!!.dirty)
            fun up(s: Db.CloudState) = s.rows.map { m -> m.mapValues { it.value.values } }
            db.applyCloud(before, CloudResult("db", 7, up(before)), now)
            val after = db.cloudState()
            same(0, after.rows.sumOf { m -> m.values.count { it.dirty } }); same("db 7", "${after.cloudId} ${after.rev}")
            same(before.rows[1][t.id]!!.values, after.rows[1][t.id]!!.base)
            same(true, Ring(db.task(t.id)!!).waiting) // still waits for the answer

            // The PC renames it while it is edited here: both stay, and it goes up again
            db.edit(t.id) { it.copy(note = "here") }
            val pc = after.rows[1][t.id]!!.values + ("title" to "pc") + ("updated_at" to "2099-01-01T00:00:00Z")
            val new = pc + ("id" to "00000000-0000-4000-8000-000000000001") + ("reminder_at" to "2027-01-10T10:00") + ("title" to "new")
            db.applyCloud(after, CloudResult("db", 9, listOf(emptyMap(), mapOf(t.id to pc, new["id"]!! to new), emptyMap())), now)
            same("pc here", db.task(t.id)!!.run { "$title $note" }); same(true, db.cloudState().rows[1][t.id]!!.dirty)
            same(1, db.dueReminders(now.plusHours(1)).size) // the old reminder that came in does not ring

            // Finished there: gone from the reminders here
            val s = db.cloudState()
            db.applyCloud(s, CloudResult("db", 10, listOf(emptyMap(), mapOf(t.id to s.rows[1][t.id]!!.values + ("done" to "1")), emptyMap())), now)
            same(0, db.dueReminders(now.plusHours(1)).size)

            // The same repeat made on both devices
            val r = db.add(Task("", "r", startDate = day, recurrence = DAILY))
            val next = db.toggle(r.id, day)!!
            val s2 = db.cloudState()
            val twin = s2.rows[1][next]!!.values + ("id" to "ffffffff-0000-4000-8000-000000000001") + ("created_at" to "2099-01-01T00:00:00Z")
            db.applyCloud(s2, CloudResult("db", 11, listOf(emptyMap(), mapOf(twin["id"]!! to twin), emptyMap())), now)
            same(listOf(next), db.load().tasks.filter { it.parentRecurId == r.id && !it.done }.map { it.id })
        }
        check("an unsynced finished task is not thrown away") { db ->
            val t = db.add(Task("", "x")); db.toggle(t.id, day)
            db.purgeFinished(OffsetDateTime.now(ZoneOffset.UTC).plusDays(8), syncing = true); same(1, db.load().tasks.size)
        }
        check("tasks of version 1 survive the update") { db ->
            db.close(); targetContext.deleteDatabase("check.db")
            targetContext.openOrCreateDatabase("check.db", 0, null).use { old ->
                old.execSQL("CREATE TABLE tasks (id TEXT PRIMARY KEY, title TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', date_type TEXT NOT NULL DEFAULT 'specific', start_date TEXT NOT NULL, end_date TEXT NOT NULL DEFAULT '', done INTEGER NOT NULL DEFAULT 0, completed_at TEXT NOT NULL DEFAULT '', priority TEXT NOT NULL DEFAULT 'medium', recurrence TEXT NOT NULL DEFAULT 'none', reminder_at TEXT NOT NULL DEFAULT '', reminder_sent INTEGER NOT NULL DEFAULT 0, sort_order INTEGER NOT NULL DEFAULT 0, parent_recur_id TEXT NOT NULL DEFAULT '', list_id TEXT NOT NULL DEFAULT '', recur_day INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL, updated_at TEXT NOT NULL, deleted_at TEXT NOT NULL DEFAULT '', dirty INTEGER NOT NULL DEFAULT 1)")
                old.execSQL("CREATE TABLE subtasks (id TEXT PRIMARY KEY, task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE, title TEXT NOT NULL, done INTEGER NOT NULL DEFAULT 0, sort_order INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL, updated_at TEXT NOT NULL, deleted_at TEXT NOT NULL DEFAULT '', dirty INTEGER NOT NULL DEFAULT 1)")
                old.execSQL("CREATE TABLE lists (id TEXT PRIMARY KEY, name TEXT NOT NULL, sort_order INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL, updated_at TEXT NOT NULL, deleted_at TEXT NOT NULL DEFAULT '', dirty INTEGER NOT NULL DEFAULT 1)")
                old.execSQL("INSERT INTO tasks (id, title, start_date, created_at, updated_at) VALUES ('a', 'old task', '2027-01-01', 'x', 'x')")
                old.execSQL("INSERT INTO subtasks (id, task_id, title, created_at, updated_at) VALUES ('b', 'a', 'old step', 'x', 'x')")
                old.version = 1
            }
            val now = Db(targetContext, "check.db")
            val t = now.load().tasks.single(); now.close()
            same("old task old step -1", "${t.title} ${t.subtasks.single().title} ${t.subtasks.single().remindEvery}")
        }
        check("backup and restore") { db ->
            val l = db.addList("ቤት")
            val t = db.add(Task("", "x", listId = l, startDate = day)); db.addSubtask(t.id, "s")
            val keep = db.add(Task("", "keep"))
            val backup = parseBackup(exportJson(db.load(), Prefs.json()))
            db.delete("tasks", t.id); db.deleteList(l); db.edit(keep.id) { it.copy(title = "changed") }
            same(1, db.import(backup)); same(0, db.import(backup))
            val now = db.load()
            same(setOf("x", "changed"), now.tasks.map { it.title }.toSet())
            same(l, now.tasks.first { it.id == t.id }.listId); same("s", now.tasks.first { it.id == t.id }.subtasks.single().title)
        }
        check("1,000 tasks load fast") { db ->
            db.import(Data(List(1000) { i -> Task(java.util.UUID.randomUUID().toString(), "Task $i", startDate = day, createdAt = nowUtc(), updatedAt = nowUtc()) }))
            db.load()
            val start = System.nanoTime(); same(1000, db.load().tasks.size)
            report.append("      load of 1,000: ${(System.nanoTime() - start) / 1_000_000} ms\n")
        }
        report.append(if (failed == 0) "ALL OK" else "$failed FAILED")
        finish(if (failed == 0) Activity.RESULT_OK else 1, Bundle().apply { putString(REPORT_KEY_STREAMRESULT, "\n$report\n") })
    }
}
