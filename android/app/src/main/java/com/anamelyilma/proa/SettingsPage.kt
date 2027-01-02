package com.anamelyilma.proa

import android.content.ActivityNotFoundException
import android.content.Intent
import android.media.RingtoneManager
import android.net.Uri
import android.os.Build
import android.provider.Settings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Switch
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.sp
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.IOException
import java.time.LocalDate

@Composable
private fun Setting(name: String, options: List<String>, chosen: Int, onChoose: (Int) -> Unit) {
    GroupTitle(name)
    Choices(options, chosen, Modifier.padding(horizontal = 12.dp), onChoose)
}

@Composable
fun SettingsPage(ui: Ui, data: Data) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val latest by rememberUpdatedState(data)

    val export = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("application/json")) { uri ->
        if (uri != null) scope.launch {
            val saved = runCatching {
                withContext(Dispatchers.IO) {
                    val text = exportJson(latest, Prefs.json()).toByteArray()
                    (context.contentResolver.openOutputStream(uri, "wt") ?: throw IOException("no file")).use { it.write(text) }
                }
            }.isSuccess
            ui.say(if (saved) "Backup saved: ${latest.tasks.size} tasks" else "The backup could not be saved")
        }
    }
    val restore = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri != null) scope.launch {
            val backup = runCatching {
                withContext(Dispatchers.IO) {
                    parseBackup((context.contentResolver.openInputStream(uri) ?: throw IOException("no file")).use { it.readBytes().decodeToString() })
                }
            }.getOrNull()
            if (backup == null) ui.say("This file is not a ProA backup. Nothing was changed")
            else Store.change<Int>({ n -> scope.launch { ui.say(if (n == 0) "Nothing was missing" else "$n tasks added back") } }) { import(backup) }
        }
    }

    Column {
        BackBar(ui)
        Column(Modifier.verticalScroll(rememberScrollState()).padding(bottom = 120.dp)) {
            PageTitle("Settings", "")
            val themes = listOf("light", "dark", "system")
            Setting("Theme", listOf("Light", "Dark", "System"), themes.indexOf(Prefs.theme)) { Prefs.theme(themes[it]) }
            Setting("Calendar", listOf("Gregorian", "Ethiopian"), if (Prefs.ethiopian) 1 else 0) { Prefs.ethiopian(it == 1) }
            Setting("Week starts on", listOf("Sunday", "Monday"), Prefs.weekStart) { Prefs.weekStart(it) }
            Row(
                Modifier.padding(horizontal = 12.dp).padding(top = 16.dp).fillMaxWidth().clip(Round).background(pal.surface)
                    .toggleable(Prefs.showSubtasks, role = Role.Switch) { Prefs.showSubtasks(it) }.padding(horizontal = 16.dp, vertical = 8.dp).heightIn(min = 48.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Body("Show sub-tasks in lists", Modifier.weight(1f))
                Switch(Prefs.showSubtasks, null)
            }

            ReminderSettings(ui)

            SyncSettings()

            GroupTitle("Backup", modifier = Modifier.padding(top = 8.dp))
            Column(Modifier.padding(horizontal = 12.dp).fillMaxWidth().clip(Round).background(pal.surface).padding(16.dp, 14.dp, 16.dp, 4.dp)) {
                Small("Save a backup file now and then, in case you lose this phone. Restoring adds back missing tasks and never changes the ones you have.")
                Row(Modifier.offset(x = (-12).dp)) {
                    TextButton("Save backup") { export.launch("proa-backup-${ui.today}.json") }
                    TextButton("Restore") { restore.launch(arrayOf("application/json", "application/octet-stream", "text/*")) }
                }
            }
            val version = remember { context.packageManager.getPackageInfo(context.packageName, 0).versionName }
            Small("ProA $version  ·  ${data.tasks.size} ${if (data.tasks.size == 1) "task" else "tasks"}", Modifier.padding(20.dp))
        }
    }
}

@Composable
private fun Toggle(name: String, on: Boolean, detail: String = "", onChange: (Boolean) -> Unit) = Row(
    Modifier.fillMaxWidth().toggleable(on, role = Role.Switch, onValueChange = onChange).padding(horizontal = 16.dp, vertical = 8.dp).heightIn(min = 48.dp),
    verticalAlignment = Alignment.CenterVertically,
) {
    Column(Modifier.weight(1f).padding(end = 12.dp)) { Body(name); if (detail.isNotEmpty()) Small(detail) }
    Switch(on, null)
}

