package com.anamelyilma.proa

import android.Manifest
import android.content.Intent
import android.graphics.Color.TRANSPARENT
import android.os.Build
import android.os.Bundle
import android.text.format.DateFormat
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.core.updateTransition
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.material3.ripple
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.unit.IntOffset
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.clickable
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.lifecycleScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.time.LocalDate
import java.time.LocalDateTime

const val HOME = 0
const val LISTS = 1
const val CALENDAR = 2
const val REMINDERS = 3

private val Bar = RoundedCornerShape(32.dp)

sealed interface Page {
    data class Details(val id: String) : Page
    data class Sub(val task: String, val id: String) : Page
    data class Day(val day: String) : Page
    data class OneList(val id: String) : Page
    data object Search : Page
    data object Settings : Page
}

class Message(val text: String, val undo: (() -> Unit)?)

/** What is on the screen now. */
class Ui(private val activity: MainActivity) {
    var tab by mutableIntStateOf(HOME)
    var all by mutableStateOf(false) // Home shows all tasks, not only today's
    val pages = mutableStateListOf<Page>()
    var adding by mutableStateOf(false)
    var addingTo by mutableStateOf<String?>(null) // the task without sub-tasks that is getting its first one
    var message by mutableStateOf<Message?>(null)
    var now by mutableStateOf(LocalDateTime.now())
    var canNotify by mutableStateOf(true)
    val today by derivedStateOf { now.toLocalDate().toString() }

    /** The date a new task gets here; "" for none. */
    val addDay: String get() = (pages.lastOrNull() as? Page.Day)?.day ?: if (tab == LISTS || tab == HOME && all) "" else today

    /** The list a new task goes to here, or null. */
    val addList: String? get() = (pages.lastOrNull() as? Page.OneList)?.id

    /** Ends typing. The pages behind an open one stay alive, and so would the cursor of a text that is being edited there. */
    var leaveText: () -> Unit = {}

    fun open(page: Page) { leaveText(); if (pages.lastOrNull() != page) pages.add(page) }
    fun back() { leaveText(); pages.removeLastOrNull() }
    fun say(text: String, undo: (() -> Unit)? = null) { message = Message(text, undo) }

    /** "Yes, I remember", or later: ring again in so many minutes. */
    fun answer(ring: Ring, later: Int?) {
        Reminders.clear(activity, ring.id)
        Store.change<Unit> { if (later == null) answer(ring.id) else later(ring.id, later) }
        if (later != null) say("I will remind you in ${minutesText(later)}")
    }

    fun toggle(s: Subtask) {
        Reminders.clear(activity, s.id)
        Store.change<Unit> { editSubtask(s.id) { it.copy(done = !it.done) } }
    }

    fun delete(s: Subtask) {
        Reminders.clear(activity, s.id)
        Store.change<Unit> { delete("subtasks", s.id) }
        say("Sub-task deleted") { Store.change<Unit> { restore("subtasks", s.id) } }
    }

    /** Lets the user hear a reminder. */
    fun tryReminder() {
        if (Reminders.canNotify(activity)) Reminders.tryOut(activity)
        else if (Build.VERSION.SDK_INT >= 33 && !activity.shouldShowRequestPermissionRationale(Manifest.permission.POST_NOTIFICATIONS)) activity.askNotifications()
        else say("Turn on notifications for ProA first")
    }

    fun toggle(task: Task, today: String) {
        Reminders.clear(activity, task)
        Store.change<String?>({ next ->
            activity.runOnUiThread {
                say(if (task.done) "Task reopened" else if (next != null) "Done. The next one is ready" else "Done") {
                    Store.change<Unit> { undoToggle(task.id, next) }
                }
            }
        }) { toggle(task.id, today) }
    }

    fun delete(task: Task) {
        Reminders.clear(activity, task)
        Store.change<Unit> { delete("tasks", task.id) }
        say("Task deleted") { Store.change<Unit> { restore("tasks", task.id) } }
    }

    /** Asks for notifications the first time a reminder is set. */
    fun reminderSet() { if (!Reminders.canNotify(activity)) activity.askNotifications() }
}

class MainActivity : ComponentActivity() {
    private lateinit var ui: Ui
    private val permission = registerForActivityResult(ActivityResultContracts.RequestPermission()) { ui.canNotify = Reminders.canNotify(this) }

    fun askNotifications() { if (Build.VERSION.SDK_INT >= 33) permission.launch(Manifest.permission.POST_NOTIFICATIONS) }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        ui = Ui(this)
        if (savedInstanceState == null) openTask(intent)
        setContent {
            val dark = isDark()
            DisposableEffect(dark) {
                val bars = SystemBarStyle.auto(TRANSPARENT, TRANSPARENT) { dark }
                enableEdgeToEdge(bars, bars)
                if (Build.VERSION.SDK_INT >= 29) window.isNavigationBarContrastEnforced = false
                onDispose {}
            }
            ProATheme { Screen(ui) }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        openTask(intent)
    }

