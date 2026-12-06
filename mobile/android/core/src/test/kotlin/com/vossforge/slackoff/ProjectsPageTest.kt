// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The projects and one project's page say what the browser client says for
// the same snapshot.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.DocumentAsk
import com.vossforge.slackoff.model.HiddenProject
import com.vossforge.slackoff.model.Project
import com.vossforge.slackoff.model.isQuiet
import com.vossforge.slackoff.model.Picker
import com.vossforge.slackoff.model.MarkdownBlock
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.ProjectPage
import com.vossforge.slackoff.model.Snapshot
import com.vossforge.slackoff.model.WaitRow
import com.vossforge.slackoff.model.projectPage
import com.vossforge.slackoff.model.projectsPage
import com.vossforge.slackoff.model.starring
import kotlinx.serialization.json.JsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.ZoneOffset

class ProjectsPageTest {
    private val utc = ZoneOffset.UTC

    private fun project(id: String, snapshot: Snapshot = Fixture.snapshot) = projectPage(snapshot, id, Fixture.now, utc)

    @Test
    fun `the starred projects say how far they are`() {
        val page = projectsPage(Fixture.snapshot, zone = utc)
        assertEquals("My projects", page.title)
        assertTrue("the way to the other projects is offered", page.others)
        assertNull(page.nothing)
        assertEquals(listOf("checkout", "search"), page.cards.map { it.id })
        val first = page.cards[0]
        assertEquals("Checkout rewrite, take 3", first.name)
        assertEquals("Saved cards and guest checkout, by a date the CEO announced on stage", first.focus)
        assertEquals("4 waiting for you", first.waiting)
        assertTrue(first.waits)
        assertEquals(listOf(0, 5, 3, 1), first.parts)
        assertEquals("0 done · 5 in review · 3 in progress · 1 not started", first.progress)
        assertEquals("Sync that could be an e-mail · 5 Dec", first.meeting)
        assertEquals("1 waiting for you", page.cards[1].waiting)
        assertEquals(listOf(1, 0, 3, 0), page.cards[1].parts)
    }

    @Test
    fun `with nothing starred every project is shown`() {
        val plain = Fixture.changed { tree -> tree.inside("settings") { it.with("favourites", json("[]")) } }
        val page = projectsPage(plain, zone = utc)
        assertEquals("Projects", page.title)
        assertFalse(page.others)
        assertEquals(listOf("checkout", "search", "other"), page.cards.map { it.id })
        assertEquals("Nothing waits for you", page.cards[2].waiting)
        assertFalse(page.cards[2].waits)
        assertEquals("", page.cards[2].meeting)

        val none = Fixture.changed { it.with("projects", json("[]")) }
        assertEquals("No projects yet.", projectsPage(none).nothing)
    }

    @Test
    fun `all projects are listed in short with their stars`() {
        val page = projectsPage(Fixture.snapshot, all = true, zone = utc)
        assertEquals("All projects", page.title)
        assertFalse(page.others)
        assertEquals(listOf("9 tasks · 4 waiting for you", "4 tasks · 1 waiting for you", "1 tasks · 0 waiting for you"), page.cards.map { it.waiting })
        assertEquals(listOf(true, true, false), page.cards.map { it.starred })
        assertEquals(Action("settings.update", settings = Action.Change(favourites = listOf("checkout", "search", "other"))), page.cards[2].star)
        assertEquals("a second press takes the star off", Action("settings.update", settings = Action.Change(favourites = listOf("search"))), page.cards[0].star)
    }

    @Test
    fun `only the favourites travel when a star is pressed`() {
        assertEquals(json("""{"type":"settings.update","settings":{"favourites":["checkout","search","other"]}}"""), json(Fixture.snapshot.starring("other").json()))
    }

    @Test
    fun `a project's head says what it is about and when it is due`() {
        val page = checkNotNull(project("checkout"))
        assertEquals("Checkout rewrite, take 3", page.name)
        assertTrue(page.starred)
        assertEquals("Saved cards and guest checkout, by a date the CEO announced on stage", page.focus)
        assertEquals(ProjectPage.Deadline("16 Dec", "Feature freeze. A real one this time, they say", "in 11 days", soon = true), page.deadline)
        assertEquals(listOf("Sync that could be an e-mail · 5 Dec", "2 knowledge notes"), page.facts)
        assertEquals(Action("task.add", scope = "checkout"), page.add)
        assertEquals("twenty days away is not soon", false, project("search")?.deadline?.soon)
        assertNull("a project that is not there has no page", project("gone"))
    }

