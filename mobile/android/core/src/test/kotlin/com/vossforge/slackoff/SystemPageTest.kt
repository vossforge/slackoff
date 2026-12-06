// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The errors of the week and the System page say what the browser client
// says for the same snapshot.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.CardButton
import com.vossforge.slackoff.model.Deed
import com.vossforge.slackoff.model.ErrorRow
import com.vossforge.slackoff.model.Lead
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.Setup
import com.vossforge.slackoff.model.Snapshot
import com.vossforge.slackoff.model.SystemPage
import com.vossforge.slackoff.model.endedSignIn
import com.vossforge.slackoff.model.errorsLead
import com.vossforge.slackoff.model.errorsPage
import com.vossforge.slackoff.model.homePage
import com.vossforge.slackoff.model.systemPage
import com.vossforge.slackoff.net.SessionInfo
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ErrorsPageTest {
    private fun page(snapshot: Snapshot = Fixture.snapshot, filter: String = "open", words: String = "") = errorsPage(snapshot, filter, words, Fixture.now)

    @Test
    fun `what nobody reacted to comes first, then the newest`() {
        val page = page()
        assertEquals("Alerts of the last 7 days, read 35 min ago", page.note)
        assertFalse(page.failed)
        assertNull(page.nothing)
        assertEquals(listOf("All 3", "Nobody reacted 1", "Taken 1", "With my mark 1", "Hidden 0"), page.filters.map { it.label })
        assertEquals(listOf("payment-timeout", "search-index-lag", "image-resize-oom"), page.rows.map { it.id })
        val first = page.rows[0]
        assertEquals("Payment provider fell asleep mid-payment", first.title)
        assertEquals("ERROR payment: provider call timed out after 10s (route /pay)", first.text)
        assertEquals(listOf("3×", "3 hours ago", "Nobody reacted", "new"), listOf(first.times, first.last, first.state, first.kind))
        assertEquals("https://logs.example.test/search?q=payment-timeout", first.logs)
        assertEquals("https://chat.example.test/archives/alerts/p5001", first.alert)
        assertEquals(listOf("On it", "Checked", "Hide"), first.marks.map { it.label })
        assertEquals(Action("error.mark", id = "payment-timeout", mark = "fine"), first.marks[2].action)
        assertNull(first.again)
        assertEquals(listOf("I am on it", "mine", "9 hours ago"), listOf(page.rows[1].state, page.rows[1].kind, page.rows[1].last))
        assertEquals(listOf(true, false, false), page.rows[1].marks.map { it.on })
        assertEquals("pressing the same mark again takes it off", Action("error.mark", id = "search-index-lag", mark = ""), page.rows[1].marks[0].action)
        assertEquals(listOf("Dana · :eyes:", "3 days ago"), listOf(page.rows[2].state, page.rows[2].last))
    }

    @Test
    fun `the list is narrowed by state and by words`() {
        assertEquals(listOf("search-index-lag"), page(filter = "mine").rows.map { it.id })
        assertEquals(listOf("image-resize-oom"), page(filter = "reacted").rows.map { it.id })
        assertEquals("the words are looked for in the title and in the log line", listOf("image-resize-oom"), page(words = " RESIZER ").rows.map { it.id })
        val hidden = page(filter = "hidden")
        assertEquals(emptyList<ErrorRow>(), hidden.rows)
        assertEquals("Nothing fits this filter.", hidden.noFit)
    }

    @Test
    fun `a hidden error can be shown again`() {
        val snapshot = Fixture.changed { tree ->
            tree.inside("errors") { errors -> errors.at("groups", 0) { it.with("mark", "fine") }.at("groups", 1) { it.with("logs", "http://logs.example.test/plain") } }
        }
        assertEquals(listOf("search-index-lag", "image-resize-oom"), page(snapshot).rows.map { it.id })
        assertEquals("All 2", page(snapshot).filters.first().label)
        assertNull("only a secure address is ever opened", page(snapshot).rows[0].logs)
        val row = page(snapshot, filter = "hidden").rows.first()
        assertEquals(listOf("Hidden", "hidden"), listOf(row.state, row.kind))
        assertEquals(emptyList<ErrorRow.Mark>(), row.marks)
        assertEquals(Action("error.mark", id = "payment-timeout", mark = ""), row.again)
        assertNull("the one nobody took is hidden; the others somebody took", snapshot.errorsLead)
        assertEquals(Lead("1 error nobody took", Place.Errors), homePage(Fixture.snapshot, Fixture.now).errors)
    }

    @Test
    fun `no errors, and a channel that could not be read`() {
        val none = Fixture.changed { it.with("errors", json("""{"readAt":"2026-12-04T18:22:46Z","groups":[],"partial":true}""")) }
        assertEquals("No errors this week.", page(none).nothing)
        assertEquals("Alerts of the last 7 days, read 35 min ago Only the newest alerts are shown.", page(none).note)
        assertNull(none.errorsLead)
        val failed = Fixture.changed { it.with("errors", json("""{"error":"the channel is gone","groups":[]}""")) }
        assertEquals("The alert channel could not be read: the channel is gone", page(failed).note)
        assertTrue(page(failed).failed)
    }

    @Test
    fun `a reply goes to the alert's thread, a note stays here, and a mark the chat cannot show is said quietly`() {
        val first = page().rows[0]
        assertNull("without a message in the chat there is no thread to reply in", first.reply)
        assertEquals(listOf(null, null, null, "Add a note"), listOf(first.note, first.replied, first.markChat, first.noteLabel))
        val snapshot = Fixture.changed { tree ->
            tree.inside("errors") { errors ->
                errors.at("groups", 0) { g ->
                    g.at("alerts", 0) { it.with("chat", "C0DEMOALRT/1700000001.000100") }
                        .with("note", "Happens when the provider deploys.").with("reply", "Looking at it").with("markChat", "here")
                }.at("groups", 1) { it.with("markChat", "left") }
            }
        }
        val row = page(snapshot).rows[0]
        assertEquals(listOf("Reply again", "Happens when the provider deploys.", "You replied: Looking at it", "Only in SlackOff", "Edit the note"), listOf(row.reply, row.note, row.replied, row.markChat, row.noteLabel))
        assertEquals("The reaction stays in the chat", page(snapshot).rows[1].markChat)
        assertEquals(Action("error.reply", id = "payment-timeout", text = "On it"), row.replying(" On it "))
        assertEquals(json("""{"type":"error.note","id":"payment-timeout","text":""}"""), json(row.noting(" ").json()))
        assertNull(
            "a chat that cannot send has no reply",
            page(Fixture.changed { tree ->
                tree.inside("errors") { e -> e.at("groups", 0) { g -> g.at("alerts", 0) { it.with("chat", "C1/2") } } }
                    .inside("chat") { it.with("cannot", json("""["reply"]""")) }
            }).rows[0].reply,
        )
    }

    @Test
    fun `a mark travels even when it is taken off`() {
        assertEquals(json("""{"type":"error.mark","id":"payment-timeout","mark":""}"""), json(Action("error.mark", id = "payment-timeout", mark = "").json()))
    }
}

