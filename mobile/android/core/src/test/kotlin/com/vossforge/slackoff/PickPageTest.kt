// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What I work on, as the browser's picker says it: the suggestions, the ones
// worked on, the others folded, the hidden ones when asked. And the rest of
// what the server sends new this round: the review state of a pull request
// and what was learned of how the owner writes in the chat.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.ActLine
import com.vossforge.slackoff.model.CardButton
import com.vossforge.slackoff.model.CodeHost
import com.vossforge.slackoff.model.Deed
import com.vossforge.slackoff.model.Fix
import com.vossforge.slackoff.model.HowStep
import com.vossforge.slackoff.model.LearnedNote
import com.vossforge.slackoff.model.PickItem
import com.vossforge.slackoff.model.PickList
import com.vossforge.slackoff.model.PickNote
import com.vossforge.slackoff.model.Picking
import com.vossforge.slackoff.model.Picks
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.Snapshot
import com.vossforge.slackoff.model.Words
import com.vossforge.slackoff.model.learnedPart
import com.vossforge.slackoff.model.pickPart
import kotlinx.serialization.json.JsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PickPageTest {
    private val s = Fixture.snapshot
    private val now = Fixture.now

    private fun with(repos: PickList? = s.setup.picks?.repos, projects: PickList? = s.setup.picks?.projects) =
        s.copy(setup = s.setup.copy(picks = Picks(repos, projects)))

    private fun item(id: String, state: String = "other", owner: String = "lantern") = PickItem(id, id, owner, state)

    @Test
    fun `the demo's lists are read from the snapshot`() {
        val picks = checkNotNull(s.setup.picks)
        val repos = checkNotNull(picks.repos)
        assertEquals("GitHub", repos.what)
        assertEquals(7, repos.items.size)
        assertEquals(PickItem("lantern/old-site", "lantern/old-site", "lantern", "hidden", archived = true), repos.items.last())
        assertTrue(repos.listed)
        assertEquals("4 of your PRs · 2 reviews in 30 days", repos.proposals.single().why)
        assertEquals("Jira", picks.projects?.what)
        assertEquals("Checkout rewrite, take 3", picks.projects?.items?.first()?.name)
    }

    @Test
    fun `what I work on, with the suggestions first`() {
        val part = pickPart(s, now)
        val (repos, projects) = part.lists
        assertEquals("Repositories on GitHub", repos.title)
        assertEquals("Projects in Jira", projects.title)
        assertNull(repos.status)
        assertEquals("Search repositories by name or owner", repos.search)
        assertEquals("Read the list again", repos.refresh?.label)
        assertEquals(Deed.Send(Action("pick.list", scope = "repo")), repos.refresh?.does)

        val suggested = repos.suggested.single()
        assertEquals("lantern/docs", suggested.name)
        assertEquals("4 of your PRs · 2 reviews in 30 days", suggested.note)
        assertEquals("Work on lantern/docs", suggested.label)
        assertEquals(
            CardButton("Work on it", does = Deed.Send(Action("pick.set", scope = "repo", id = "lantern/docs", mode = "working")), done = "lantern/docs is worked on"),
            suggested.buttons.single(),
        )

        assertEquals(listOf("lantern/api", "lantern/search", "lantern/web"), repos.working.map { it.name })
        assertEquals(listOf("Move to Other"), repos.working[0].buttons.map { it.label })
        assertEquals(Action("pick.set", scope = "repo", id = "lantern/api", mode = "other"), (repos.working[0].buttons[0].does as Deed.Send).action)
        assertNull(repos.workingEmpty)
        assertEquals("Other (3)", repos.othersTitle)
        assertEquals(listOf("lantern/design-tokens", "lantern/docs", "lantern/infra"), repos.others.map { it.name })
        assertFalse(repos.othersOpen)
        assertNull(repos.othersEmpty)
        assertEquals("Show hidden (1)", repos.showHidden(false))
        assertTrue(repos.hidden.isEmpty())
        assertEquals(listOf("Mobile app", "Marketing site").sorted(), projects.others.map { it.name })
        assertNull("nothing hidden, nothing to show", projects.showHidden(false))
        assertEquals(
            listOf("Listed from GitHub ${Words.ago("2026-12-04T18:37:47.097707Z", now)}.", "A git folder the app was started with (its -repos option) is read as well."),
            repos.about,
        )
        assertEquals(listOf("Listed from Jira ${Words.ago("2026-12-04T18:37:47.097707Z", now)}."), projects.about)
        assertNull("listed already: nothing asked by itself", projects.listFirst)
    }

    @Test
    fun `a search finds every word in the name or the owner`() {
        val web = item("lantern/web")
        assertTrue(Picking.matches(web, ""))
        assertTrue(Picking.matches(web, "WEB lantern"))
        assertTrue(Picking.matches(web, "lantern/web"))
        assertFalse(Picking.matches(web, "web api"))
        assertTrue(Picking.matches(PickItem("x", "tools", "acme"), "acme tool"))
    }

    @Test
    fun `the others, the hidden ones and the marks`() {
        val list = PickList(
            "GitHub", "repositories",
            listOf(
                item("lantern/web", "working"), item("zeta/api"), item("acme/tools").copy(private = true, archived = true),
                item("old/thing", "hidden").copy(gone = true),
            ),
            listed = true,
            proposals = listOf(com.vossforge.slackoff.model.Proposal("lantern/docs", "lantern/docs", "3 of your PRs")),
        )
        val repos = pickPart(with(repos = list), now).lists[0]
        assertEquals(listOf("acme/tools", "zeta/api"), repos.others.map { it.name })
        assertEquals("private · archived", repos.others[0].note)
        assertEquals(listOf("Work on it", "Hide"), repos.others[0].buttons.map { it.label })
        assertEquals("acme/tools is hidden", repos.others[0].buttons[1].done)
        assertEquals("Other (2)", repos.othersTitle)
        assertEquals("Show hidden (1)", repos.showHidden(false))
        assertTrue(repos.hidden.isEmpty())

        val shown = pickPart(with(repos = list), now, showHidden = setOf("repo")).lists[0]
        val old = shown.hidden.single()
        assertEquals("no longer listed", old.note)
        assertEquals("Un-hide", old.buttons.single().label)
        assertEquals("old/thing is among the others again", old.buttons.single().done)

        // while searching the others open by themselves and the suggestions step aside
        val found = pickPart(with(repos = list), now, queries = mapOf("repo" to "zeta")).lists[0]
        assertTrue(found.othersOpen)
        assertTrue(found.suggested.isEmpty())
        assertEquals(listOf("zeta/api"), found.others.map { it.name })
        assertEquals("None that you work on matches.", found.workingEmpty)
        val nothing = pickPart(with(repos = list), now, queries = mapOf("repo" to "nothing")).lists[0]
        assertEquals("Nothing among the others matches.", nothing.othersEmpty)
    }

    @Test
    fun `a long list shows the first ones and how many more`() {
        val many = PickList("GitHub", "repositories", (1..205).map { item("o/r%03d".format(it)) }, listed = true)
        val repos = pickPart(with(repos = many), now).lists[0]
        assertEquals(Picking.SHOWN + 1, repos.others.size)
        assertEquals("5 more. Search to find them.", repos.others.last().note)
        assertEquals("", repos.others.last().id)
        assertEquals("None picked yet", repos.workingEmpty)
    }

    @Test
    fun `GitHub is asked for a search only when its list stopped early and few match`() {
        val list = PickList("GitHub", "repositories", listOf(item("lantern/web"), item("lantern/api")), listed = true, more = true)
        assertEquals(Action("pick.search", scope = "repo", text = "lantern"), Picking.searching(list, " lantern ", emptySet()))
        assertNull("one letter is not a search", Picking.searching(list, "l", emptySet()))
        assertNull("asked once a term", Picking.searching(list, "Lantern", setOf("lantern")))
        assertNull("the whole list is there", Picking.searching(list.copy(more = false), "lantern", emptySet()))
        val five = list.copy(items = (1..5).map { item("lantern/r$it") })
        assertNull("enough found", Picking.searching(five, "lantern", emptySet()))
    }

    @Test
    fun `a list being read, one never read, and one that failed`() {
        val reading = PickList("Linear", "teams", loading = true)
        val p = pickPart(with(projects = reading), now).lists[1]
        assertEquals("Teams in Linear", p.title)
        assertEquals("Reading the teams from Linear…", p.status)
        assertEquals("Reading the list…", p.refresh?.label)
        assertTrue(p.refreshing)
        assertNull(p.listFirst)
        assertEquals("Search teams by name or owner", p.search)

        val never = pickPart(with(projects = PickList("Linear", "teams")), now).lists[1]
        assertEquals("Not listed yet", never.status)
        assertEquals("the tracker's projects are listed by themselves", Action("pick.list", scope = "project"), never.listFirst)

        val steps = listOf(HowStep("Open ", "https://github.com/settings/tokens", "your tokens", ", then allow the organisation."))
        val failed = PickList("GitHub", "repositories", problem = "GitHub said no", fix = steps, access = listOf(PickNote("Some are behind single sign-on", detail = "Allow it on GitHub.")))
        val r = pickPart(with(repos = failed), now).lists[0]
        assertNull(r.status)
        assertEquals(PickNote("GitHub said no", "How", steps = steps), r.problem)
        assertEquals("Details", r.access.single().label)
        assertTrue(r.access.single().opens)
        val why = pickPart(with(repos = failed.copy(fix = emptyList(), why = "The token has expired.")), now).lists[0]
        assertEquals(PickNote("GitHub said no", "Details", detail = "The token has expired."), why.problem)
    }

    @Test
    fun `without GitHub or a tracker, a line says where to connect them`() {
        val (repos, projects) = pickPart(s.copy(setup = s.setup.copy(picks = null)), now).lists
        assertEquals(ActLine("GitHub: not connected", "Connect", Fix(part = CodeHost.TITLE)), repos.missing)
        assertEquals("Projects in your tracker", projects.title)
        assertEquals(ActLine("No tracker", "Choose", Fix(Place.Settings)), projects.missing)
    }

    @Test
    fun `fix and access steps are parsed from the snapshot`() {
        val list = """{"what":"GitHub","unit":"repositories","items":[{"id":"a/b","name":"a/b","owner":"a","state":"hidden","private":true}],
            "more":true,"problem":"No access","fix":[{"text":"Open ","link":"https://x.test","linkText":"this","after":"."}],
            "access":[{"text":"SSO","label":"How","steps":[{"text":"Allow it"}]}]}"""
        val snap = Fixture.changed { tree ->
            tree.with("setup", JsonObject((tree["setup"] as JsonObject) + ("picks" to json("""{"repos":$list}"""))))
        }
        val repos = checkNotNull(snap.setup.picks?.repos)
        assertNull(snap.setup.picks?.projects)
        assertEquals(PickItem("a/b", "a/b", "a", "hidden", private = true), repos.items.single())
        assertTrue(repos.more)
        assertEquals(HowStep("Open ", "https://x.test", "this", "."), repos.fix.single())
        assertEquals(PickNote("SSO", "How", steps = listOf(HowStep("Allow it"))), repos.access.single())
    }

    @Test
    fun `a pull request says what its branch's rules want of reviews`() {
        assertEquals("", s.pullRequests[0].review)
        val snap = Fixture.changed { tree -> tree.at("pullRequests", 0) { it.with("review", "required") } }
        assertEquals("required", snap.pullRequests[0].review)
    }

    @Test
    fun `what was learned of how the owner writes in the chat is one more note`() {
        val chat = checkNotNull(s.learned?.chat)
        assertEquals("How you write in the chat", chat.name)
        val learned = checkNotNull(s.learned).copy(chat = LearnedNote("chat", "How you write in the chat", "Short, with a thank-you.", "2026-12-04T10:00:00Z"))
        val part = checkNotNull(learnedPart(s.copy(learned = learned), now))
        assertEquals("How you write in the chat", part.notes.last().name)
        assertEquals("Short, with a thank-you.", part.notes.last().text)
    }

}
