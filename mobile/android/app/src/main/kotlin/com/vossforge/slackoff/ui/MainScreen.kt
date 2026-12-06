// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The pages of the app and the bar that leads to them. A page opened from
// another one lies on top of it, with the way back above. The bar is part of
// the screen's bottom edge: nothing floats over what the owner reads.

package com.vossforge.slackoff.ui

import android.content.Intent
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.isImeVisible
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.runtime.snapshots.SnapshotStateList
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.vossforge.slackoff.Phone
import com.vossforge.slackoff.Shown
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.Tabs
import com.vossforge.slackoff.model.endedSignIn
import kotlinx.coroutines.delay

/**
 * A page named at the start, which is how the pictures of the pages are taken:
 * `adb shell am start -n com.vossforge.slackoff/.MainActivity --es page projects --es project p1`.
 *
 * @property changesTab "tests" opens a pull request's changes at its tests.
 * @property wholeFile a file of the pull request [changes], whole; [allFiles] "yes" for the list of all its files.
 * @property askReview "yes" opens the pull request's ask for a review.
 * @property ask "yes" opens the question to the assistant on the [page].
 * @property writeDocument "yes" opens the document asked of the assistant on the [project]'s page.
 * @property taskPart "ticket", "plan" or "close": the part of the [task] that opens.
 * @property picker "yes" opens the choice of who answers on the assistant's page.
 */
data class Launch(
    val page: String? = null,
    val task: String? = null,
    val chat: String? = null,
    val errors: String? = null,
    val project: String? = null,
    val note: String? = null,
    val changes: String? = null,
    val thread: String? = null,
    val review: String? = null,
    val card: String? = null,
    val systemPart: String? = null,
    val changesTab: String? = null,
    val wholeFile: String? = null,
    val allFiles: String? = null,
    val askReview: String? = null,
    val ask: String? = null,
    val writeDocument: String? = null,
    val taskPart: String? = null,
    val picker: String? = null,
) {
    companion object {
        fun of(intent: Intent?): Launch {
            fun asked(name: String) = intent?.getStringExtra(name)?.takeIf { it.isNotEmpty() }
            return Launch(
                asked("page"), asked("task"), asked("chat"), asked("errors"), asked("project"), asked("note"),
                asked("changes"), asked("thread"), asked("review"), asked("card"), asked("systemPart"),
                asked("changesTab"), asked("wholeFile"), asked("allFiles"), asked("askReview"), asked("ask"), asked("writeDocument"),
                asked("taskPart"), asked("picker"),
            )
        }
    }
}

