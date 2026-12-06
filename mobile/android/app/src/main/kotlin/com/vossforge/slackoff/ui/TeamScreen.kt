// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The team lead's view: one card per person, its state in a tag or two. The words come from
// TeamPage; this draws them. It sends nothing but the changes to who is shown.

package com.vossforge.slackoff.ui

import android.content.Intent
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.semantics.heading
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CheckboxDefaults
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.TeamCard
import com.vossforge.slackoff.model.TeamFilter
import com.vossforge.slackoff.model.TeamLine
import com.vossforge.slackoff.model.TeamPage
import com.vossforge.slackoff.model.TeamPart
import com.vossforge.slackoff.model.TeamTag
import com.vossforge.slackoff.model.teamPart

@Composable
fun TeamScreen() {
    val phone = LocalPhone.current
    val shown = LocalShown.current
    val ways = LocalWays.current
    val page = remember(shown.snapshot, shown.team, shown.now) { shown.teamPage }
    val on = page.off == null
    var filtering by rememberSaveable { mutableStateOf(false) }
    // read when the page opens, then every five minutes while it is on screen
    LaunchedEffect(on) { if (on) phone.store.followTeam() }
    TopPage {
        Head(TeamPage.TITLE, page.top, ask = "team")
        page.off?.let {
            Text(
                buildAnnotatedString {
                    append(it)
                    withStyle(SpanStyle(color = palette.accent)) { append(TeamPage.TURN_ON) }
                },
                Modifier.clickable(role = Role.Button) { ways.system(TEAM) }.heightIn(min = 48.dp).padding(vertical = 12.dp),
                style = Type.body, color = palette.soft,
            )
        }
        page.reading?.let { Text(it, style = Type.body, color = palette.soft) }
        page.failed?.let { Text(it, style = Type.body, color = palette.soft) }
        page.filter?.let { f -> Flow { PlainButton(f.label) { filtering = true } } }
        page.notRead?.let { title -> Fold(title) { Text(page.problems, style = Type.small, color = palette.soft) } }
        page.nobody?.let { Text(it, style = Type.small, color = palette.soft) }
        if (page.attention.isNotEmpty()) {
            SectionTitle(TeamPage.ATTENTION)
            for (card in page.attention) PersonCard(card)
        }
        if (page.rest.isNotEmpty()) {
            if (page.attention.isNotEmpty()) SectionTitle(TeamPage.REST)
            for (card in page.rest) PersonCard(card)
        }
    }
    val filter = page.filter
    if (filtering && filter != null) FilterSheet(filter) { filtering = false }
}

/** The part of the System page that holds the team view's settings. */
const val TEAM = "Team"

/** A word or two of a person's state: red to act, orange to nudge, gray only to know. */
@Composable
private fun Tag(tag: TeamTag) {
    val (back, ink) = when (tag.tone) {
        "act" -> palette.warnSoft to palette.warn
        "nudge" -> palette.accentSoft to palette.accent
        else -> palette.raised to palette.soft
    }
    Text(
        tag.text,
        Modifier.clip(RoundedCornerShape(50)).background(back).padding(horizontal = 10.dp, vertical = 2.dp),
        style = Type.small, color = ink,
    )
}

private fun bar(tone: String, p: Palette) = when (tone) {
    "act" -> p.warn
    "nudge" -> p.accent
    "info" -> p.lineStrong
    else -> null
}

/** One person: the name, the load in quiet words and the tags; the whole card opens what they have open. */
@Composable
private fun PersonCard(card: TeamCard) {
    var open by rememberSaveable(card.key) { mutableStateOf(false) }
    RowCard(onClick = { open = !open }) {
        Row(verticalAlignment = Alignment.Bottom) {
            Text(
                buildAnnotatedString {
                    withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(card.name) }
                    card.login?.let { withStyle(SpanStyle(color = palette.soft, fontSize = Type.small.fontSize)) { append("  $it") } }
                },
                Modifier.weight(1f),
                style = Type.body,
            )
            Text(card.load, style = Type.small, color = palette.soft)
        }
        if (card.tags.isNotEmpty()) Flow(Modifier.padding(top = 4.dp), spacing = 6) { for (t in card.tags) Tag(t) }
        Text(if (open) TeamPage.HIDE else TeamPage.SHOW, Modifier.padding(top = 6.dp), style = Type.small, color = palette.soft)
        if (open) {
            Items(card.lines)
            Text(card.merged, Modifier.padding(top = 4.dp), style = Type.small, color = palette.soft)
        }
    }
}

