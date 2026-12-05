// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The team lead's view: one row per person, facts only. The words come from
// TeamPage; this draws them. It sends nothing but the changes to who is shown.

package com.vossforge.slackoff.ui

import android.content.Intent
import androidx.compose.foundation.clickable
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
import com.vossforge.slackoff.model.TeamLine
import com.vossforge.slackoff.model.TeamPage
import com.vossforge.slackoff.model.TeamPart
import com.vossforge.slackoff.model.TeamRow
import com.vossforge.slackoff.model.TeamShown
import com.vossforge.slackoff.model.teamPart

@Composable
fun TeamScreen() {
    val phone = LocalPhone.current
    val shown = LocalShown.current
    val ways = LocalWays.current
    val page = remember(shown.snapshot, shown.team, shown.now) { shown.teamPage }
    val on = page.off == null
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
        page.notRead?.let { title -> Fold(title) { Text(page.problems, style = Type.small, color = palette.soft) } }
        page.nobody?.let { Text(it, style = Type.small, color = palette.soft) }
        for (row in page.rows) PersonRow(row)
        page.shown?.let { WhoIsShown(it) }
    }
}

/** The part of the System page that holds the team view's settings. */
const val TEAM = "Team"

@Composable
private fun PersonRow(row: TeamRow) {
    RowCard {
        Text(
            buildAnnotatedString {
                withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(row.name) }
                row.login?.let { withStyle(SpanStyle(color = palette.soft)) { append(" $it") } }
            },
            style = Type.body,
        )
        Text(row.facts, style = Type.small, color = palette.soft)
        if (row.now.isEmpty()) {
            Text(row.working, style = Type.small, color = palette.soft)
        } else {
            Fold(row.working) { Items(row.now) }
        }
        row.stuckLine?.let { Fold(it, wrong = true) { Items(row.stuck) } }
    }
}

/** Each item in one line: what kind it is, its reference as a link, its title, and why in muted words. */
@Composable
private fun Items(lines: List<TeamLine>) {
    val context = LocalContext.current
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        for (line in lines) {
            val open = line.link?.let { link -> { context.startActivity(Intent(Intent.ACTION_VIEW, android.net.Uri.parse(link))) } }
            Text(
                buildAnnotatedString {
                    if (line.kind.isNotEmpty()) withStyle(SpanStyle(color = palette.soft)) { append(line.kind + " ") }
                    withStyle(SpanStyle(color = if (open != null) palette.accent else palette.ink)) { append(line.ref) }
                    if (line.title.isNotEmpty()) append(" " + line.title)
                    if (line.why.isNotEmpty()) withStyle(SpanStyle(color = palette.soft)) { append(" · " + line.why) }
                },
                if (open != null) Modifier.clickable(role = Role.Button, onClick = open) else Modifier,
                style = Type.small,
            )
        }
    }
}

/** Who is shown, folded at the bottom: a box per login, and the way back to everyone. */
@Composable
private fun WhoIsShown(who: TeamShown) {
    val phone = LocalPhone.current
    val busy = rememberBusy()
    fun change(action: Action) = phone.run(busy, { changeTeam(action, "Saved") })
    Fold(who.label) {
        for (pick in who.people) {
            Row(
                Modifier.fillMaxWidth().clickable(role = Role.Checkbox, enabled = !busy.on) { change(pick.press) }.heightIn(min = 48.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Checkbox(pick.on, null, enabled = !busy.on, colors = CheckboxDefaults.colors(checkedColor = palette.clay))
                Text(pick.login, Modifier.padding(start = 4.dp), style = Type.body)
            }
        }
        who.everyone?.let { all -> Flow { PlainButton(TeamShown.EVERYONE, !busy.on) { change(all) } } }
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