    @Test
    fun `the board shows the tasks by stage`() {
        val page = checkNotNull(project("checkout"))
        assertEquals(listOf("Not started", "Assistant works", "Your review", "Colleagues' review", "Merge", "Release"), page.board.map { it.name })
        assertEquals(
            listOf(listOf("LAN-215", "LAN-232"), listOf("LAN-211"), listOf("LAN-204"), listOf("LAN-198", "LAN-176", "LAN-228"), listOf("LAN-187"), listOf("LAN-169")),
            page.board.map { column -> column.cards.map { it.key } },
        )
        assertEquals(ProjectPage.BoardCard("LAN-215", "Promo codes (marketing wants it yesterday)"), page.board[0].cards[0])
        assertEquals("●", page.board[0].cards[1].mark)
        assertEquals("Your turn: Read the plan: build it, or say what to change", page.board[0].cards[1].says)
        val failing = page.board[3].cards[1]
        assertEquals("▲", failing.mark)
        assertTrue(failing.wrong)
        assertEquals("Checks are failing on “Order confirmation, sent only once”", failing.says)
        assertNull(page.noTasks)

        val search = checkNotNull(project("search"))
        assertEquals("a stage with no task is left out, and so is what is done", listOf("Not started", "Assistant works", "Your review"), search.board.map { it.name })
        assertFalse(search.board.flatMap { it.cards }.any { it.key == "LAN-150" })
    }

    @Test
    fun `the list shows the tasks by whose turn it is`() {
        val page = checkNotNull(project("checkout"))
        assertEquals(listOf("Your turn", "Problem", "Assistant", "Colleagues", "Idle", "Not started"), page.list.map { it.turn.word })
        assertEquals(
            listOf(listOf("LAN-204", "LAN-198", "LAN-187", "LAN-232"), listOf("LAN-176"), listOf("LAN-211"), listOf("LAN-228"), listOf("LAN-169"), listOf("LAN-215")),
            page.list.map { group -> group.rows.map { it.key } },
        )
        assertEquals(
            ProjectPage.Row("LAN-228", "Receipts as PDF, because accounting prints them", stage = "Colleagues' review", text = "Waiting for Jonas Weber · 2 days"),
            page.list[3].rows[0],
        )
        assertEquals("Testing the guest form with emoji in every field · 14 min", page.list[2].rows[0].text)
        assertEquals("a task that was not started stands at no stage", "", page.list[5].rows[0].stage)
    }

    @Test
    fun `the owner's order of tasks is kept`() {
        val ordered = Fixture.changed { tree -> tree.inside("settings") { it.with("taskOrder", json("""["LAN-232","LAN-187","LAN-204"]""")) } }
        val page = checkNotNull(project("checkout", ordered))
        assertEquals(listOf("LAN-232", "LAN-187", "LAN-204", "LAN-198"), page.list[0].rows.map { it.key })
        assertEquals(listOf("LAN-232", "LAN-215"), page.board[0].cards.map { it.key })
    }

    @Test
    fun `who the owner waits for can be reminded`() {
        val page = checkNotNull(project("checkout"))
        val about = "a release date for the currency switcher; “soon” does not count"
        assertEquals(
            listOf(
                WaitRow(
                    who = "jonas-weber", name = "Jonas Weber", about = about, meta = "LAN-169 · 2 days · asked", button = "Remind", to = Place.Task("LAN-169"),
                    start = "Hi Jonas, a reminder: $about. Is there any news?", placeholder = "Your reminder to Jonas", note = "Goes to Jonas as your own message.",
                    action = Action("remind", id = "jonas-weber", scope = "checkout", about = about), done = "With the test data nothing is really sent",
                ),
            ),
            page.waiting,
        )
        assertEquals(
            listOf(
                "Guests give the e-mail first, the address second, their life story never · Sync that could be an e-mail",
                "Saved cards show the last four digits only. Legal asked twice. · Design review",
            ),
            page.decisions,
        )
        assertEquals(emptyList<WaitRow>(), project("search")?.waiting)

        val reminded = Fixture.changed { tree ->
            tree.asOwn().at("waitingAnswers", 0) { it.with("reminded", "2026-12-04T15:57:50Z").with("task", "").with("sent", JsonPrimitive(false)) }
        }
        val row = checkNotNull(project("checkout", reminded)).waiting.first()
        assertEquals("reminded 3 hours ago", row.meta)
        assertEquals("Remind again", row.button)
        assertNull(row.to)
        assertEquals("The reminder is sent", row.done)
    }