/** Each item: what kind it is, its reference as a link, its title, and below why in muted words; a stuck one has a thin bar of its tone. */
@Composable
private fun Items(lines: List<TeamLine>) {
    val context = LocalContext.current
    val p = palette
    Column(Modifier.padding(top = 8.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        for (line in lines) {
            val open = line.link?.let { link -> { context.startActivity(Intent(Intent.ACTION_VIEW, android.net.Uri.parse(link))) } }
            val colour = bar(line.tone, p)
            Column(
                Modifier
                    .fillMaxWidth()
                    .then(if (colour != null) Modifier.drawBehind { drawRect(colour, size = Size(2.dp.toPx(), size.height)) } else Modifier)
                    .then(if (open != null) Modifier.clickable(role = Role.Button, onClick = open) else Modifier)
                    .padding(start = 10.dp),
            ) {
                Text(
                    buildAnnotatedString {
                        if (line.kind.isNotEmpty()) withStyle(SpanStyle(color = p.soft)) { append(line.kind + " ") }
                        withStyle(SpanStyle(color = if (open != null) p.accent else p.ink)) { append(line.ref) }
                        if (line.title.isNotEmpty()) append(" " + line.title)
                        if (line.flag.isNotEmpty()) withStyle(SpanStyle(color = p.soft)) { append(" · " + line.flag) }
                    },
                    style = Type.small,
                )
                if (line.why.isNotEmpty()) Text(line.why, style = Type.small, color = p.soft)
            }
        }
    }
}

/** Who is shown, on a sheet from the bottom: a box per login. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun FilterSheet(filter: TeamFilter, close: () -> Unit) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    fun change(action: Action) = phone.run(busy, { changeTeam(action, "Saved") })
    ModalBottomSheet(sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true), onDismissRequest = close, containerColor = palette.paper) {
        Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(start = 20.dp, end = 20.dp, bottom = 28.dp)) {
            Text(TeamFilter.TITLE, Modifier.semantics { heading() }, style = Type.heading)
            for (pick in filter.people) {
                Row(
                    Modifier.fillMaxWidth().clickable(role = Role.Checkbox, enabled = !busy.on) { change(pick.press) }.heightIn(min = 48.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Checkbox(pick.on, null, enabled = !busy.on, colors = CheckboxDefaults.colors(checkedColor = palette.clay))
                    Text(pick.login, Modifier.padding(start = 4.dp), style = Type.body)
                }
            }
            Flow(Modifier.padding(top = 8.dp)) { PrimaryButton(TeamFilter.DONE, onClick = close) }
        }
    }
}

/** The setting on the System page: off by default; once on, after how long something is stuck, and the way to the page. */
@Composable
fun TeamSetting() {
    val phone = LocalPhone.current
    val shown = LocalShown.current
    val ways = LocalWays.current
    val part = shown.snapshot?.let { teamPart(it) } ?: return
    RowCard {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f), Arrangement.spacedBy(4.dp)) {
                Text(TeamPart.SWITCH, style = Type.title)
                Text(TeamPart.TEXT, style = Type.small, color = palette.soft)
            }
            Spacer(Modifier.width(12.dp))
            Switch(part.on, { phone.launch { changeTeam(part.toggle, "Saved") } }, Modifier.semantics { contentDescription = TeamPart.SWITCH }, colors = switchColours())
        }
        if (part.on) {
            Text(TeamPart.STUCK, Modifier.padding(top = 8.dp), style = Type.small, color = palette.soft)
            Segments(TeamPart.STUCK, TeamPart.STUCK_DAYS.map { it.first.toString() to it.second }, part.stuckDays.toString()) {
                phone.launch { changeTeam(part.stuck(it.toInt()), "Saved") }
            }
            LeadLink(TeamPart.OPEN) { ways.team() }
        }
    }
}