/** What was named at the start, for the parts of pages that open by it. */
val LocalLaunch = staticCompositionLocalOf { Launch() }

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun MainScreen(phone: Phone, shown: Shown, launch: Launch) {
    // the page stays when the phone turns or changes between light and dark
    var page by rememberSaveable { mutableStateOf(if (launch.page == "settings") "system" else launch.page ?: if (launch.project != null) "projects" else "home") }
    val stacks = remember {
        mapOf(
            "home" to places(
                launch.task?.let { Place.Task(it) } ?: launch.chat?.let { Place.Chat(it) } ?: launch.errors?.let { Place.Errors },
            ),
            "pulls" to places(
                launch.changes?.let { Place.Changes(it, launch.thread) } ?: launch.review?.let { Place.Review(it) },
                launch.changes?.let { id -> launch.wholeFile?.let { Place.Code(id, it) } ?: launch.allFiles?.let { Place.Code(id) } },
            ),
            "projects" to places(launch.project?.let { Place.Project(it) }, launch.project?.let { p -> launch.note?.let { Place.Note(p, it) } }),
            "assistant" to places(),
            "team" to places(),
            "system" to places(if (launch.page == "settings") Place.Settings else null),
        )
    }
    val snapshot = shown.snapshot
    val canAsk = snapshot?.can("assistant") ?: false
    val canPull = snapshot?.can("pulls") ?: false
    val teamOn = snapshot?.settings?.team?.on ?: false
    Tabs.kept(page, snapshot).let { if (it != page) page = it }
    val stack = stacks.getValue(page)
    val saved = rememberSaveableStateHolder()
    // the part of the System page a step on another page leads to
    var systemAt by rememberSaveable { mutableStateOf(launch.systemPart) }

    // back leads down the page's stack, then to Home
    BackHandler(enabled = stack.isNotEmpty() || page != "home") {
        if (stack.isNotEmpty()) stack.removeAt(stack.lastIndex) else page = "home"
    }

    val ways = remember(page) {
        Ways(
            go = { stack.add(it) },
            back = { if (stack.isNotEmpty()) stack.removeAt(stack.lastIndex) },
            home = {
                stacks.getValue("home").clear()
                page = "home"
            },
            system = { part ->
                stacks.getValue("system").clear()
                systemAt = part
                page = "system"
            },
            team = {
                stacks.getValue("team").clear()
                page = "team"
            },
            tab = { id, to ->
                stacks[id]?.let { s ->
                    s.clear()
                    to?.let { s.add(it) }
                    page = id
                }
            },
        )
    }

    CompositionLocalProvider(LocalPhone provides phone, LocalShown provides shown, LocalWays provides ways, LocalLaunch provides launch) {
        Column(Modifier.fillMaxSize().background(palette.paper)) {
            Box(Modifier.weight(1f)) {
                val top = stack.lastOrNull()
                // every page keeps where it was scrolled to while another one lies on it
                saved.SaveableStateProvider("$page/${stack.size}/$top") {
                    if (top == null) {
                        when (page) {
                            "pulls" -> PullsScreen()
                            "projects" -> ProjectsScreen()
                            "assistant" -> AssistantScreen()
                            "system" -> SystemScreen(systemAt)
                            "team" -> TeamScreen()
                            else -> HomeScreen(phone, shown, launch.card)
                        }
                    } else {
                        Opened(top)
                    }
                }
            }
            NoticeBar(phone, shown)
            if (!WindowInsets.isImeVisible) { // the keyboard is up: the bar gives its room to what is being typed
                val line = palette.line
                Row(
                    Modifier
                        .fillMaxWidth()
                        .background(palette.surface)
                        .drawBehind { drawRect(line, size = Size(size.width, 1.dp.toPx())) },
                ) {
                    val tab = @Composable { id: String, name: String, icon: DrawScope.(Color) -> Unit, mark: Boolean ->
                        Tab(name, icon, page == id, mark) {
                            if (page != id) page = id else stacks.getValue(id).clear() // a second press leads to the page's top
                        }
                    }
                    tab("home", "Home", { house(it) }, false)
                    if (canPull) tab("pulls", "Pull requests", { branchIcon(it) }, false)
                    tab("projects", "Projects", { grid(it) }, false)
                    if (canAsk) tab("assistant", "Assistant", { spark(it) }, false)
                    if (teamOn) tab("team", "Team", { people(it) }, false)
                    tab("system", "System", { sliders(it) }, snapshot?.endedSignIn != null)
                }
            }
        }
    }
}

private fun places(vararg first: Place?): SnapshotStateList<Place> = mutableStateListOf<Place>().apply { addAll(first.filterNotNull()) }

/** The page a place names, on top of the one it was opened from. */
@Composable
private fun Opened(place: Place) {
    when (place) {
        is Place.Task -> TaskScreen(place.key)
        is Place.Changes -> ChangesScreen(place.id, place.thread)
        is Place.Review -> ReviewScreen(place.id)
        is Place.Chat -> TaskChatScreen(place.task)
        is Place.Project -> ProjectScreen(place.id)
        Place.AllProjects -> AllProjectsScreen()
        is Place.Note -> NoteScreen(place.project, place.note)
        Place.Errors -> ErrorsScreen()
        Place.AppChat -> AppChatScreen()
        Place.Settings -> SettingsScreen()
        is Place.Code -> CodeScreen(place.id, place.file)
    }
}

@Composable
private fun androidx.compose.foundation.layout.RowScope.Tab(name: String, icon: DrawScope.(Color) -> Unit, on: Boolean, mark: Boolean, press: () -> Unit) {
    // as Material 3 does: the chosen tab's icon sits on a soft pill of the accent
    val colour = if (on) palette.ink else palette.soft
    val iconColour = if (on) palette.accent else colour
    val warn = palette.warn
    Column(
        Modifier
            .weight(1f)
            .clickable(role = Role.Tab, onClick = press)
            .semantics { stateDescription = if (mark) "sign-in needed" else if (on) "selected" else "" }
            .heightIn(min = 64.dp)
            .padding(top = 8.dp, bottom = 6.dp),
        Arrangement.spacedBy(4.dp),
        Alignment.CenterHorizontally,
    ) {
        Box(
            Modifier.size(width = 56.dp, height = 30.dp).background(if (on) palette.accentSoft else Color.Transparent, RoundedCornerShape(15.dp)),
            contentAlignment = Alignment.Center,
        ) {
            Canvas(Modifier.size(22.dp)) { icon(iconColour) }
            if (mark) Box(Modifier.align(Alignment.TopEnd).offset(x = (-12).dp, y = 3.dp).size(8.dp).background(warn, CircleShape))
        }
        Text(name, style = Type.small.copy(fontSize = 11.sp, fontWeight = if (on) FontWeight.SemiBold else FontWeight.Medium), color = colour, maxLines = 1)
    }
}