    @Test
    fun `the overview is what the assistant wrote`() {
        val page = checkNotNull(project("checkout"))
        assertTrue(page.hasOverview)
        val o = checkNotNull(page.overview)
        assertEquals("A new checkout: fewer steps, saved cards, buying without an account. The old one has been “temporary” since 2019.", o.about)
        assertEquals("You own the payment API and the checkout forms. Also the blame.", o.ownerPart)
        assertEquals(listOf("Jonas Weber"), o.blockers.map { it.name })
        assertEquals("A release date for the currency switcher (“soon” is not a date)", o.blockers[0].about)
        assertEquals("since 2 Dec", o.blockers[0].meta)
        assertEquals(
            Action("remind", id = "Jonas Weber", scope = "checkout", about = "A release date for the currency switcher (“soon” is not a date)"),
            o.blockers[0].action,
        )
        assertEquals(
            listOf(
                ProjectPage.Need("Merge the one-cent fix before accounting calls again", who = "Mira Okafor is waiting", to = Place.Task("LAN-187")),
                ProjectPage.Need("Answer Priya before she asks again in the public channel", who = "Priya Raman is waiting", to = Place.Task("LAN-198")),
            ),
            o.needs,
        )
        assertEquals(listOf("Payments", "Forms"), o.areas.map { it.name })
        assertEquals(ProjectPage.Part("Saved cards", "Pay without hunting for the wallet · in review"), o.areas[0].parts[0])
        assertEquals(listOf("Guests give the e-mail first — The receipt arrives even if the buyer runs away · Sync that could be an e-mail"), o.decisions)
        assertEquals("Written 5 hours ago", o.written)
    }

    @Test
    fun `documents are the ones the overview names and the notes`() {
        val page = checkNotNull(project("checkout"))
        assertEquals(
            listOf(
                ProjectPage.DocRow("doc:0", "Checkout: what is in scope, and what marketing thinks is", link = "https://docs.example.test/d/checkout-scope"),
                ProjectPage.DocRow("note:payment-provider-limits", "Payment provider limits", note = "updated 28 Nov", to = Place.Note("checkout", "payment-provider-limits")),
                ProjectPage.DocRow("note:guest-checkout-rules", "Guest checkout rules", note = "updated 1 Dec", to = Place.Note("checkout", "guest-checkout-rules")),
            ),
            page.documents,
        )

        val changed = Fixture.changed { tree ->
            tree.at("projects", 0) { p ->
                p.inside("brief") { it.with("documents", json("""[{"label":"Not a secure address","link":"http://docs.example.test/d/plain"}]""")) }
                    .with("notes", json("""[{"id":"n1","title":"Being written","writing":true},{"id":"n2","title":"For a task","task":"LAN-204","updated":"2026-12-03T10:00:00Z"}]"""))
            }
        }
        val docs = checkNotNull(project("checkout", changed)).documents
        assertNull("only a secure address is ever opened", docs[0].link)
        assertEquals(ProjectPage.DocRow("note:n1", "Being written", note = "the assistant is writing it…", writing = true), docs[1])
        assertEquals("LAN-204 · updated 3 Dec", docs[2].note)
    }

    @Test
    fun `a document that is also a note is shown once, as the note`() {
        val changed = Fixture.changed { tree ->
            tree.at("projects", 0) { p ->
                p.inside("brief") {
                    it.with("documents", json("""[{"label":"Scope","link":"https://docs.example.test/d/scope"},{"label":"Limits","link":"#/note/checkout/n1"},{"label":" guest rules ","link":"https://docs.example.test/d/rules"}]"""))
                }.with("notes", json("""[{"id":"n1","title":"Payment limits","updated":"2026-12-03T10:00:00Z"},{"id":"n2","title":"Guest rules","updated":"2026-12-03T10:00:00Z"}]"""))
            }
        }
        assertEquals(listOf("doc:0", "note:n1", "note:n2"), checkNotNull(project("checkout", changed)).documents.map { it.id })
    }