    override fun onResume() {
        super.onResume()
        hours24 = DateFormat.is24HourFormat(this)
        ui.now = LocalDateTime.now()
        ui.canNotify = Reminders.canNotify(this)
        Store.scope.launch { Reminders.fireDue(applicationContext) }
        following = lifecycleScope.launch { while (Sync.on) { Sync.now().join(); delay(60_000) } } // changes of the PC, while the app is open
    }

    private var following: Job? = null

    override fun onPause() {
        super.onPause()
        following?.cancel()
    }

    private fun openTask(intent: Intent) { 
        val task = intent.getStringExtra(Reminders.EXTRA_TASK) ?: return
        val sub = intent.getStringExtra(Reminders.EXTRA_SUBTASK)
        ui.adding = false
        ui.open(if (sub != null) Page.Sub(task, sub) else Page.Details(task))
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Screen(ui: Ui) {
    val data by Store.data.collectAsState()
    val typing = LocalFocusManager.current
    SideEffect { ui.leaveText = { typing.clearFocus() } }
    val keyboard = WindowInsets.isImeVisible
    var wasOpen by remember { mutableStateOf(false) }
    LaunchedEffect(keyboard) { // closing the keyboard means that the typing is done, so the cursor goes too
        if (wasOpen && !keyboard) typing.clearFocus()
        wasOpen = keyboard
    }
    LaunchedEffect(Unit) { Store.problems.collect { ui.say(it) } }
    LaunchedEffect(Unit) {
        while (true) { // the day changes at midnight, and reminders become missed
            ui.now = LocalDateTime.now()
            delay(60_000L - ui.now.second * 1000L)
        }
    }
    BackHandler(ui.pages.isNotEmpty() || ui.tab != HOME) { if (ui.pages.isNotEmpty()) ui.back() else ui.tab = HOME }

    Box(Modifier.fillMaxSize().background(pal.bg)) {
        val now = data
        if (now != null) {
            val page = ui.pages.lastOrNull()
            val body = Modifier.fillMaxSize().windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Horizontal + WindowInsetsSides.Top)).imePadding()
            val over = updateTransition(page, "page")
            val bare = over.currentState == null || over.targetState == null
            Box(body.layout { tabs, room -> // kept under an open page, but not drawn
                val p = tabs.measure(room)
                layout(p.width, p.height) { if (bare) p.place(0, 0) }
            }) { Tabs(ui, now) }
            var depth by remember { mutableIntStateOf(0) }
            val deeper = ui.pages.size >= depth
            SideEffect { depth = ui.pages.size }
            over.AnimatedContent(transitionSpec = {
                val way = if (deeper) 1 else -1
                (slideInHorizontally(tween(220)) { way * it / 6 } + fadeIn(tween(160))) togetherWith
                    (slideOutHorizontally(tween(220)) { -way * it / 6 } + fadeOut(tween(160)))
            }) { shown ->
                if (shown != null) Box(Modifier.background(pal.bg).then(body)) {
                    when (shown) {
                        is Page.Details -> DetailsPage(ui, now, shown.id)
                        is Page.Sub -> SubtaskPage(ui, now, shown)
                        is Page.Day -> DayPage(ui, now, shown.day)
                        is Page.OneList -> ListPage(ui, now, shown.id)
                        Page.Search -> SearchPage(ui, now)
                        Page.Settings -> SettingsPage(ui, now)
                    }
                }
            }
            // Keeps the phone's own buttons readable over a long list
            Box(Modifier.align(Alignment.BottomCenter).fillMaxWidth().windowInsetsBottomHeight(WindowInsets.navigationBars).background(pal.bg))
            Column(Modifier.align(Alignment.BottomCenter).navigationBarsPadding().padding(bottom = 12.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                MessageBar(ui)
                if (page == null || page is Page.Day || page is Page.OneList) BottomBar(ui, page == null)
            }
            if (ui.adding) AddSheet(ui, now)
        }
    }
}

private val tabs = listOf("Home" to { Icons.Home }, "Lists" to { Icons.List }, "Calendar" to { Icons.Calendar }, "Reminders" to { Icons.Bell })

/**
 * The pages of the bottom bar. They are made ahead, just after the start, and then kept,
 * so a tap only has to move them and never waits for a page to be built.
 */
@Composable
private fun Tabs(ui: Ui, data: Data) {
    val ready = remember { mutableStateListOf(ui.tab) }
    LaunchedEffect(Unit) { delay(500); for (i in tabs.indices) { if (i !in ready) ready.add(i); delay(120) } }
    if (ui.tab !in ready) SideEffect { ready.add(ui.tab) }
    val last = remember { intArrayOf(ui.tab) }
    val way = remember(ui.tab) { ui.tab.compareTo(last[0]).also { last[0] = ui.tab } } // from the right, the left, or not at all
    val enter = remember(ui.tab) { Animatable(if (way == 0) 1f else 0f) }
    val keys = LocalFocusManager.current
    LaunchedEffect(enter) {
        if (way != 0) keys.clearFocus()
        enter.animateTo(1f, tween(220, easing = FastOutSlowInEasing))
    }
    for (i in tabs.indices) if (i in ready) key(i) {
        val on = i == ui.tab
        var shown by remember { mutableStateOf(data) }
        if (on && shown !== data) shown = data // a hidden page does no work until it is opened
        Box(
            Modifier.fillMaxSize().layout { page, room ->
                val p = page.measure(room)
                layout(p.width, p.height) {
                    if (on) p.placeWithLayer(0, 0) {
                        alpha = .3f + .7f * enter.value
                        translationX = (1 - enter.value) * 48.dp.toPx() * way
                    }
                }
            },
        ) {
            when (i) {
                HOME -> HomePage(ui, if (on) data else shown)
                LISTS -> ListsPage(ui, if (on) data else shown)
                CALENDAR -> CalendarPage(ui, if (on) data else shown)
                REMINDERS -> RemindersPage(ui, if (on) data else shown)
            }
        }
    }
}

@Composable
private fun BottomBar(ui: Ui, withTabs: Boolean) = Row(
    Modifier.widthIn(max = 560.dp).fillMaxWidth().padding(horizontal = 12.dp), Arrangement.spacedBy(10.dp, Alignment.End), Alignment.CenterVertically,
) {
    if (withTabs) BoxWithConstraints(Modifier.weight(1f).height(64.dp).clip(Bar).background(pal.raised).border(1.dp, pal.line, Bar).padding(5.dp)) {
        val width = maxWidth / tabs.size
        val at by animateDpAsState(width * ui.tab, spring(dampingRatio = .85f, stiffness = 700f), label = "tab")
        Box(Modifier.offset { IntOffset(at.roundToPx(), 0) }.width(width).fillMaxHeight().clip(Bar).background(pal.accent))
        Row(Modifier.fillMaxSize()) {
            tabs.forEachIndexed { i, (name, icon) ->
                val on = ui.tab == i
                val ink by animateColorAsState(if (on) pal.onAccent else pal.muted, tween(160), label = "ink")
                Column(
                    Modifier.weight(1f).fillMaxHeight().clip(Bar).selectable(on, role = Role.Tab) { ui.tab = i },
                    Arrangement.Center, Alignment.CenterHorizontally,
                ) {
                    Icon(icon(), null, Modifier.size(21.dp), ink)
                    Text(name, Modifier.padding(top = 2.dp), ink, 12.sp, fontWeight = FontWeight.Medium, maxLines = 1, softWrap = false, lineHeight = 15.sp)
                }
            }
        }
    }
    val press = remember { MutableInteractionSource() }
    val down by press.collectIsPressedAsState()
    val size by animateFloatAsState(if (down) .9f else 1f, tween(90), label = "press")
    Box(
        Modifier.size(64.dp).graphicsLayer { scaleX = size; scaleY = size }.clip(CircleShape).background(pal.accent)
            .clickable(press, ripple(), role = Role.Button) { ui.leaveText(); ui.adding = true },
        Alignment.Center,
    ) { Icon(Icons.Plus, "Add task", Modifier.size(28.dp), pal.onAccent) }
}

@Composable
private fun MessageBar(ui: Ui) {
    val message = ui.message
    var last by remember { mutableStateOf<Message?>(null) }
    if (message != null) last = message
    LaunchedEffect(message) { if (message != null) { delay(6000); if (ui.message === message) ui.message = null } }
    AnimatedVisibility(message != null, enter = fadeIn(tween(140)), exit = fadeOut(tween(140))) {
        val shown = last ?: return@AnimatedVisibility
        Row(
            Modifier.padding(horizontal = 16.dp).padding(bottom = 12.dp).clip(Round).background(pal.text).padding(start = 16.dp, end = 4.dp)
                .heightIn(min = 48.dp).semantics { liveRegion = LiveRegionMode.Polite },
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(shown.text, Modifier.weight(1f, fill = false).padding(vertical = 8.dp), pal.bg, 15.sp)
            if (shown.undo != null) TextButton("Undo", pal.bg) { shown.undo.invoke(); ui.message = null }
            else Spacer(Modifier.width(12.dp))
        }
    }
}
