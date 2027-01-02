package com.anamelyilma.proa

import android.content.Intent
import android.os.Bundle
import android.text.format.DateFormat
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import java.time.LocalDate
import java.time.LocalDateTime

/** The question on the screen when the phone is opened after a reminder rang. It shows nothing on the lock screen. */
class PopupActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        hours24 = DateFormat.is24HourFormat(this)
        setContent {
            val data by Store.data.collectAsState()
            val waiting = remember(data) { data?.rings?.filter { it.waiting }?.sortedBy { it.at } }
            if (waiting != null && waiting.isEmpty()) LaunchedEffect(Unit) { finish() }
            ProATheme {
                Box(Modifier.fillMaxSize().pointerInput(Unit) { detectTapGestures { finish() } }.safeDrawingPadding().padding(16.dp), Alignment.Center) {
                    if (!waiting.isNullOrEmpty()) Column(
                        Modifier.widthIn(max = 480.dp).fillMaxWidth().clip(RoundedCornerShape(24.dp)).background(pal.bg).pointerInput(Unit) { detectTapGestures {} }
                            .verticalScroll(rememberScrollState()).padding(12.dp),
                        Arrangement.spacedBy(12.dp),
                    ) {
                        Small(if (waiting.size == 1) "Do you remember this?" else "Do you remember these?", Modifier.padding(start = 12.dp, top = 8.dp), weight = FontWeight.Medium)
                        for (ring in waiting) key(ring.id) { Question(ring) }
                    }
                }
            }
        }
    }

    @Composable
    private fun Question(ring: Ring) = Column(Modifier.fillMaxWidth().clip(Round).background(pal.surface).padding(start = 12.dp, top = 14.dp, end = 12.dp)) {
        Column(Modifier.fillMaxWidth().clip(Round).clickable(onClickLabel = "Open") {
            startActivity(Intent(this@PopupActivity, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP)
                .putExtra(Reminders.EXTRA_TASK, ring.task.id).putExtra(Reminders.EXTRA_SUBTASK, ring.sub?.id))
            finish()
        }.padding(horizontal = 4.dp)) {
            Body(ring.title, weight = FontWeight.SemiBold, lines = 4)
            val today = LocalDate.now().toString()
            val at = ring.at!!
            val day = ring.sub?.startDate?.ifEmpty { null } ?: ring.task.startDate
            Small(
                listOfNotNull(
                    ring.sub?.let { "In ${ring.task.title}" }, "For ${shortDay(day, today).replaceFirstChar { c -> if (c in "TY") c.lowercaseChar() else c }}".takeIf { day.isNotEmpty() },
                    "Reminder " + shortDay(at.toLocalDate().toString(), today).let { if (it == "Today") "" else "$it, " } + clock(at),
                ).joinToString("  ·  "),
                Modifier.padding(top = 2.dp, bottom = 14.dp),
            )
        }
        AnswerButtons(ring) { minutes ->
            Reminders.clear(applicationContext, ring.id)
            Store.change<Unit> { if (minutes == null) answer(ring.id) else later(ring.id, minutes) }
        }
    }
}