    @Test
    fun `a project without an overview says so`() {
        val other = checkNotNull(project("other"))
        assertTrue("with the test data the overview can always be asked for", other.hasOverview)
        assertNull(other.overview)
        assertEquals("No overview yet. With your agents connected, one can be written from this project's tasks.", other.noOverview)
        assertNull(other.deadline)
        assertEquals(emptyList<String>(), other.facts)
        assertEquals(listOf("Not started"), other.board.map { it.name })
        assertEquals(emptyList<ProjectPage.DocRow>(), other.documents)

        assertEquals("one's own project has no overview until something writes it", false, project("other", Fixture.own)?.hasOverview)
        assertEquals(true, project("checkout", Fixture.own)?.hasOverview)

        val empty = Fixture.changed { it.with("tasks", json("[]")) }
        assertEquals("No tasks yet. Write the first one: say what should be done, in your own words.", project("other", empty)?.noTasks)
    }

    @Test
    fun `an address of the browser client names a page of the app`() {
        assertEquals(Place.Task("LAN-187"), ProjectPage.place("#/task/LAN-187"))
        assertEquals(Place.Chat("LAN-204"), ProjectPage.place("#/task/LAN-204/chat"))
        assertEquals(Place.Review("rr2"), ProjectPage.place("#/review/rr2"))
        assertEquals(Place.Changes("lantern/web#388"), ProjectPage.place("#/changes/lantern%2Fweb%23388"))
        assertEquals(Place.Project("search"), ProjectPage.place("#/project/search"))
        assertNull(ProjectPage.place("#/errors"))
        assertNull(ProjectPage.place("https://example.test/#/task/LAN-1"))
    }

    @Test
    fun `a note is cut into what a page shows`() {
        assertEquals("Guest checkout rules", Fixture.note.title)
        assertEquals(
            listOf(
                MarkdownBlock.Heading(1, "Guest checkout rules"),
                MarkdownBlock.Item("1.", "The e-mail comes first."),
                MarkdownBlock.Item("2.", "An address is asked only for physical goods. A PDF needs no doorstep."),
                MarkdownBlock.Item("3.", "No account is created without an explicit choice. We are a shop, not a cult."),
            ),
            MarkdownBlock.parse(Fixture.note.markdown),
        )
        val text = "## Why\nOne line\nand the next.\n\n- first\n* second\n\n```\nlet a = 1\n\n# not a heading\n```\n#hashtag stays\n2019. A year, not a list"
        assertEquals(
            listOf(
                MarkdownBlock.Heading(2, "Why"),
                MarkdownBlock.Text("One line and the next."),
                MarkdownBlock.Item("•", "first"),
                MarkdownBlock.Item("•", "second"),
                MarkdownBlock.Code("let a = 1\n\n# not a heading"),
                MarkdownBlock.Text("#hashtag stays 2019. A year, not a list"),
            ),
            MarkdownBlock.parse(text),
        )
    }

    @Test
    fun `the assistant writes a document about the project`() {
        val ask = checkNotNull(checkNotNull(project("checkout")).writeDocument)
        assertEquals(DocumentAsk("checkout"), ask)
        assertEquals("A document about this project", ask.title)
        assertEquals("Who is it for, and how long? (optional)", ask.placeholder("summary"))
        assertEquals("What should the document be about?", ask.placeholder("other"))
        assertEquals(listOf("Summary", "Design note", "Release notes", "Handover", "Something else"), DocumentAsk.kinds.map { it.second })
        assertNull("something else needs words", ask.action("other", "  "))
        assertEquals(
            Action("document.write", scope = "checkout", task = "", mode = "summary", text = "", model = "", effort = ""),
            ask.action("summary", " "),
        )
        assertEquals(
            Action("document.write", scope = "checkout", task = "", mode = "other", text = "A map", model = "opus", effort = "high"),
            ask.action("other", " A map ", Picker("opus", "high")),
        )
        assertEquals("A document about this task", DocumentAsk("checkout", "LAN-204").title)
        assertEquals("a document is asked for with one's own data too, overview or not", DocumentAsk("other"), project("other", Fixture.own)?.writeDocument)
        assertEquals(DocumentAsk("checkout"), project("checkout", Fixture.own)?.writeDocument)
    }