class SystemPageTest {
    private fun page(snapshot: Snapshot = Fixture.snapshot, session: SessionInfo? = null, offline: Boolean = false) = systemPage(snapshot, session, offline, Fixture.now)

    private val own = Fixture.changed { tree ->
        tree.asOwn().with("capabilities", json("""[{"id":"assistant","state":"ready"}]""")).with(
            "setup",
            json(
                """{"engine":"claude-code","keyPlace":"keychain","models":[{"what":"Thinking","model":"the strongest"}],"engines":[
                    {"id":"claude-code","name":"Claude Code","installed":true,"version":"2.1"},{"id":"codex","name":"Codex","installed":true},
                    {"id":"gemini","name":"Gemini","installed":true,"readsOnly":true},{"id":"absent","name":"Absent","installed":false}]}""",
            ),
        )
    }

    @Test
    fun `with the test data everything that is connected is listed`() {
        val page = page()
        assertFalse(page.own)
        assertEquals(Lead("Change this app", Place.AppChat), page.change)
        assertEquals("what is about to end comes first", listOf("codex", "claude-code", "gemini", "github", "chat"), page.accesses.map { it.id })
        assertEquals(
            SystemPage.AccessRow(
                "codex", "Codex", "Expires soon", "expiring", "1 day left · Sign in again before it ends, so work does not stop.",
                CardButton("Sign in to Codex", primary = true, does = Deed.Send(Action("access.signIn", id = "codex")), done = "Signed in to Codex"),
            ),
            page.accesses[0],
        )
        assertEquals(SystemPage.AccessRow("claude-code", "Claude Code", "Connected", "ok", "Signed in."), page.accesses[1])
        assertFalse(page.allConnected)
        assertEquals(
            listOf(
                SystemPage.Fact("Running", "212 GB free · data: Test data"),
                SystemPage.Fact("Last overnight run", "9 hours ago: Two tasks moved forward, nothing caught fire."),
            ),
            page.server,
        )
        assertEquals("Clean now", page.cleanup?.label)
        assertEquals(true, page.cleanup?.text?.endsWith("Code and tickets are not touched. Last ran 9 hours ago · 3 made shorter · 1 still long"))
        assertEquals(listOf("Sync with the tracker", "Overnight work", "Nightly conversation cleanup"), page.schedule.map { it.title })
        assertEquals(listOf(true, true, true), page.schedule.map { it.on })
        assertEquals(Action("settings.update", settings = Action.Change(cleanup = false)), page.schedule[2].press)
        assertEquals("", page.answerStyle)
        assertEquals("system", page.theme)
        assertEquals(emptyList<SystemPage.AgentRow>(), page.agents)
        assertNull(page.reads)
        assertNull(Fixture.snapshot.endedSignIn)
    }

