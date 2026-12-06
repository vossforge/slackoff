// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Home: "Waiting for you", with at most one line above it when the owner must
// act on their own data. The words come from HomePage; this draws them.

package com.vossforge.slackoff.ui

import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.vossforge.slackoff.Phone
import com.vossforge.slackoff.Shown
import com.vossforge.slackoff.model.ActLine
import com.vossforge.slackoff.model.ChatLook
import androidx.compose.ui.semantics.Role
import com.vossforge.slackoff.model.HomePage
import com.vossforge.slackoff.model.WorkPlace
import com.vossforge.slackoff.model.Own.HOME
import com.vossforge.slackoff.model.Own.TEST_DATA
import com.vossforge.slackoff.model.endedSignIn
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import kotlinx.coroutines.delay

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun HomeScreen(phone: Phone, shown: Shown, card: String? = null) {
    val ways = LocalWays.current
    val scroll = rememberScrollState()
    val places = remember { mutableMapOf<String, Float>() }
    var top by remember { mutableStateOf(0f) }
    val page = remember(shown.snapshot, shown.now) { shown.home } ?: HomePage()
    var refreshing by remember { mutableStateOf(false) }
    val refresh = {
        refreshing = true
        phone.launch {
            refresh()
            refreshing = false
        }
    }
    PullToRefreshBox(isRefreshing = refreshing, onRefresh = refresh, modifier = Modifier.fillMaxSize()) {
        Column(Modifier.fillMaxSize().verticalScroll(scroll).onGloballyPositioned { top = it.positionInRoot().y }, horizontalAlignment = Alignment.CenterHorizontally) {
            Column(Modifier.widthIn(max = 720.dp).fillMaxWidth().padding(start = 16.dp, top = 10.dp, end = 16.dp, bottom = 32.dp), Arrangement.spacedBy(14.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Brand(Modifier.weight(1f), shown.snapshot?.app?.name ?: "Slackoff")
                    if (shown.snapshot?.isDemo == true) {
                        // the way back stays at hand where this phone can reach the owner's own data
                        val session = shown.session
                        if (session?.canConnect == true && session.passphraseSet) {
                            PlainButton("Back to my data") {
                                if (session.signedIn) phone.launch { switchData("real") } else ways.system(OWN_DATA)
                            }
                        }
                        Text(
                            "Test data",
                            Modifier
                                .border(1.dp, palette.line, CircleShape)
                                .padding(horizontal = 10.dp, vertical = 4.dp)
                                .semantics { contentDescription = "Test data. Everything you see is invented." },
                            style = Type.small, color = palette.soft,
                        )
                    }
                }
                // with one's own data an ended sign-in is part of the line below
                shown.snapshot?.takeIf { it.isDemo }?.endedSignIn?.let { Banner("$it System shows which, and how to mend it.") }
                page.live?.takeIf { !shown.offline }?.let { LiveLine(it, page.places) }
                if (shown.offline) Banner("The server cannot be reached. You are looking at the last saved data.")
                if (shown.isStale) {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text("This data is old: updated ${shown.updated}", style = Type.small, color = palette.warn)
                        PlainButton("Refresh now") { phone.launch { refresh() } }
                    }
                }

                if (page.setup) {
                    // nothing of the owner's is read yet: what to do first, and the way to the test data
                    Text(HOME, Modifier.semantics { heading() }, style = Type.heading)
                    page.act?.let { ActRow(it) }
                    Flow { PlainButton(TEST_DATA) { phone.launch { switchData("demo") } } }
                    Box(Modifier.padding(top = 16.dp)) { ServerLine(phone, shown) }
                    return@Column
                }
                page.act?.let { ActRow(it) }

                Column(Modifier.padding(top = 6.dp), Arrangement.spacedBy(6.dp)) {
                    // the question about this page beside its heading, so the line above keeps its room
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text("Waiting for you", Modifier.weight(1f).semantics { heading() }, style = Type.heading)
                        AskButton("home")
                    }
                    if (page.summary.isNotEmpty()) Text(page.summary, style = Type.body, color = palette.soft)
                    val look = page.chatLook
                    if (look == null) {
                        if (page.looked.isNotEmpty()) Text(page.looked, style = Type.small, color = if (page.lookFailed) palette.warn else palette.soft)
                    } else {
                        // how fresh it is, and the one icon that reads it all again, as in the browser
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text(look.text, Modifier.weight(1f), style = Type.small, color = if (look.warn) palette.warn else palette.soft)
                            IconButton(LineIcons.refresh, look.button.label, !look.looking, spinning = look.looking) { phone.launch { refreshContext() } }
                        }
                        // why, and what to do, folded as in the browser
                        if (look.why.isNotEmpty()) Fold(ChatLook.DETAILS) { Text(look.why, style = Type.small, color = palette.soft) }
                    }
                    page.errors?.let { errors -> LeadLink(errors.label, underline = true) { ways.go(errors.to) } }
                }

                page.nothing?.let { Text(it, Modifier.padding(vertical = 18.dp), style = Type.body, color = palette.soft) }

                for (section in page.sections) {
                    Column(Modifier.padding(top = 10.dp), Arrangement.spacedBy(8.dp)) {
                        if (section.title.isNotEmpty()) Text(section.title + (if (section.reading) com.vossforge.slackoff.model.Reading.MARK else ""), Modifier.padding(bottom = 2.dp).semantics { heading() }, style = Type.section)
                        ByTicket(section.cards, { it.ticket }) { c ->
                            CardView(c, Modifier.onGloballyPositioned { places[c.id] = it.positionInRoot().y - top + scroll.value })
                        }
                        if (section.quiet.isNotEmpty()) Text(section.quiet, style = Type.small, color = palette.soft)
                    }
                }

                Box(Modifier.padding(top = 16.dp)) { ServerLine(phone, shown) }
            }
        }
    }
    // a card can be named at the start (--es card chat:c4, or work:c3 as the server's order names it): the page opens at it,
    // which is how the pictures of the cards are taken
    LaunchedEffect(card, page.sections.isNotEmpty()) {
        if (card == null || page.sections.isEmpty()) return@LaunchedEffect
        delay(400)
        (places[card] ?: places[card.replaceFirst("work:", "chat:")])?.let { scroll.scrollTo(it.toInt()) }
    }
}