    @Test
    fun `tasks keep the order the owner gave them`() {
        val page = checkNotNull(project("checkout"))
        assertEquals(listOf("LAN-204", "LAN-198", "LAN-187", "LAN-211", "LAN-215", "LAN-176", "LAN-232", "LAN-228", "LAN-169"), page.keys)
        assertNull("the first cannot go up", page.moved("LAN-204", -1))
        assertNull(page.moved("LAN-169", 1))
        assertNull(page.moved("LAN-999", 1))
        val down = checkNotNull(page.moved("LAN-204", 1)).settings?.taskOrder.orEmpty()
        assertEquals(listOf("LAN-198", "LAN-204", "LAN-187"), down.take(3))
        assertTrue("the whole order travels, the other projects' tasks too", "LAN-219" in down)
        assertEquals("settings.update", page.moved("LAN-204", 1)?.type)

        val ordered = Fixture.changed { it.inside("settings") { st -> st.with("taskOrder", json("[\"LAN-169\", \"LAN-221\", \"LAN-228\"]")) } }
        val again = checkNotNull(project("checkout", ordered))
        assertEquals("the named come first, the rest keep their places", listOf("LAN-169", "LAN-228", "LAN-204"), again.keys.take(3))
        val up = checkNotNull(again.moved("LAN-228", -1)).settings?.taskOrder.orEmpty()
        assertEquals("another project's task between them stays where it was", listOf("LAN-228", "LAN-169", "LAN-221"), up.take(3))
    }

    @Test
    fun `a quiet project waits behind a fold and a hidden one can be shown again`() {
        val s = Fixture.snapshot.copy(
            settings = Fixture.snapshot.settings.copy(favourites = emptyList()),
            projects = Fixture.snapshot.projects + Project("docs", "docs"),
            hiddenProjects = listOf(HiddenProject("design-tokens", "Design tokens")),
        )
        val page = projectsPage(s, zone = utc)
        assertEquals(listOf("checkout", "search", "other"), page.cards.map { it.id })
        assertEquals(listOf("docs"), page.quiet.map { it.id })
        assertEquals("+1 quiet", page.quietFold)
        assertEquals("Hidden (1)", page.hiddenFold)
        val row = page.hidden.single()
        assertEquals("Show", row.button)
        assertEquals(Action("pick.set", scope = "shown", id = "design-tokens", mode = "other"), row.show)
        val all = projectsPage(s, all = true, zone = utc)
        assertTrue("the full list has every project, the quiet too", "docs" in all.cards.map { it.id })
        assertTrue(all.quiet.isEmpty() && all.hidden.isEmpty())
        val read = checkNotNull(Snapshot.parse("""{"hiddenProjects":[{"id":"a","name":"A"}],"projects":[{"id":"b","name":"B","briefWriting":true,"briefError":"it broke"}]}"""))
        assertEquals(listOf(HiddenProject("a", "A")), read.hiddenProjects)
        assertTrue(read.projects[0].briefWriting)
        assertEquals("it broke", read.projects[0].briefError)
        assertFalse("a project whose overview is being written is not quiet", read.isQuiet(read.projects[0]))
    }

    @Test
    fun `the overview is written on asking and a project can be hidden`() {
        val own = checkNotNull(project("other", Fixture.own))
        assertEquals(ProjectPage.WRITE_OVERVIEW, own.overviewButton)
        assertFalse(own.overviewWriting)
        assertEquals(Action("project.overview", scope = "other", model = "", effort = ""), own.writeOverview())
        assertEquals("the model picked travels", "opus", own.writeOverview(Picker(model = "opus")).model)
        assertEquals(Action("pick.set", scope = "shown", id = "other", mode = "hidden"), own.hide)
        assertEquals(ProjectPage.REFRESH, checkNotNull(project("checkout", Fixture.own)).overviewButton)

        val writing = Fixture.own.copy(projects = Fixture.own.projects.map { if (it.id == "other") it.copy(briefWriting = true) else it })
        val page = checkNotNull(project("other", writing))
        assertTrue("the overview tab shows while it is written", page.hasOverview)
        assertTrue(page.overviewWriting)
        assertEquals("no button while it is written", "", page.overviewButton)
        assertEquals("", page.noOverview)
    }
}
