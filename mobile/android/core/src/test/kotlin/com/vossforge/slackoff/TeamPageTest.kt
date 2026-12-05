// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The Team page says what the browser client's Team page says for the same
// answer of `api/team`, and sends the same changes. The people are made up.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.Team
import com.vossforge.slackoff.model.TeamItem
import com.vossforge.slackoff.model.TeamLine
import com.vossforge.slackoff.model.TeamPage
import com.vossforge.slackoff.model.TeamPerson
import com.vossforge.slackoff.model.TeamRead
import com.vossforge.slackoff.model.TeamSettings
import com.vossforge.slackoff.model.jsonObject
import com.vossforge.slackoff.model.teamPage
import com.vossforge.slackoff.model.teamPart
import kotlinx.serialization.json.JsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class TeamPageTest {
    private val answer = """
        {"readAt":"2026-12-05T10:00:00Z","stuckDays":3,"from":["GitHub","YouTrack"],"problems":["GitLab is not read yet."],
         "everyone":["bo","ada-l","cy"],
         "people":[
          {"login":"cy","now":[],"merged7":0,"merged30":1,"closed7":0,"closed30":0,"stuck":[]},
          {"login":"bo","name":"Bo Example","now":[
             {"kind":"pull","title":"Add the export","ref":"acme/app#12","link":"https://example.com/acme/app/pull/12","since":"2026-12-04T10:00:00Z"},
             {"kind":"task","title":"Write the import","ref":"APP-3","link":"javascript:alert(1)","since":"2026-12-03T10:00:00Z"}],
           "merged7":2,"merged30":9,"closed7":1,"closed30":4,
           "stuck":[{"kind":"review","title":"Fix the login","ref":"acme/app#9","link":"https://example.com/acme/app/pull/9","since":"2026-11-30T10:00:00Z","why":"review asked 5 days ago"}]},
          {"login":"ada-l","name":"ada Sample","now":[],"merged7":1,"merged30":3,"closed7":0,"closed30":2,"stuck":[]}
         ]}
    """.trimIndent()
    private val team = checkNotNull(Team.of(checkNotNull(jsonObject(answer))))
    private val now = checkNotNull(com.vossforge.slackoff.model.Words.instant("2026-12-05T10:05:00Z"))

    private fun on(people: List<String> = emptyList(), stuckDays: Int = 0) = Fixture.changed { tree ->
        tree.inside("settings") {
            it.with("team", json("""{"on":true,"people":[${people.joinToString(",") { p -> "\"$p\"" }}],"stuckDays":$stuckDays}"""))
        }
    }

    @Test
    fun `the answer of the server is read whole`() {
        assertEquals("2026-12-05T10:00:00Z", team.readAt)
        assertEquals(3, team.stuckDays)
        assertEquals(listOf("GitHub", "YouTrack"), team.from)
        assertEquals(listOf("GitLab is not read yet."), team.problems)
        assertEquals(listOf("bo", "ada-l", "cy"), team.everyone)
        val bo = team.people[1]
        assertEquals(TeamPerson("bo", "Bo Example", bo.now, 2, 9, 1, 4, bo.stuck), bo)
        assertEquals(TeamItem("pull", "Add the export", "acme/app#12", "https://example.com/acme/app/pull/12", "2026-12-04T10:00:00Z"), bo.now[0])
        assertEquals("review asked 5 days ago", bo.stuck[0].why)
        assertEquals("", team.people[0].name)
        assertNull("an answer without people is no team", Team.of(JsonObject(emptyMap())))
    }

    @Test
    fun `the settings say whether the view is on`() {
        assertEquals(TeamSettings(), Fixture.snapshot.settings.team)
        assertEquals(TeamSettings(true, listOf("bo"), 5), on(listOf("bo"), 5).settings.team)
    }

    @Test
    fun `off, the page says so and reads nothing`() {
        val off = teamPage(Fixture.snapshot, TeamRead.Read(team), now)
        assertEquals(TeamPage(off = "The team view is off. "), off)
        assertEquals("Reading…", teamPage(on(), null, now).reading)
        assertEquals("The team view could not be read. GitHub did not answer", teamPage(on(), TeamRead.Failed("GitHub did not answer"), now).failed)
    }

    @Test
    fun `one line on top says where from, when and what counts`() {
        val page = teamPage(on(), TeamRead.Read(team), now)
        assertEquals("From GitHub, YouTrack · read 5 min ago · merged and closed: 7 / 30 days · stuck after 3 days", page.top)
        assertEquals("1 not read", page.notRead)
        assertEquals("GitLab is not read yet.", page.problems)

        val bare = teamPage(on(), TeamRead.Read(team.copy(from = emptyList(), problems = emptyList(), stuckDays = 1)), now)
        assertEquals("read 5 min ago · merged and closed: 7 / 30 days · stuck after 1 day", bare.top)
        assertNull(bare.notRead)
    }

    @Test
    fun `one row per person, by name, facts only`() {
        val page = teamPage(on(), TeamRead.Read(team), now)
        assertEquals("by name, or the login where there is none, whatever the case", listOf("ada Sample", "Bo Example", "cy"), page.rows.map { it.name })
        assertEquals(listOf("ada-l", "bo", null), page.rows.map { it.login })
        val bo = page.rows[1]
        assertEquals("Merged 2 / 9 · Closed 1 / 4", bo.facts)
        assertEquals("2 in work", bo.working)
        assertEquals(TeamLine("PR", "acme/app#12", "https://example.com/acme/app/pull/12", "Add the export"), bo.now[0])
        assertNull("only a safe link is a link", bo.now[1].link)
        assertEquals("Task", bo.now[1].kind)
        assertEquals("1 stuck", bo.stuckLine)
        assertEquals(TeamLine("Review", "acme/app#9", "https://example.com/acme/app/pull/9", "Fix the login", "review asked 5 days ago"), bo.stuck[0])
        assertEquals("Nothing in work", page.rows[0].working)
        assertNull("nothing stuck is not said", page.rows[0].stuckLine)
        assertNull(page.nobody)
    }

    @Test
    fun `nobody to show is said in one line`() {
        val chosen = teamPage(on(), TeamRead.Read(team.copy(people = emptyList())), now)
        assertEquals("Nobody chosen has anything open or done.", chosen.nobody)
        val none = teamPage(on(), TeamRead.Read(team.copy(people = emptyList(), everyone = emptyList())), now)
        assertEquals("Nobody found yet. Pick the repositories and projects you work on in Settings.", none.nobody)
        assertNull("with nobody at all there is nobody to choose", none.shown)
    }

    @Test
    fun `who is shown can be narrowed and widened again`() {
        val all = checkNotNull(teamPage(on(), TeamRead.Read(team), now).shown)
        assertEquals("Shown: everyone", all.label)
        assertEquals(listOf("bo", "ada-l", "cy"), all.people.map { it.login })
        assertFalse(all.people.any { it.on })
        assertNull(all.everyone)
        assertEquals(Action("settings.update", settings = Action.Change(teamPeople = listOf("bo"))), all.people[0].press)

        // a login chosen before that is not found now still counts
        val some = checkNotNull(teamPage(on(listOf("bo", "dee")), TeamRead.Read(team), now).shown)
        assertEquals("Shown: 2 of 4", some.label)
        assertEquals(listOf(true, false, false, true), some.people.map { it.on })
        assertEquals(Action("settings.update", settings = Action.Change(teamPeople = listOf("dee"))), some.people[0].press)
        assertEquals(Action("settings.update", settings = Action.Change(teamPeople = listOf("bo", "dee", "cy"))), some.people[2].press)
        assertEquals(Action("settings.update", settings = Action.Change(teamPeople = emptyList())), some.everyone)
    }

    @Test
    fun `the setting turns the view on and says when something is stuck`() {
        val off = teamPart(Fixture.snapshot)
        assertFalse(off.on)
        assertEquals("""{"type":"settings.update","settings":{"teamOn":true}}""", off.toggle.json())
        assertEquals("0 stands for the usual 3", 3, off.stuckDays)
        val set = teamPart(on(stuckDays = 7))
        assertTrue(set.on)
        assertEquals(7, set.stuckDays)
        assertEquals("""{"type":"settings.update","settings":{"teamOn":false}}""", set.toggle.json())
        assertEquals("""{"type":"settings.update","settings":{"teamStuckDays":14}}""", set.stuck(14).json())
        assertEquals("""{"type":"settings.update","settings":{"teamPeople":["bo","cy"]}}""", Action("settings.update", settings = Action.Change(teamPeople = listOf("bo", "cy"))).json())
    }
}