@Composable
private fun ReminderSettings(ui: Ui) {
    val context = LocalContext.current
    val alerts = listOf("sound", "alarm", "quiet")
    var open by remember { mutableStateOf("") }
    val chosen = if (Prefs.sound.isEmpty()) Reminders.defaultSound() else Uri.parse(Prefs.sound)
    val soundName by produceState("", Prefs.sound, Prefs.alert) {
        value = withContext(Dispatchers.IO) { runCatching { RingtoneManager.getRingtone(context, chosen)?.getTitle(context) }.getOrNull() ?: "Phone's sound" }
    }
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
        @Suppress("DEPRECATION") // the newer call needs Android 13
        val uri = result.data?.getParcelableExtra<Uri>(RingtoneManager.EXTRA_RINGTONE_PICKED_URI)
        if (uri != null) Prefs.sound(uri.toString())
    }

    GroupTitle("How to remind me", modifier = Modifier.padding(top = 8.dp))
    Choices(listOf("Sound", "Alarm", "No sound"), alerts.indexOf(Prefs.alert), Modifier.padding(horizontal = 12.dp)) { Prefs.alert(alerts[it]) }
    Small(
        when (Prefs.alert) {
            "alarm" -> "Rings on like an alarm until you open or answer it, also when the phone is on silent."
            "quiet" -> "Shows a message without a sound."
            else -> "Plays one short sound. Stays quiet when the phone is on silent."
        }, Modifier.padding(horizontal = 20.dp, vertical = 10.dp),
    )
    Group {
        if (Prefs.alert != "quiet") Field(Icons.Bell, pal.purple, "Sound", soundName) {
            val type = if (Prefs.alert == "alarm") RingtoneManager.TYPE_ALARM else RingtoneManager.TYPE_NOTIFICATION
            val intent = Intent(RingtoneManager.ACTION_RINGTONE_PICKER).putExtra(RingtoneManager.EXTRA_RINGTONE_TYPE, type)
                .putExtra(RingtoneManager.EXTRA_RINGTONE_SHOW_SILENT, false).putExtra(RingtoneManager.EXTRA_RINGTONE_EXISTING_URI, chosen)
            try { pick.launch(intent) } catch (e: ActivityNotFoundException) { ui.say("This phone has no sound list") }
        }
        Field(Icons.Repeat, pal.accent, "Until I say yes", againText(ASK_SETTINGS), menu = {
            DropdownMenu(open == "again", { open = "" }) { for ((minutes, name) in rings) DropdownMenuItem({ Body(name) }, { Prefs.remindEvery(minutes); open = "" }) }
        }) { open = "again" }
        Field(Icons.Undo, pal.blue, "Later, on the same day", minutesText(Prefs.laterSameDay), menu = {
            DropdownMenu(open == "same", { open = "" }) { for (m in laters) DropdownMenuItem({ Body(minutesText(m)) }, { Prefs.laterSameDay(m); open = "" }) }
        }) { open = "same" }
        Field(Icons.Undo, pal.blue, "Later, days before", minutesText(Prefs.laterEarly), menu = {
            DropdownMenu(open == "early", { open = "" }) { for (m in laters) DropdownMenuItem({ Body(minutesText(m)) }, { Prefs.laterEarly(m); open = "" }) }
        }) { open = "early" }
        Toggle("Vibrate", Prefs.vibrate) { Prefs.vibrate(it) }
        Line(16)
        Toggle("Let me sleep", Prefs.quietNight, "No repeated rings from 10 PM to 7 AM") { Prefs.quietNight(it) }
        Line(16)
        if (!Reminders.canPopUp(context)) {
            Field(Icons.Bell, pal.ochre, "Popup when I open my phone", "Off. Turn on", last = true) {
                if (Build.VERSION.SDK_INT >= 34) context.startActivity(Intent(Settings.ACTION_MANAGE_APP_USE_FULL_SCREEN_INTENT, Uri.fromParts("package", context.packageName, null)))
            }
            Line(16)
        }
        Box(Modifier.padding(horizontal = 4.dp)) { TextButton("Try it now") { ui.tryReminder() } }
    }
}

