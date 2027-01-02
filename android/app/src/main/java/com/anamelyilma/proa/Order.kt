package com.anamelyilma.proa

import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectDragGesturesAfterLongPress
import androidx.compose.foundation.gestures.scrollBy
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.composed
import androidx.compose.ui.draw.clip
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.launch

private val orders = listOf("date" to "By date", "manual" to "My order", "priority" to "By priority", "name" to "By name")

/** The orders of the desktop. Tasks without a date come last by date. */
fun sortTasks(tasks: List<Task>, by: String): List<Task> = when (by) {
    "date" -> tasks.sortedBy { it.startDate.ifEmpty { "9999" } }
    "priority" -> tasks.sortedBy { listOf(HIGH, MEDIUM, LOW).indexOf(it.priority) }
    "name" -> tasks.sortedBy { it.title.lowercase() }
    else -> tasks.sortedBy { it.sortOrder }
}

@Composable
fun SortMenu() {
    var open by remember { mutableStateOf(false) }
    Box {
        Row(Modifier.clip(Round).clickable { open = true }.padding(horizontal = 8.dp).heightIn(min = 48.dp), verticalAlignment = Alignment.CenterVertically) {
            Text(orders.first { it.first == Prefs.sort }.second, color = pal.text, fontSize = 15.sp)
            Icon(Icons.Down, "Choose the order", Modifier.padding(start = 4.dp).size(18.dp), pal.muted)
        }
        DropdownMenu(open, { open = false }) {
            for ((value, name) in orders) DropdownMenuItem({ Body(name, weight = if (value == Prefs.sort) FontWeight.SemiBold else null) }, { Prefs.sort(value); open = false })
        }
    }
}

/** Moving a task by holding and dragging it, in "My order". */
class DragOrder(val list: LazyListState) {
    var id by mutableStateOf<String?>(null)
    var order by mutableStateOf<List<String>?>(null) // as it looks now; null when nothing was moved
    var shift by mutableFloatStateOf(0f)

    fun arranged(tasks: List<Task>): List<Task> {
        val places = order?.withIndex()?.associate { it.value to it.index } ?: return tasks
        return tasks.sortedBy { places[it.id] ?: Int.MAX_VALUE }
    }
}

fun Modifier.dragToOrder(drag: DragOrder, ids: List<String>, on: Boolean): Modifier = if (!on) this else composed {
    val now by rememberUpdatedState(ids)
    val touch = LocalHapticFeedback.current
    val scope = rememberCoroutineScope()
    pointerInput(drag) {
        var first = 0 // the place in the whole list where the tasks start
        fun end(save: Boolean) {
            val moved = drag.order
            drag.id = null
            drag.shift = 0f
            if (save && moved != null && moved != now) Store.change<Unit>({ drag.order = null }) { reorder(moved) } else drag.order = null
        }
        detectDragGesturesAfterLongPress(
            onDragStart = { at ->
                val item = drag.list.layoutInfo.visibleItemsInfo.firstOrNull { at.y.toInt() in it.offset..(it.offset + it.size) && it.key in now }
                if (item != null) {
                    touch.performHapticFeedback(HapticFeedbackType.LongPress)
                    drag.order = now
                    drag.id = item.key as String
                    first = item.index - now.indexOf(item.key)
                }
            },
            onDragEnd = { end(true) },
            onDragCancel = { end(false) },
            onDrag = { change, amount ->
                val id = drag.id
                val order = drag.order
                if (id != null && order != null) {
                    change.consume()
                    drag.shift += amount.y
                    val info = drag.list.layoutInfo
                    val me = info.visibleItemsInfo.firstOrNull { it.key == id }
                    val at = order.indexOf(id)
                    if (me != null && me.index == first + at) { // the last move is on the screen
                        val middle = me.offset + drag.shift + me.size / 2
                        val other = info.visibleItemsInfo.firstOrNull { it.key != id && it.key in order && middle.toInt() in it.offset..(it.offset + it.size) }
                        if (other != null) {
                            val to = order.indexOf(other.key)
                            drag.order = order.toMutableList().apply { add(to, removeAt(at)) }
                            val place = if (to > at) other.offset + other.size - me.size else other.offset
                            drag.shift += me.offset - place
                        }
                        val edge = 90.dp.toPx()
                        val y = change.position.y
                        if (y < edge) scope.launch { drag.shift += drag.list.scrollBy(-24f) }
                        else if (y > info.viewportSize.height - 2 * edge) scope.launch { drag.shift += drag.list.scrollBy(24f) }
                    }
                }
            },
        )
    }
}