    @Test
    fun `only the setting that changes travels`() {
        assertEquals(json("""{"type":"settings.update","settings":{"trackerSync":false}}"""), json(page().schedule[0].press.json()))
    }

    @Test
    fun `a server that is away and a night that failed are said`() {
        val failed = Fixture.changed { tree ->
            tree.inside("server") { it.with("lastOvernight", json("""{"time":"2026-12-04T09:57:46Z","ok":false,"text":"The tests ran out of disk."}""")) }
                .inside("cleanup") { it.with("running", json("true")).with("lastRun", "") }
                .at("accesses", 1) { it.with("status", "expired") }
        }
        val page = page(failed, offline = true)
        assertEquals(SystemPage.Fact("Not reachable", "212 GB free · data: Test data", wrong = true), page.server[0])
        assertEquals(SystemPage.Fact("Last overnight run", "9 hours ago, failed: The tests ran out of disk.", wrong = true), page.server[1])
        assertEquals("Cleaning…", page.cleanup?.label)
        assertEquals(true, page.cleanup?.text?.contains("Has not run yet"))
        assertEquals("Sign-in needed", page.accesses[0].state)
        assertEquals("The sign-in to Codex has ended.", failed.endedSignIn)
    }

    @Test
    fun `the way to one's own data depends on what the server keeps`() {
        assertEquals(
            SystemPage.OwnData("This run of the app keeps nothing, so it shows the test data only. Start it without -memory to connect your own accounts."),
            page().ownData,
        )
        var session = SessionInfo(canConnect = true)
        assertEquals("the first set-up stays on the computer", "", page(session = session).ownData.button)
        session = session.copy(passphraseSet = true)
        assertEquals(
            SystemPage.OwnData("Your connections are kept behind your passphrase.", "Switch to your own data", needsPassphrase = true),
            page(session = session).ownData,
        )
        session = session.copy(signedIn = true)
        assertEquals(
            SystemPage.OwnData("Your connections are kept behind your passphrase.", "Switch to your own data", canSignOut = true),
            page(session = session).ownData,
        )
    }

    @Test
    fun `with one's own data the page says what the work runs on`() {
        val page = page(own)
        assertTrue(page.own)
        assertNull("the app is changed from the phone only where that was set up", page.change)
        assertEquals(listOf("In use", "", "Answers when picked", ""), page.agents.map { it.chip })
        assertEquals("Found on this machine, version 2.1", page.agents[0].text)
        assertEquals(CardButton("Use this one", does = Deed.Send(Action("setup.engine", id = "codex")), done = "Codex is in use now"), page.agents[1].button)
        assertEquals("Not found on this machine", page.agents[3].text)
        assertNull(page.agents[3].button)
        assertEquals("the other accounts are connected inside the agent", listOf("github"), page.accesses.map { it.id })
        assertEquals("Connected with your own login.", page.accesses[0].text)
        assertNull(page.accesses[0].button)
        assertEquals("Connect your tools inside Claude Code", page.insideTitle)
        assertEquals(listOf("Thinking: the strongest"), page.models)
        assertEquals(true, page.shorter?.on)
        assertEquals(SystemPage.Reads("none", ""), page.reads)
        assertEquals(listOf("Running", "Saved sign-ins are encrypted."), page.server.map { it.title })
        assertEquals("Their key is kept in the system keychain.", page.server[1].text)
        assertEquals(emptyList<SystemPage.Switch>(), page.schedule)
        assertNull(page.cleanup)
    }

