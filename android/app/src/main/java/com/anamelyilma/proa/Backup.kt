package com.anamelyilma.proa

import org.json.JSONArray
import org.json.JSONObject
import java.util.UUID

// The same file format as ExportJSON and ImportJSON in internal/store/sqlite.go on the desktop.

fun exportJson(data: Data, settings: JSONObject): String = JSONObject()
    .put("version", "4")
    .put("exported_at", nowUtc())
    .put("settings", settings)
    .put("tasks", JSONArray(data.tasks.map { it.toJson() }))
    .put("subtasks", JSONArray(data.tasks.flatMap { it.subtasks }.map { it.toJson() }))
    .put("lists", JSONArray(data.lists.map { it.toJson() }))
    .toString(2)

/** Reads a backup from the phone or the desktop. Throws IllegalArgumentException for any other file. */
fun parseBackup(text: String): Data = try {
    val root = JSONObject(text)
    require(root.text("version").isNotEmpty())
    val subtasks = root.rows("subtasks").map { it.toSubtask() }.distinctBy { it.id }.groupBy { it.taskId }
    Data(
        tasks = root.getJSONArray("tasks").objects()
            .map { row -> row.toTask().let { it.copy(subtasks = subtasks[it.id].orEmpty()) }.checked() }
            .distinctBy { it.id },
        lists = root.rows("lists").map { it.toTaskList() }.filter { it.name.isNotBlank() }.distinctBy { it.id },
    )
} catch (e: Exception) {
    throw IllegalArgumentException("This file is not a ProA backup", e)
}

private fun Task.toJson() = JSONObject()
    .put("id", id)
    .put("title", title)
    .put("note", note)
    .put("date_type", dateType)
    .put("start_date", startDate)
    .put("end_date", endDate)
    .put("done", done)
    .put("completed_at", completedAt)
    .put("priority", priority)
    .put("recurrence", recurrence)
    .put("reminder_at", reminderAt)
    .put("reminder_sent", reminderSent)
    .put("sort_order", sortOrder)
    .put("parent_recur_id", parentRecurId)
    .put("list_id", listId)
    .put("recur_day", recurDay)
    .put("created_at", createdAt)
    .put("updated_at", updatedAt)
    .put("deleted_at", "")
    .put("dirty", true)
    .put("remind_every", remindEvery)
    .put("subtasks", JSONArray(subtasks.map { it.toJson() }))

private fun Subtask.toJson() = JSONObject()
    .put("note", note)
    .put("date_type", dateType)
    .put("start_date", startDate)
    .put("end_date", endDate)
    .put("reminder_at", reminderAt)
    .put("reminder_sent", reminderSent)
    .put("remind_every", remindEvery)
    .put("id", id)
    .put("task_id", taskId)
    .put("title", title)
    .put("done", done)
    .put("sort_order", sortOrder)
    .put("created_at", createdAt)
    .put("updated_at", updatedAt)
    .put("deleted_at", "")
    .put("dirty", true)

private fun TaskList.toJson() = JSONObject()
    .put("id", id)
    .put("name", name)
    .put("sort_order", sortOrder)
    .put("created_at", createdAt)
    .put("updated_at", updatedAt)
    .put("deleted_at", "")
    .put("dirty", true)

private fun JSONObject.toTask() = Task(
    id = uuid("id"),
    title = text("title"),
    note = text("note"),
    dateType = text("date_type").ifEmpty { SPECIFIC },
    startDate = text("start_date"),
    endDate = text("end_date"),
    done = flag("done"),
    completedAt = text("completed_at"),
    priority = text("priority").ifEmpty { MEDIUM },
    recurrence = text("recurrence").ifEmpty { NONE },
    reminderAt = text("reminder_at"),
    reminderSent = flag("reminder_sent"),
    sortOrder = number("sort_order"),
    parentRecurId = text("parent_recur_id"),
    listId = text("list_id"),
    recurDay = number("recur_day"),
    createdAt = text("created_at"),
    updatedAt = text("updated_at"),
    remindEvery = number("remind_every", ASK_SETTINGS),
)

private fun JSONObject.toSubtask() = Subtask(
    id = uuid("id"),
    taskId = uuid("task_id"),
    title = text("title"),
    done = flag("done"),
    sortOrder = number("sort_order"),
    createdAt = text("created_at"),
    updatedAt = text("updated_at"),
    note = text("note"),
    dateType = text("date_type").ifEmpty { SPECIFIC },
    startDate = text("start_date"),
    endDate = text("end_date"),
    reminderAt = text("reminder_at"),
    reminderSent = flag("reminder_sent"),
    remindEvery = number("remind_every", ASK_SETTINGS),
).also { it.plan.checked() }

private fun JSONObject.toTaskList() = TaskList(
    id = uuid("id"),
    name = text("name"),
    sortOrder = number("sort_order"),
    createdAt = text("created_at"),
    updatedAt = text("updated_at"),
)

// Not optString: on Android it turns a JSON null into the text "null".
private fun JSONObject.text(key: String) = if (isNull(key)) "" else getString(key)
private fun JSONObject.number(key: String, none: Int = 0) = if (isNull(key)) none else getInt(key)
private fun JSONObject.flag(key: String) = !isNull(key) && getBoolean(key)
private fun JSONObject.rows(key: String) = if (isNull(key)) emptyList() else getJSONArray(key).objects()
private fun JSONArray.objects() = List(length()) { getJSONObject(it) }

// UUID.fromString alone accepts short forms such as "1-1-1-1-1".
private fun JSONObject.uuid(key: String) = text(key).also {
    require(UUID.fromString(it).toString().equals(it, ignoreCase = true)) { "invalid id $it" }
}