@Composable
private fun SyncSettings() {
    var link by remember { mutableStateOf("") }
    var help by remember { mutableStateOf(false) }
    val keys = LocalFocusManager.current
    GroupTitle("Sync with my PC", modifier = Modifier.padding(top = 8.dp))
    Column(Modifier.padding(horizontal = 12.dp).fillMaxWidth().clip(Round).background(pal.surface).padding(16.dp, 14.dp, 16.dp, 6.dp)) {
        val ask = Sync.ask
        when {
            ask != null -> {
                Body("Create the tables?", weight = FontWeight.Medium)
                Small("This database has no tables for ProA yet. ProA can make them now, in their own place named todo_calendar. Nothing else in the database changes.", Modifier.padding(top = 4.dp))
                Row(Modifier.offset(x = (-12).dp)) {
                    TextButton("Create tables") { Sync.connect(ask, create = true) }
                    TextButton("Cancel", pal.muted) { Sync.cancelAsk() }
                }
            }
            Sync.on -> {
                Body(if (Sync.busy.isNotEmpty()) Sync.busy else if (Sync.problem.isNotEmpty()) "Waiting" else "Connected", weight = FontWeight.Medium)
                Small(Sync.host, Modifier.padding(top = 2.dp))
                val last = parseReminder(Sync.lastSync)
                if (last != null) Small("Last synced " + shortDay(last.toLocalDate().toString(), LocalDate.now().toString()).replaceFirstChar { if (it in "TY") it.lowercaseChar() else it } + ", " + clock(last))
                Small("Syncs by itself: a few seconds after a change, and when the internet is back.", Modifier.padding(top = 6.dp))
                Row(Modifier.offset(x = (-12).dp)) {
                    TextButton("Sync now") { Sync.now() }
                    TextButton("Disconnect", pal.muted) { Sync.disconnect() }
                }
            }
            else -> {
                Small("Paste the same database link as in ProA on your PC. Your tasks are then the same on both. Without it, ProA works fully offline.")
                BasicTextField(
                    link, { link = it }, Modifier.padding(top = 12.dp).fillMaxWidth().clip(Round).background(pal.bg).padding(start = 16.dp, end = 4.dp).heightIn(min = 54.dp).semantics { contentDescription = "Database link" },
                    textStyle = TextStyle(pal.text, 16.sp), singleLine = true, cursorBrush = SolidColor(pal.accent), visualTransformation = PasswordVisualTransformation(),
                    keyboardOptions = KeyboardOptions(autoCorrectEnabled = false, keyboardType = KeyboardType.Password, imeAction = ImeAction.Done),
                    keyboardActions = KeyboardActions(onDone = { keys.clearFocus(); Sync.connect(link) }),
                    decorationBox = { field ->
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Box(Modifier.weight(1f)) { if (link.isEmpty()) Body("postgresql://…", color = pal.muted); field() }
                            if (link.isNotEmpty()) IconButton(Icons.Close, "Clear", size = 18) { link = "" } // hidden text is hard to correct
                        }
                    },
                )
                Row(Modifier.offset(x = (-12).dp)) {
                    TextButton(Sync.busy.ifEmpty { "Connect" }) { keys.clearFocus(); Sync.connect(link) }
                    TextButton(if (help) "Hide help" else "Where is my link?", pal.muted) { help = !help }
                }
                if (help) Small(
                    "1. Open your project on supabase.com and tap Connect.\n2. Choose Session pooler and copy the whole link. It ends with :5432/postgres.\n" +
                        "3. In it, replace [YOUR-PASSWORD] with your database password.\n4. Paste it here and tap Connect.\n\n" +
                        "The link holds your database password, so never send it in a chat. ProA keeps it encrypted on this phone.",
                    Modifier.padding(bottom = 10.dp),
                )
            }
        }
        if (Sync.problem.isNotEmpty()) Small(Sync.problem, Modifier.padding(bottom = 10.dp), pal.late)
    }
    LaunchedEffect(Sync.on) { if (Sync.on) link = "" }
}