    @Test
    fun `code hosts take a token once, and say how to let it go`() {
        val hosts = page(Fixture.ownData).codeHosts
        assertEquals(listOf("github", "gitlab"), hosts.map { it.id })
        val github = hosts[0]
        assertTrue(github.connected)
        assertEquals("Connected as demo-owner.", github.text)
        assertEquals("Change the token", github.open)
        assertEquals("Paste a GitHub token", github.placeholder)
        val off = checkNotNull(github.disconnect)
        assertEquals("Disconnect GitHub?", off.confirm?.title)
        assertEquals("GitHub is disconnected", off.done)
        assertEquals(Deed.Send(Action("integration.disconnect", id = "github")), off.does)
        assertEquals("no address travels where none is asked for", Action("integration.connect", id = "github", secret = "ghp-pretend", address = ""), github.action(" ghp-pretend ", "elsewhere"))

        val gitlab = hosts[1]
        assertFalse(gitlab.connected)
        assertTrue(gitlab.asksAddress)
        assertEquals("Connect GitLab", gitlab.open)
        assertNull(gitlab.disconnect)
        assertNull("nothing pasted, nothing sent", gitlab.action("  "))
        assertEquals(Action("integration.connect", id = "gitlab", secret = "glpat-x", address = "gitlab.example.test"), gitlab.action("glpat-x", " gitlab.example.test "))
        assertTrue(page().codeHosts.none { it.connected && it.asking })
    }

    @Test
    fun `what the assistant knows and what it learned`() {
        val p = page(Fixture.ownData)
        val k = checkNotNull(p.knowledge)
        // one closed line, as the owner left it, and open by itself while there is a problem
        assertEquals("Knowledge · 1 file", k.line)
        assertFalse(k.open(false))
        assertTrue(k.open(true))
        assertTrue(k.copy(problem = "▲ broken").open(false))
        assertEquals("Add file", com.vossforge.slackoff.model.KnowledgePart.CHOOSE)
        assertEquals("team-notes.zip", k.archives[0].name)
        assertEquals("42 files · 2 MB · added ${com.vossforge.slackoff.model.Words.ago("2026-12-03T10:00:00Z", Fixture.now)} · 3 files were left out (not text, or too large)", k.archives[0].text)
        assertEquals("Remove “team-notes.zip”?", k.archives[0].remove.confirm?.title)
        assertEquals("Read it again", k.read?.label)
        assertFalse(checkNotNull(k.read).primary)
        assertFalse(k.choosePrimary)
        assertTrue(k.summary.orEmpty().startsWith("The team ships the web shop"))

        val l = checkNotNull(p.learned)
        assertEquals("Study everything again", l.study?.label)
        assertEquals(listOf("lantern/web", "How you write"), l.notes.map { it.name })
        assertEquals("Edit", l.notes[0].edit)
        assertEquals("The note: lantern/web", l.notes[0].label)
        assertTrue(l.notes[0].note.startsWith("written "))
        assertEquals(Action("learn.edit", id = "voice", text = "Short."), l.notes[1].save(" Short. "))
        assertEquals(Action("learn.study", id = "repo:lantern/web"), (l.notes[0].again?.does as Deed.Send).action)
    }