/** One sentence about what the owner just did. Good news leaves by itself; bad news waits to be read. */
@Composable
private fun NoticeBar(phone: Phone, shown: Shown) {
    val notice = shown.notice ?: return
    LaunchedEffect(notice) {
        if (!notice.wrong) {
            delay(5_000)
            phone.store.dismissNotice()
        }
    }
    val shape = RoundedCornerShape(12.dp)
    Row(
        Modifier
            .padding(start = 16.dp, end = 16.dp, bottom = 8.dp)
            .fillMaxWidth()
            .background(if (notice.wrong) palette.warnSoft else palette.raised, shape)
            .border(1.dp, if (notice.wrong) palette.warn.copy(alpha = 0.3f) else palette.line, shape)
            .padding(start = 16.dp, end = 8.dp, top = 8.dp, bottom = 8.dp),
        Arrangement.spacedBy(10.dp),
        Alignment.CenterVertically,
    ) {
        Text(notice.text, Modifier.weight(1f), style = Type.body)
        notice.undo?.let { undo -> PlainButton("Undo") { phone.launch { act(undo) } } }
        PlainButton("Close") { phone.store.dismissNotice() }
    }
}

// The marks of the bar, drawn in lines.

private fun DrawScope.house(c: Color) {
    val (w, h) = size
    val p = Path().apply {
        moveTo(w * 0.12f, h * 0.48f)
        lineTo(w * 0.5f, h * 0.14f)
        lineTo(w * 0.88f, h * 0.48f)
        moveTo(w * 0.22f, h * 0.4f)
        lineTo(w * 0.22f, h * 0.86f)
        lineTo(w * 0.78f, h * 0.86f)
        lineTo(w * 0.78f, h * 0.4f)
        moveTo(w * 0.42f, h * 0.86f)
        lineTo(w * 0.42f, h * 0.62f)
        lineTo(w * 0.58f, h * 0.62f)
        lineTo(w * 0.58f, h * 0.86f)
    }
    drawPath(p, c, style = stroke(1.6f))
}

private fun DrawScope.branchIcon(c: Color) {
    val (w, h) = size
    drawLine(c, Offset(w * 0.3f, h * 0.28f), Offset(w * 0.3f, h * 0.72f), 1.6.dp.toPx())
    val side = Path().apply {
        moveTo(w * 0.72f, h * 0.36f)
        quadraticTo(w * 0.72f, h * 0.58f, w * 0.3f, h * 0.62f)
    }
    drawPath(side, c, style = stroke(1.6f))
    for (at in listOf(Offset(w * 0.3f, h * 0.18f), Offset(w * 0.3f, h * 0.82f), Offset(w * 0.72f, h * 0.26f))) drawCircle(c, w * 0.09f, at, style = stroke(1.6f))
}

private fun DrawScope.grid(c: Color) {
    val (w, h) = size
    val s = w * 0.3f
    for (x in listOf(w * 0.15f, w * 0.55f)) for (y in listOf(h * 0.15f, h * 0.55f)) {
        drawRoundRect(c, Offset(x, y), Size(s, s), androidx.compose.ui.geometry.CornerRadius(w * 0.06f), style = stroke(1.6f))
    }
}

private fun DrawScope.people(c: Color) {
    val (w, h) = size
    drawCircle(c, w * 0.13f, Offset(w * 0.38f, h * 0.32f), style = stroke(1.6f))
    drawCircle(c, w * 0.1f, Offset(w * 0.7f, h * 0.36f), style = stroke(1.6f))
    val bodies = Path().apply {
        moveTo(w * 0.14f, h * 0.82f)
        quadraticTo(w * 0.38f, h * 0.44f, w * 0.62f, h * 0.82f)
        moveTo(w * 0.62f, h * 0.58f)
        quadraticTo(w * 0.78f, h * 0.5f, w * 0.9f, h * 0.76f)
    }
    drawPath(bodies, c, style = stroke(1.6f))
}

private fun DrawScope.sliders(c: Color) {
    val (w, h) = size
    for ((y, x) in listOf(h * 0.25f to w * 0.65f, h * 0.5f to w * 0.35f, h * 0.75f to w * 0.6f)) {
        drawLine(c, Offset(w * 0.12f, y), Offset(w * 0.88f, y), 1.6.dp.toPx())
        drawCircle(Color.Transparent, w * 0.08f, Offset(x, y))
        drawCircle(c, w * 0.08f, Offset(x, y))
    }
}
