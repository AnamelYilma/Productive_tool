package com.anamelyilma.proa

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class BackupTest {
    private val task = "11111111-1111-4111-8111-111111111111"
    private val other = "22222222-2222-4222-8222-222222222222"
    private val sub = "33333333-3333-4333-8333-333333333333"
    private val list = "44444444-4444-4444-8444-444444444444"
    private val time = "2024-09-11T08:00:00Z"

    private val data = Data(
        tasks = listOf(
            Task(
                id = task, title = "ለአበበ ደውል", note = "He said \"yes\"\nC:\\new / ሰላም", dateType = RANGE,
                startDate = "2024-09-11", endDate = "2024-09-13", done = true, completedAt = time, priority = HIGH,
                recurrence = "weekly:1,3", reminderAt = "2024-09-11T15:00", reminderSent = true, sortOrder = 7,
                parentRecurId = other, listId = list, recurDay = 31, createdAt = time, updatedAt = time,
                subtasks = listOf(Subtask(sub, task, "ወተት", true, 2, time, time)),
            ),
            Task(id = other, title = "No date", createdAt = time, updatedAt = time),
        ),
        lists = listOf(TaskList(list, "ቤት", 1, time, time)),
    )

    @Test
    fun roundTrip() = assertEquals(data, parseBackup(exportJson(data, JSONObject().put("theme", "dark"))))

    @Test
    fun exportHasTheDesktopTypes() {
        val root = JSONObject(exportJson(data, JSONObject()))
        assertEquals("4", root.get("version"))
        val row = root.getJSONArray("tasks").getJSONObject(0)
        assertEquals(21 + 1, row.length()) // and remind_every, which the desktop ignores
        assertEquals(true, row.get("done"))
        assertEquals(7, row.get("sort_order"))
        assertEquals("", row.get("deleted_at"))
        assertEquals(true, row.get("dirty"))
        val flat = root.getJSONArray("subtasks").getJSONObject(0)
        assertEquals(9 + 7, flat.length()) // and the dates, note and reminder of a sub-task
        assertTrue(flat.similar(row.getJSONArray("subtasks").getJSONObject(0)))
        assertEquals(7, root.getJSONArray("lists").getJSONObject(0).length())
    }

    @Test
    fun readsDesktopFileWithNullArrays() {
        val text = """
            {"version": "4", "exported_at": "$time", "settings": {"theme": "system", "week_starts_on": 1},
             "tasks": [{"id": "$task", "title": "Call Abel", "note": "", "date_type": "deadline",
               "start_date": "2024-09-11", "end_date": "", "done": false, "completed_at": "", "priority": "low",
               "recurrence": "none", "reminder_at": "", "reminder_sent": false, "sort_order": 3, "parent_recur_id": "",
               "list_id": "$list", "recur_day": 0, "created_at": "$time", "updated_at": "$time", "deleted_at": "",
               "dirty": false, "subtasks": null}],
             "subtasks": null, "lists": null}
        """
        val want = Task(
            id = task, title = "Call Abel", dateType = DEADLINE, startDate = "2024-09-11", priority = LOW,
            sortOrder = 3, listId = list, createdAt = time, updatedAt = time,
        )
        assertEquals(Data(listOf(want)), parseBackup(text))
    }

    @Test
    fun missingFieldsGetDefaultsAndBlankListsAreDropped() {
        val text = """{"version": "4", "tasks": [{"id": "$task", "title": "A", "note": null}],
            "lists": [{"id": "$list", "name": " "}]}"""
        assertEquals(Data(listOf(Task(task, "A"))), parseBackup(text))
    }

    @Test
    fun rejectsOtherFiles() {
        val bad = listOf(
            "", "hello", "[]", "{}", "null",
            """{"tasks": []}""",
            """{"version": "4"}""",
            """{"version": "4", "tasks": null}""",
            """{"version": "4", "tasks": [5]}""",
            """{"version": "4", "tasks": [{"id": "1-1-1-1-1", "title": "A"}]}""",
            """{"version": "4", "tasks": [{"id": "$task", "title": " "}]}""",
            """{"version": "4", "tasks": [{"id": "$task", "title": "A", "start_date": "2024-02-31"}]}""",
            """{"version": "4", "tasks": [], "lists": [{"id": "x", "name": "Home"}]}""",
            """{"version": "4", "tasks": [], "subtasks": [{"id": "$sub", "task_id": "x", "title": "A"}]}""",
        )
        for (text in bad) {
            val e = assertThrows(text, IllegalArgumentException::class.java) { parseBackup(text) }
            assertEquals("This file is not a ProA backup", e.message)
        }
    }
}
