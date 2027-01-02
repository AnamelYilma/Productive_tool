package com.anamelyilma.proa

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Icon
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/** The user's own lists. Their tasks are also in All tasks. */
@Composable
fun ListsPage(ui: Ui, data: Data) {
    val open = remember(data) { data.tasks.filter { !it.done }.groupBy { it.listId } }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = Room) {
        item("title") { PageTitle("Lists", if (data.lists.isEmpty()) "" else "Your own lists") { TopIcons(ui) } }
        itemsIndexed(data.lists, key = { _, l -> l.id }) { i, l ->
            Column(Modifier.animateItem().padding(horizontal = 12.dp).clip(groupShape(i == 0, false)).background(pal.surface)) {
                Row(
                    Modifier.fillMaxWidth().clickable(onClickLabel = "Open") { ui.open(Page.OneList(l.id)) }.heightIn(min = 64.dp).padding(start = 20.dp, end = 16.dp, top = 8.dp, bottom = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Box(Modifier.size(14.dp).background(pal.list(l), CircleShape))
                    Column(Modifier.weight(1f).padding(horizontal = 18.dp)) {
                        Body(l.name, weight = FontWeight.Medium, lines = 2)
                        val tasks = open[l.id].orEmpty()
                        val late = tasks.count { it.isLate(ui.today) }
                        Row {
                            Small(if (tasks.isEmpty()) "Nothing left" else "${tasks.size} left")
                            if (late > 0) Small("$late late", Modifier.padding(start = 10.dp), pal.late)
                        }
                    }
                    Icon(Icons.Right, null, Modifier.size(18.dp), pal.muted)
                }
                Line()
            }
        }
        item("new") {
            Box(Modifier.animateItem().padding(horizontal = 12.dp).clip(groupShape(data.lists.isEmpty(), true)).background(pal.surface)) {
                AddLine("+ New list", Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 20.dp)) { name -> Store.change<String> { addList(name) } }
            }
        }
        if (data.lists.isEmpty()) item("empty") { Empty("Make your own lists", "For example Content, Work or Family. Open a list and tap + to add tasks to it. They also show in All tasks.") }
    }
}

@Composable
fun ListPage(ui: Ui, data: Data, id: String) {
    val found = data.lists.find { it.id == id }
    var kept by remember { mutableStateOf(found) } // still drawn while a deleted list slides away
    if (found != null) kept = found
    val list = kept ?: return
    val lists = remember(list) { mapOf(list.id to list) }
    val tasks = remember(data, id) { data.tasks.filter { it.listId == id } }
    val left = remember(tasks, Prefs.sort) { sortTasks(tasks.filter { !it.done }, Prefs.sort) }
    val scroll = rememberLazyListState()
    val drag = remember { DragOrder(scroll) }
    val ordered = Prefs.sort == "manual"
    val done = remember(tasks) { tasks.filter { it.done }.sortedByDescending { it.completedAt } }
    var showDone by remember { mutableStateOf(false) }
    var deleting by remember { mutableStateOf(false) }

    Column {
        BackBar(ui) { IconButton(Icons.Trash, "Delete list") { deleting = true } }
        LazyColumn(Modifier.fillMaxSize().dragToOrder(drag, left.map { it.id }, ordered), scroll, contentPadding = Room, userScrollEnabled = drag.id == null) {
            item("title") {
                Row(Modifier.padding(start = 20.dp, end = 20.dp, top = 8.dp, bottom = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                    Box(Modifier.size(16.dp).background(pal.list(list), CircleShape))
                    EditText(list.name, "List name", Modifier.weight(1f).padding(start = 14.dp), TextStyle(fontSize = 28.sp, lineHeight = 34.sp, fontWeight = FontWeight.SemiBold)) { name ->
                        Store.change<Unit> { renameList(id, name) }
                    }
                    Small("${left.size} left", Modifier.padding(start = 12.dp))
                }
            }
            if (left.size > 1) item("sort") {
                Row(Modifier.padding(start = 20.dp, end = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                    Small(if (ordered) "Hold a task and drag it." else "", Modifier.weight(1f))
                    SortMenu()
                }
            }
            tasks(ui, drag.arranged(left), lists, named = false, drag = drag)
            if (left.isEmpty()) item("empty") { Empty(if (done.isEmpty()) "This list is empty" else "All done", "Tap + to add a task to ${list.name}.") }
            finished(ui, done, lists, showDone) { showDone = !showDone }
        }
    }
    if (deleting) Panel({ deleting = false }) {
        Body("Delete the list ${list.name}?", Modifier.padding(horizontal = 20.dp, vertical = 8.dp))
        Small("Its tasks stay in All tasks, without a list.", Modifier.padding(horizontal = 20.dp))
        Row(Modifier.padding(horizontal = 8.dp).padding(top = 12.dp)) {
            Spacer(Modifier.weight(1f))
            TextButton("Cancel", pal.muted) { deleting = false }
            TextButton("Delete", pal.late) { deleting = false; ui.back(); Store.change<Unit> { deleteList(id) } }
        }
    }
}