/** The one thing the owner must do with their own data, and the way to it. */
@Composable
private fun ActRow(act: ActLine) {
    val ways = LocalWays.current
    Row(verticalAlignment = Alignment.CenterVertically) {
        Text(act.text + " · ", style = Type.small, color = palette.soft)
        LeadLink(act.label, underline = true) { ways.fix(act.fix) }
    }
}

/**
 * One line about the assistant while it works, with a dot that breathes. A tap
 * leads where it works: straight there from one place, through a short list of
 * places from several.
 */
@Composable
private fun LiveLine(text: String, places: List<WorkPlace>) {
    val ways = LocalWays.current
    var open by remember(places) { mutableStateOf(false) }
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        LiveRow(text, places.size > 1, open) {
            when (places.size) {
                0 -> Unit
                1 -> places[0].let { ways.tab(it.tab, it.to) }
                else -> open = !open
            }
        }
        if (open) {
            Column(Modifier.padding(start = 12.dp)) {
                for (p in places) LeadLink(p.name, underline = true, small = true) { open = false; ways.tab(p.tab, p.to) }
            }
        }
    }
}

@Composable
private fun LiveRow(text: String, list: Boolean, open: Boolean, tap: () -> Unit) {
    val shape = RoundedCornerShape(18.dp)
    val breath by rememberInfiniteTransition(label = "live").animateFloat(1f, 0.35f, infiniteRepeatable(tween(800), RepeatMode.Reverse), label = "dot")
    Row(
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .clickable(role = Role.Button, onClickLabel = if (list) (if (open) "Hide the places" else "Show where it works") else "Open where it works", onClick = tap)
            .background(palette.surface)
            .border(1.dp, palette.line, shape)
            .padding(horizontal = 12.dp, vertical = 8.dp),
        Arrangement.spacedBy(8.dp),
        Alignment.CenterVertically,
    ) {
        Box(Modifier.size(8.dp).graphicsLayer { alpha = breath }.background(palette.clay, CircleShape))
        Text(text, style = Type.small.copy(fontWeight = FontWeight.Medium), maxLines = 2, overflow = TextOverflow.Ellipsis)
    }
}