    @Test
    fun `a connected notes folder says when it was read and can be read again`() {
        val k0 = checkNotNull(Fixture.ownData.knowledge)
        val folder = com.vossforge.slackoff.model.Knowledge.Archive("f1", "notes", 12, 40_000, 0, "2026-12-03T10:00:00Z", folder = "~/notes")
        val knowledge = k0.copy(
            archives = k0.archives + folder,
            folder = com.vossforge.slackoff.model.Knowledge.Folder("~/notes", "2026-12-03T10:00:00Z", 30),
            main = listOf("notes/projects", "notes/decisions"),
        )
        val k = checkNotNull(page(Fixture.ownData.copy(knowledge = knowledge)).knowledge)
        // the folder stands apart from the files given by hand
        assertEquals(listOf("team-notes.zip"), k.archives.map { it.name })
        val f = checkNotNull(k.folder)
        assertEquals("~/notes", f.path)
        assertEquals("12 files · read ${com.vossforge.slackoff.model.Words.ago("2026-12-03T10:00:00Z", Fixture.now)} · read again every 30 minutes; never changed", f.text)
        assertEquals("Main folders: notes/projects, notes/decisions", f.main)
        assertEquals(Deed.Send(Action("knowledge.sync")), f.sync?.does)
        assertEquals(Deed.Send(Action("knowledge.remove", id = "f1")), f.disconnect?.does)
        assertEquals("Disconnect this folder?", f.disconnect?.confirm?.title)
        assertNull(f.problem)
        assertFalse(k.open(false))

        // while it is read again there is no button, and a folder that is gone opens the fold
        val busy = checkNotNull(page(Fixture.ownData.copy(knowledge = knowledge.copy(syncing = true))).knowledge).folder
        assertNull(busy?.sync)
        assertEquals("Reading the folder…", busy?.syncing)
        val gone = checkNotNull(page(Fixture.ownData.copy(knowledge = knowledge.copy(folder = knowledge.folder?.copy(problem = "The folder could not be read")))).knowledge)
        assertEquals("▲ The folder could not be read", gone.folder?.problem)
        assertTrue(gone.open(false))
    }

    @Test
    fun `the snapshot brings the notes folder`() {
        val s = checkNotNull(Snapshot.parse(
            """{"knowledge":{"archives":[{"id":"f1","name":"notes","files":3,"bytes":10,"added":"2026-12-03T10:00:00Z","folder":"~/notes"}],""" +
                """"folder":{"path":"~/notes","readAt":"2026-12-03T10:00:00Z","every":30},"syncing":true,"main":["notes/projects"],"folders":["notes/projects"]}}""",
        ))
        val k = checkNotNull(s.knowledge)
        assertEquals(com.vossforge.slackoff.model.Knowledge.Folder("~/notes", "2026-12-03T10:00:00Z", 30), k.folder)
        assertEquals("~/notes", k.archives[0].folder)
        assertTrue(k.syncing)
        assertEquals(listOf("notes/projects"), k.main)
    }

    @Test
    fun `how the assistant answers, and where the settings are`() {
        val p = page(Fixture.ownData)
        assertEquals("Detailed answers · in your words: “Short, plain sentences.”", p.answers(true))
        assertEquals("Short answers · in your words: “Short, plain sentences.”", p.answers(false))
        assertEquals("Short answers · nothing in your own words yet", com.vossforge.slackoff.model.Answers.line(false, "  "))
        assertEquals("Detailed answers · in your words: “" + "a".repeat(70) + "…”", com.vossforge.slackoff.model.Answers.line(true, "a".repeat(80)))
        assertEquals(Lead("Open Settings", Place.Settings), p.settings)
        assertEquals("What the app reads", SystemPage.READS)
    }

    @Test
    fun `an agent its plan stops says so in one warning line, and nothing while all is fine`() {
        val utc = java.time.ZoneOffset.UTC
        val soon = Fixture.now.plusSeconds(7200)
        val limit = Setup.Plan("limit", "Usage limit", soon.toString(), "It works again after the reset.", "https://example.test/usage", "Open usage")
        val codex = Setup.Engine("codex", "Codex", true, signed = "yes")
        assertNull("all is fine", SystemPage.PlanLine.of(codex, Fixture.now, utc))
        assertEquals(
            SystemPage.PlanLine("Usage limit until " + java.time.format.DateTimeFormatter.ofPattern("HH:mm").withZone(utc).format(soon) + ". It works again after the reset.", "https://example.test/usage", "Open usage ↗"),
            SystemPage.PlanLine.of(codex.copy(plan = limit), Fixture.now, utc),
        )
        assertNull("the limit has reset", SystemPage.PlanLine.of(codex.copy(plan = limit), soon.plusSeconds(60), utc))
        assertEquals(
            SystemPage.PlanLine("Subscription ended. Renew the plan to keep working."),
            SystemPage.PlanLine.of(codex.copy(plan = Setup.Plan("plan", "Subscription ended", fix = "Renew the plan to keep working.")), Fixture.now, utc),
        )
        val out = Setup.Plan("signin", "Signed out", fix = "Sign in again.")
        assertNull("\"Not signed in\" says it already", SystemPage.PlanLine.of(codex.copy(signed = "none", plan = out), Fixture.now, utc))
    }
}
