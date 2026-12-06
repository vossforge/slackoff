// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The changes of one pull request say what the browser client says for the
// same snapshot.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.CLOSE_WHY
import com.vossforge.slackoff.model.CardButton
import com.vossforge.slackoff.model.Changes
import com.vossforge.slackoff.model.CommitLine
import com.vossforge.slackoff.model.CheckRow
import com.vossforge.slackoff.model.Confirm
import com.vossforge.slackoff.model.Editor
import com.vossforge.slackoff.model.HostLink
import com.vossforge.slackoff.model.ReviewAsk
import com.vossforge.slackoff.model.TestsTab
import com.vossforge.slackoff.model.Lead
import com.vossforge.slackoff.model.NoteBox
import com.vossforge.slackoff.model.Offer
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.Plaque
import com.vossforge.slackoff.model.Sibling
import com.vossforge.slackoff.model.Snapshot
import com.vossforge.slackoff.model.ThreadBox
import com.vossforge.slackoff.model.ThreadLine
import com.vossforge.slackoff.model.Turn
import com.vossforge.slackoff.model.Words
import com.vossforge.slackoff.model.changesPage
import com.vossforge.slackoff.model.reason
import com.vossforge.slackoff.model.taskPage
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ChangesPageTest {
    private val read = Changes.Files(Fixture.files)
    private val savedCards = "lantern/api@agent/LAN-204-saved-cards"
    private val synonyms = "lantern/search@agent/LAN-221-synonyms"
    private val nothing = emptyList<Offer>()

    private fun page(id: String, s: Snapshot = Fixture.snapshot, changes: Changes? = read, showSettled: Boolean = false, thread: String? = null) =
        changesPage(s, id, changes, showSettled, thread, Fixture.now)

    @Test
    fun `a published pull request with a reviewer's comment`() {
        val p = checkNotNull(page("lantern/web#388"))
        assertEquals(Lead("LAN-198 · Autocomplete that knows where you live", Place.Task("LAN-198")), p.task)
        assertEquals("Autocomplete that knows where you live", p.title)
        assertEquals("Open", p.badge)
        assertEquals("lantern/web #388 · main ← agent/LAN-198-address-autocomplete", p.name)
        assertEquals("Reviewers: Tomas Lind has not answered, Priya Raman commented", p.reviewers)
        assertEquals("the only pull request of its task", emptyList<Sibling>(), p.siblings)
        assertNull(p.plaque)
        assertEquals(Turn.of("mine"), p.turn)
        assertEquals("Reply to Priya Raman · 6 hours", p.turnText)
        assertFalse(p.bare)
        assertEquals("all passed", p.checksNote)
        assertFalse(p.checksWrong)
        assertEquals("passed", p.checks.firstOrNull()?.state)
        assertEquals(
            listOf(
                ThreadLine("t1", "checkout/address-form.ts", "Priya Raman: Why wait 250 ms before suggesting? On fast internet it feels like the form is rethinking its life.",
                    14, placed = true, link = HostLink("Open on the code host", "https://code.example.test/lantern/web/pull/388#discussion-1"),
                ),
            ),
            p.openThreads,
        )
        assertEquals(listOf("checkout/address-form.ts", "checkout/checkout-page.ts"), p.files.map { it.name })
        assertNull(p.noCode)
        assertNull(p.hint)
        assertEquals("1 answered comment is hidden.", p.settled)
        assertEquals("Show it", p.settledButton)

        assertEquals(
            listOf(
                ThreadBox(
                    "t1", "checkout/address-form.ts", 14, "Priya Raman", "6 hours ago",
                    "Why wait 250 ms before suggesting? On fast internet it feels like the form is rethinking its life.",
                    open = true,
                    draft = "It is rethinking our invoice: the provider bills per request, and 250 ms cuts requests by about two thirds in our tests. " +
                        "Happy to try 150 ms if that feels better.",
                    draftNote = "The assistant drafted this reply:", placeholder = "Your reply to Priya Raman", canSkip = true,
                    publishLines = listOf("It will be posted in the thread on the code host, under your name."),
                ),
            ),
            p.threads,
        )

        assertEquals(
            Editor(
                placeholder = "Your comment, or a question for the assistant", discuss = "Ask the assistant",
                comment = "Post on the code host", there = "the code host",
                task = "LAN-198", first = "Post on the code host",
            ),
            p.editor,
        )
        assertEquals("nothing to approve or merge", nothing, p.offers)
        assertEquals(emptyList<String>(), p.bottomNotes)
    }

    @Test
    fun `what is settled is shown only when asked for`() {
        val all = checkNotNull(page("lantern/web#388", showSettled = true))
        assertEquals("1 answered comment is shown.", all.settled)
        assertEquals("Hide it", all.settledButton)
        assertEquals(listOf("t1", "t2"), all.threads.map { it.id })
        assertFalse(all.threads[1].open)
        assertEquals("You already replied: Escape closes it and focus goes back to the field. The laptop is safe.", all.threads[1].closed)

        assertEquals("a link to one comment shows it whatever its state", listOf("t1", "t2"), page("lantern/web#388", thread = "t2")?.threads?.map { it.id })

        val undrafted = checkNotNull(page("lantern/web#388", Fixture.changed { tree -> tree.at("reviewerThreads", 0) { it.with("draftReply", "") } }))
        val box = undrafted.threads[0]
        assertEquals("", box.noDraft)
        assertEquals("Reply", box.replyLabel)
        assertTrue("the comment can go to the assistant of the task", box.canHand)
        assertTrue("the test data offers what one's own data offers", box.canSkip)
    }

    @Test
    fun `a reply whose fix is not pushed goes out only with the push`() {
        val pending = checkNotNull(page("lantern/web#388", Fixture.changed { tree -> tree.at("reviewerThreads", 0) { it.with("fixPending", JsonPrimitive(true)) } }))
        val box = pending.threads[0]
        assertTrue(box.pushFix)
        assertEquals("The assistant drafted this reply · fix not pushed yet", box.draftNote)
        assertTrue(box.publishLines.single(), box.publishLines.single().startsWith("The fix is pushed to ") && box.publishLines.single().contains("then the reply is posted"))

        val pushed = checkNotNull(page("lantern/web#388")).threads[0]
        assertFalse("the state shows only while it is true", pushed.pushFix)
        assertFalse(pushed.draftNote.contains("not pushed"))
    }

    @Test
    fun `a local branch is talked over with the assistant and approved`() {
        val p = checkNotNull(page(savedCards))
        assertTrue(p.onlyLocal)
        assertEquals("Local", p.badge)
        assertEquals("lantern/api · local branch · main ← agent/LAN-204-saved-cards", p.name)
        assertEquals(
            listOf(
                Sibling(savedCards, "Code", "lantern/api", "Local", current = true),
                Sibling("lantern/docs@agent/LAN-204-saved-cards", "Docs", "lantern/docs", "Local", current = false),
            ),
            p.siblings,
        )
        assertEquals("Review and approve", p.turnText)
        assertEquals("They start when it is published.", p.checksEmpty)
        assertEquals("start when it is published", p.checksNote)
        assertEquals("The assistant's own tests passed", p.testsLine)
        assertEquals("Adds saved cards.\n", p.description.take(18))
        assertNull("the owner has commented here already", p.hint)

        assertEquals(listOf("n2", "n3"), p.notes.map { it.id })
        assertEquals(
            NoteBox(
                "n2", "payments/cards.go", 28, "new", "A card expires at the end of its month, not on the 1st. Let it live.",
                said = listOf(
                    NoteBox.Said(true, "You", "1 day ago", "A card expires at the end of its month, not on the 1st. Let it live."),
                    NoteBox.Said(false, "Assistant", "1 day ago", "Fixed: a card now lives through the last day of its month. Added a test for that final day."),
                ),
                short = "A card expires at the end of its month, not on the 1st. Let it live.",
            ),
            p.notes[0],
        )

        assertEquals(
            Editor(
                placeholder = "Your comment, or a question for the assistant",
                discuss = "Ask the assistant", comment = "Post on the code host with the branch", commentDone = "Kept. It is posted when you publish this branch",
                onlyLocal = true, task = "LAN-204", first = "Ask the assistant",
            ),
            p.editor,
        )

        val asks = Confirm(
            "Approve these changes?",
            listOf(
                "The app pushes nothing. After your yes you get the exact command to publish the branch yourself.",
                "• Pay without finding the wallet — lantern/api, main ← agent/LAN-204-saved-cards",
                "• Explain saved cards to future us — lantern/docs, main ← agent/LAN-204-saved-cards",
            ),
            yes = "Approve",
        )
        assertEquals(listOf(Offer("Approve", confirm = asks, action = Action("task.approve", task = "LAN-204"), then = Place.Task("LAN-204"))), p.offers)
        assertFalse(p.approveDisabled)
    }

    @Test
    fun `a note that is resolved or meant for colleagues`() {
        val s = Fixture.changed { tree -> tree.at("lineNotes", 1) { it.with("status", "resolved") }.at("lineNotes", 2) { it.with("status", "waiting") } }
        val p = checkNotNull(page(savedCards, s))
        assertEquals("1 resolved comment is hidden.", p.settled)
        assertEquals(listOf("n3"), p.notes.map { it.id })
        assertEquals("For reviewers · posted when you publish this · 1 day ago", p.notes[0].forReviewers)
        val all = checkNotNull(page(savedCards, s, showSettled = true))
        assertTrue(all.notes[0].resolved)
    }

    @Test
    fun `with own data approving publishes nothing`() {
        val own = Fixture.changed { it.asOwn().with("capabilities", json("""[{"id":"pulls","state":"ready"},{"id":"tasks","state":"ready"}]""")) }
        val p = checkNotNull(page(savedCards, own))
        val asks = Confirm(
            "Approve these changes?",
            listOf(
                "The app pushes nothing. After your yes you get the exact command to publish the branch yourself.",
                "• Pay without finding the wallet — lantern/api, main ← agent/LAN-204-saved-cards",
                "• Explain saved cards to future us — lantern/docs, main ← agent/LAN-204-saved-cards",
            ),
            yes = "Approve",
        )
        assertEquals(listOf(Offer("Approve", confirm = asks, action = Action("task.approve", task = "LAN-204"), then = Place.Task("LAN-204"))), p.offers)
        assertEquals("both, always, the assistant first on a local branch", listOf("Ask the assistant", "Post on the code host"), listOf(p.editor.discuss, p.editor.comment))
        assertEquals("Ask the assistant", p.editor.first)
        assertEquals(
            "a comment cannot wait to be posted with the branch, which the owner publishes: it says why instead",
            "This branch is not published yet. Publish it first, then post your comment on the code host.", p.editor.notYet,
        )

        val command = "git push origin agent/LAN-204-saved-cards"
        val approved = Fixture.changed { tree -> tree.at("pullRequests", 0) { it.with("approved", json("true")).with("publish", command) } }
        val after = checkNotNull(page(savedCards, approved))
        assertEquals(
            "You approved “Pay without finding the wallet”. Publishing is yours: run this in a terminal, then open the pull request on the code host.",
            after.publish?.words,
        )
        assertEquals(command, after.publish?.command)
        assertEquals(listOf("You approved this; the command to publish it is above."), after.bottomNotes)
        assertEquals(nothing, after.offers)
        assertEquals(listOf(command), taskPage(approved, "LAN-204", Fixture.now)?.publishes?.map { it.command })
    }

    /** lantern/web #388 as the owner's own pull request that no task holds, conflicting with main. */
    private fun ownConflict(fix: String? = null) = Fixture.changed { tree ->
        tree.asOwn().having("pullRequests", "lantern/web#388") {
            val own = it.with("task", "").with("yours", json("true")).with("conflict", json("true")).with("head", "mia/footer").with("host", "GitHub")
            if (fix == null) own else own.with("fix", json(fix))
        }
    }

    @Test
    fun `a line of one's own published pull request is posted on its host or asked about, task or not`() {
        val p = checkNotNull(page("lantern/web#388", ownConflict()))
        assertEquals(
            Editor(
                placeholder = "Your comment, or a question for the assistant", discuss = "Ask the assistant",
                comment = "Post on GitHub", commentDone = "Your comment is posted", there = "GitHub", first = "Post on GitHub",
            ),
            p.editor,
        )
    }

    @Test
    fun `the owner's own conflicted pull request is fixed by the assistant and pushed after one more yes`() {
        val ask = checkNotNull(page("lantern/web#388", ownConflict()))
        // the assistant does it: the choice of who does it is joined to the button
        assertEquals(listOf(Offer("Fix the conflict", action = Action("pr.fixConflicts", pr = "lantern/web#388"), picks = true)), ask.actions.dropLast(2))
        assertTrue("on the Home card too", CardButton(ask.actions.first()).picks)

        val running = checkNotNull(page("lantern/web#388", ownConflict("""{"asked":"2026-12-04T18:54:50Z","running":true,"stop":"conflict:lantern/web#388","files":["a.txt","b.txt","c.txt"]}""")))
        // one short line, the files and the time, and Stop; what it does is in its chat
        assertEquals(listOf(Offer("Stop", primary = false, action = Action("assistant.stop", id = "conflict:lantern/web#388"))), running.actions.dropLast(2))
        assertEquals(listOf("Resolving 3 files · 3 min"), running.actionNotes.filter { "Resolving" in it || "asked" in it })
        val slow = checkNotNull(page("lantern/web#388", ownConflict("""{"asked":"2026-12-04T18:40:50Z","running":true,"stop":"conflict:lantern/web#388"}""")))
        assertTrue(slow.actionNotes.toString(), "Taking longer than usual · 17 min" in slow.actionNotes)
        val stopped = checkNotNull(page("lantern/web#388", ownConflict("""{"asked":"2026-12-04T18:54:50Z","problem":"Stopped before the conflict was fixed."}""")))
        assertTrue(stopped.actionNotes.toString(), "Stopped before the conflict was fixed." in stopped.actionNotes)
        assertEquals(listOf("Try again"), stopped.actions.dropLast(2).map { it.label })
        val pushed = checkNotNull(page("lantern/web#388", ownConflict("""{"asked":"2026-12-04T18:54:50Z","pushed":"2026-12-04T18:56:50Z"}""")))
        assertTrue(pushed.actionNotes.toString(), "Pushed · waiting for GitHub to check again" in pushed.actionNotes)
        assertEquals(nothing, pushed.actions.dropLast(2))

        val ready = checkNotNull(page("lantern/web#388", ownConflict("""{"asked":"2026-12-04T18:54:50Z","ready":true,"files":["footer.txt"],"tests":"passed","diff":"+links"}""")))
        assertTrue(ready.actionNotes.toString(), "Fixed: 1 file resolved, the tests passed" in ready.actionNotes)
        val push = Confirm(
            "Push the fix?",
            listOf(
                "Autocomplete that knows where you live — lantern/web #388",
                "Fixed: 1 file resolved, the tests passed.",
                "• footer.txt",
                "It pushes the merge of main into mia/footer to mia/footer only on GitHub, under your name. Never forced, and never to main.",
            ),
            yes = "Push the fix",
        )
        assertEquals(listOf(Offer("Push the fix", confirm = push, action = Action("pr.pushFix", pr = "lantern/web#388"), done = "Pushed the fix to mia/footer")), ready.actions.dropLast(2))

        val refused = "The push was refused: Permission to lantern/web.git denied to mia-example"
        val again = checkNotNull(page("lantern/web#388", ownConflict("""{"asked":"2026-12-04T18:54:50Z","ready":true,"files":["footer.txt"],"tests":"failed","pushNote":"$refused"}""")))
        assertEquals("the refusal is one line", 1, again.actionNotes.count { it.contains("refused") })
        assertTrue(again.actionNotes.toString(), refused in again.actionNotes)
        assertEquals("The tests failed.", again.actions.dropLast(2).single().confirm?.warning)

        val failed = checkNotNull(page("lantern/web#388", ownConflict("""{"asked":"2026-12-04T18:54:50Z","problem":"The assistant did not finish the merge."}""")))
        assertTrue(failed.actionNotes.toString(), "The assistant did not finish the merge." in failed.actionNotes)
        assertEquals(listOf("Try again"), failed.actions.dropLast(2).map { it.label })
    }

    @Test
    fun `an open pull request has a quiet Close at the end of the row under its title, asked first`() {
        val p = checkNotNull(page("lantern/api#405"))
        val close = p.actions.last()
        assertEquals(listOf("Merge into main", "Test it", "Close"), p.actions.map { it.label })
        assertEquals(false, close.primary)
        assertEquals(Action("pr.close", pr = "lantern/api#405"), close.action)
        val asks = checkNotNull(close.confirm) { "Close does not ask first" }
        assertEquals("Close this pull request?", asks.title)
        assertEquals("Fix the one-cent bug accounting found — lantern/api #405", asks.lines[0])
        assertTrue(asks.lines[1], asks.lines[1].contains("can be reopened there") && asks.lines[1].contains("is kept"))
        assertEquals("Close it", asks.yes)
        assertEquals("Close asks why", CLOSE_WHY, asks.why)
        assertEquals("the bottom holds no pull request action", nothing, p.offers)

        val merged = checkNotNull(page("lantern/api#405", Fixture.changed { tree -> tree.at("pullRequests", 3) { it.with("state", "merged") } }))
        assertEquals(nothing, merged.actions)
        assertEquals(emptyList<String>(), merged.actionNotes)
    }

    @Test
    fun `an approved pull request is merged after one more yes`() {
        val p = checkNotNull(page("lantern/api#405"))
        assertEquals("Approved; ready to merge", p.turnText)
        val asks = Confirm(
            "Merge this pull request?",
            listOf("Fix the one-cent bug accounting found — lantern/api #405", "It merges agent/LAN-187-tax-rounding into main, under your name."),
            yes = "Merge into main",
        )
        assertEquals(listOf(Offer("Merge into main", confirm = asks, action = Action("pr.merge", pr = "lantern/api#405"), done = "Merged into main")), p.actions.dropLast(2))

        val waits = checkNotNull(page("lantern/docs#77"))
        assertEquals(nothing, waits.actions.dropLast(2))
        assertEquals(listOf("Not ready to merge: “Fix the one-cent bug accounting found” must merge first"), waits.actionNotes)
        assertEquals(
            "Approved; “Fix the one-cent bug accounting found” must merge first · “Fix the one-cent bug accounting found” must merge first",
            waits.turnText,
        )

        val elsewhere = checkNotNull(page("lantern/api#405", Fixture.changed { tree -> tree.at("pullRequests", 3) { it.with("base", "release").with("host", "GitLab") } }))
        assertEquals("It merges agent/LAN-187-tax-rounding into release on GitLab, under your name.", elsewhere.actions[0].confirm?.lines?.get(1))
        assertEquals("Careful: release is not the repository's default branch (main).", elsewhere.actions[0].confirm?.warning)
    }

    /** lantern/api#405 with the checks and test run [change] gives it. */
    private fun ownPull(change: (JsonObject) -> JsonObject) = Fixture.changed { tree -> tree.asOwn().having("pullRequests", "lantern/api#405", change) }

    @Test
    fun `failed checks are run again on the code host, and the checks line pulses quietly meanwhile`() {
        val failing = """{"state":"fail","again":true,"checks":[{"name":"unit tests","state":"fail"}]}"""
        val p = checkNotNull(page("lantern/api#405", ownPull { it.with("ci", json(failing)).with("host", "GitHub") }))
        val again = p.actions.single { it.label == "Run checks again" }
        assertEquals(Offer("Run checks again", primary = false, action = Action("pr.rerunChecks", pr = "lantern/api#405"), done = "Asked GitHub to run the checks again"), again)
        assertFalse(p.checksRunning)
        assertTrue(p.checksWrong)

        val passed = checkNotNull(page("lantern/api#405"))
        assertTrue("passed checks offer a run again", passed.actions.none { it.label == "Run checks again" })

        val asked = checkNotNull(page("lantern/api#405", ownPull { it.with("ci", json("""{"state":"fail","rerunning":true,"checks":[{"name":"unit tests","state":"fail"}]}""")) }))
        assertTrue(asked.actions.none { it.label == "Run checks again" })
        assertTrue(asked.checksRunning)
        assertEquals("asked to run again", asked.checksNote)
        assertFalse("checks asked to run again are not shown as wrong", asked.checksWrong)

        val local = checkNotNull(page("lantern/api@agent/LAN-204-saved-cards"))
        assertNull(local.testing)
        assertTrue(local.actions.none { it.label == "Run checks again" || it.label == "Test it" })
    }

    @Test
    fun `the assistant tests one's own pull request and its report stands with the checks`() {
        val p = checkNotNull(page("lantern/api#405"))
        assertEquals(Offer("Test it", action = Action("pr.test", pr = "lantern/api#405"), done = "The assistant is testing it", picks = true), p.testing?.offer)
        assertNull(p.testing?.report)

        val running = checkNotNull(page("lantern/api#405", ownPull { it.with("testing", json("true")) }))
        assertNull(running.testing?.offer)
        assertEquals("Testing…", running.testing?.running)
        assertTrue(running.actionNotes.toString(), "Testing…" in running.actionNotes)
        assertTrue(running.actions.none { it.action?.type == "pr.test" })

        val tested = """{"time":"2026-12-04T18:52:50Z","commit":"abc123def456","text":"All pass: make test and make lint."}"""
        val done = checkNotNull(page("lantern/api#405", ownPull { it.with("tested", json(tested)) }))
        assertEquals("Test it again", done.testing?.offer?.label)
        val report = checkNotNull(done.testing?.report)
        assertEquals("The assistant tested abc123def456 5 min ago", report.head)
        assertEquals("All pass: make test and make lint.", report.text)
        assertFalse(report.problem)

        val stopped = checkNotNull(page("lantern/api#405", ownPull { it.with("tested", json("""{"time":"2026-12-04T18:52:50Z","text":"The tests took longer than 30m0s and were stopped.","problem":true}""")) }))
        assertTrue(checkNotNull(stopped.testing?.report).problem)

        val merged = checkNotNull(page("lantern/api#405", ownPull { it.with("state", "merged") }))
        assertNull(merged.testing)
    }

    @Test
    fun `failing checks can be handed to the assistant`() {
        val why = "TestPaymentTwice: the summary was sent 2 times, want 1. A repeated payment event thanks the buyer again. And again."
        val p = checkNotNull(page("lantern/api#398"))
        assertTrue(p.wrong)
        assertEquals(Turn.of("problem"), p.turn)
        assertEquals("1 failing", p.checksNote)
        assertTrue(p.checksWrong)
        assertEquals(CheckRow("✕", "integration tests", "failed", failed = true, why = why), p.checks[0])
        assertEquals(
            Offer(
                "Ask the assistant to fix it", primary = false,
                action = Action("task.message", task = "LAN-176", text = "On lantern/api #398 the check “integration tests” fails: $why Find the cause and fix it."),
                done = "Sent to the assistant",
            ),
            p.askFix,
        )
    }

    @Test
    fun `while the assistant has it the page says what happens`() {
        val fixing = checkNotNull(page("lantern/search@agent/LAN-219-typos"))
        assertEquals(Plaque("The assistant is working on this", "Fixing your note in the tokenizer · 4 min"), fixing.plaque)
        assertFalse(fixing.bare)
        assertEquals(listOf("The assistant is still fixing one note."), fixing.bottomNotes)
        assertTrue("nothing is approved while a note is being fixed", fixing.approveDisabled)
        assertTrue(fixing.notes[0].answering)

        val waiting = checkNotNull(page(synonyms, changes = Changes.Loading))
        assertEquals(
            Plaque(
                "The assistant waits for your answer", "Count plurals as synonyms automatically (laptop, laptops)? Or I keep typing them by hand until I retire.",
                answer = true,
            ),
            waiting.plaque,
        )
        assertTrue("nothing is written yet: the plaque is the whole page", waiting.bare)

        val queued = checkNotNull(page(synonyms, Fixture.changed { it.with("questions", json("[]")) }, changes = Changes.Files(emptyList())))
        assertEquals(Plaque("The assistant has this in its queue", "Synonyms: carry on once you answer"), queued.plaque)

        val idle = checkNotNull(page(synonyms, Fixture.changed { it.with("questions", json("[]")).with("queue", json("[]")) }, changes = null))
        assertEquals(Plaque("The assistant has not finished this", "Last: Waiting for you to rule on plurals · 1 day ago"), idle.plaque)
    }

    @Test
    fun `what is not there`() {
        assertNull("a pull request that is not there has no page", page("lantern/web#999"))
        assertEquals("The changes could not be loaded.", page("lantern/web#388", changes = Changes.Failed)?.noCode)
        assertEquals("This pull request has no changes to show.", page("lantern/web#388", changes = Changes.Files(emptyList()))?.noCode)
        assertNull(checkNotNull(page("lantern/web#388", changes = Changes.Loading)).noCode)
        val fresh = checkNotNull(page("lantern/docs@agent/LAN-204-saved-cards"))
        assertEquals("Tap any line to comment on it. The assistant answers under the line.", fresh.hint)
        assertTrue(Fixture.files[0].lines[13].side == "new" && !Fixture.files[0].isTest)
    }

    @Test
    fun `the pull request opens on its code host`() {
        assertEquals(HostLink("Open on the code host", "https://code.example.test/lantern/web/pull/388"), page("lantern/web#388")?.hostLink)
        assertNull("a local branch has no address", page("lantern/api@agent/LAN-204-saved-cards")?.hostLink)
        assertEquals(HostLink("Open on GitHub", "https://github.com/a/b/pull/1"), HostLink.of("https://github.com/a/b/pull/1", "GitHub"))
        assertNull("only a secure address is opened", HostLink.of("http://code.example.test/x", "GitHub"))
    }

    @Test
    fun `someone is asked for a review of a published pull request`() {
        val ask = checkNotNull(page("lantern/web#388")?.askReview)
        assertEquals("Ask someone else", ask.button)
        assertEquals("Who should review it", ask.label)
        assertEquals("First names or logins", ask.placeholder)
        assertEquals("who reviewed in the repository before, but not who stays silent here", listOf("priya-raman"), ask.known.map { it.first })
        assertEquals("They are asked under your name. Nobody is guessed: a name the code host does not know is refused.", ask.note)
        assertEquals("priya-raman", ask.add(" ", "priya-raman"))
        assertEquals("tomas priya-raman", ask.add("tomas ", "priya-raman"))
        assertNull(ask.action("  "))
        assertEquals(Action("pr.addReviewers", pr = "lantern/web#388", text = "priya-raman"), ask.action(" priya-raman "))
        assertEquals(listOf("Ask for a review", "Reviewed here before:", "Ask them", "Asked for a review"), listOf(ReviewAsk.TITLE, ReviewAsk.KNOWN, ReviewAsk.YES, ReviewAsk.DONE))

        val own = checkNotNull(page("lantern/web#388", Fixture.own)?.askReview)
        assertEquals("Their logins on the code host", own.label)
        assertEquals("Logins, separated by spaces", own.placeholder)
        assertNull("not for a local branch", page("lantern/api@agent/LAN-204-saved-cards")?.askReview)
        assertNull("not for a merged one", page("lantern/web#371")?.askReview)
        val alone = Fixture.changed { it.having("pullRequests", "lantern/api#412") { p -> p.with("reviewers", json("[]")) } }
        assertEquals("nobody asked yet", "Ask for a review", page("lantern/api#412", alone)?.askReview?.button)
    }

    @Test
    fun `the tests of a task are on their own tab`() {
        val tests = checkNotNull(page("lantern/api@agent/LAN-204-saved-cards")?.tests)
        assertEquals("They start when the pull request is published.", tests.checksEmpty)
        assertEquals("The assistant's own tests passed", tests.own)
        assertEquals(listOf("Ran 42 payment tests; all passed, none were bribed", "Got a card declined in the sandbox, on purpose this time"), tests.ownNotes)
        assertNull(tests.ownEmpty)
        assertEquals(listOf("s1", "s2"), tests.scenarios.map { it.id })
        val passed = tests.scenarios[0]
        assertEquals("✓", passed.glyph)
        assertTrue(passed.passed)
        assertEquals(listOf("passed 4 hours ago", "Web shop (local)", "The main path of the task."), passed.meta)
        assertEquals(listOf("Opened the cart", "Chose the saved card", "Confirmed the order"), passed.lastSteps.map { it.text })
        val never = tests.scenarios[1]
        assertEquals(listOf("○", "not run yet"), listOf(never.glyph, never.meta[0]))
        assertFalse(never.passed || never.failed)

        val published = checkNotNull(page("lantern/web#388")?.tests)
        assertNull(published.checksEmpty)
        assertEquals(listOf("unit tests", "lint"), published.checks.map { it.name })
        assertEquals("No scenarios for this task yet.", published.scenariosEmpty)
        val none = checkNotNull(page("lantern/web#388", Fixture.changed { it.having("pullRequests", "lantern/web#388") { p -> p.with("ci", json("{\"state\":\"none\",\"checks\":[]}")) } })?.tests)
        assertEquals("No checks ran for this pull request.", none.checksEmpty)
        assertEquals(listOf("Checks on the code host", "The assistant's own tests", "Clicked through in the app"), listOf(TestsTab.CHECKS, TestsTab.OWN, TestsTab.CLICKED))
    }

    @Test
    fun `a close says why with a pick, the pull request that replaced it, or a few words`() {
        val why = CLOSE_WHY
        assertEquals("Why is it closed?", why.question)
        assertEquals(listOf("Replaced by another PR", "No longer needed", "Done another way", "Duplicate"), why.picks)
        assertEquals("The reason goes to the pull request as your comment.", why.note)
        assertEquals("no reason, no close", "", why.reason("", "", "   "))
        assertEquals("replaced by nothing is no reason", "", why.reason("Replaced by another PR", " ", ""))
        assertEquals("Replaced by #57", why.reason("Replaced by another PR", " 57 ", ""))
        assertEquals("Replaced by https://code.example.test/lantern/api/pull/57", why.reason("Replaced by another PR", "https://code.example.test/lantern/api/pull/57", ""))
        assertEquals("No longer needed", why.reason("No longer needed", "57", ""))
        assertEquals("Duplicate. of #6", why.reason("Duplicate", "", " of #6 "))
        assertEquals("the API changed", why.reason("", "", "the API changed"))
    }

    @Test
    fun `without a folder the code host's commits are listed newest first, each opening the commit`() {
        val history = json("""[{"hash":"4567def","title":"Tidy the card form","author":"example-login","time":"2026-12-04T12:57:46Z","link":"https://code.example.test/lantern/api/commit/4567def"},{"hash":"0123abc","title":"Save a card after paying","author":"Example Owner","time":"2026-12-03T13:57:46Z","link":"javascript:alert(1)"}]""")
        val s = Fixture.changed { tree -> tree.having("pullRequests", savedCards) { it.with("history", history).with("historyCount", json("42")) } }
        val p = checkNotNull(page(savedCards, s))
        assertEquals(
            listOf(
                CommitLine("4567def", "Tidy the card form", "example-login · " + Words.ago("2026-12-04T12:57:46Z", Fixture.now), link = "https://code.example.test/lantern/api/commit/4567def"),
                CommitLine("0123abc", "Save a card after paying", "Example Owner · " + Words.ago("2026-12-03T13:57:46Z", Fixture.now)),
            ),
            p.commits,
        )
        assertEquals("42 commits", p.commitsTitle)
        assertEquals("The latest 2 are shown.", p.commitsMore)
        assertEquals("", p.commitsNote)
    }

    @Test
    fun `the commits not pushed yet come first and are counted`() {
        val commits = json("""[{"hash":"c3c3c3c","title":"Keep the card's last four digits","time":"2026-12-04T12:57:46Z","unpushed":true},{"hash":"b2b2b2b","title":"Ask before saving a card","time":"2026-12-04T11:57:46Z","unpushed":true},{"hash":"a1a1a1a","title":"Save a card after paying","time":"2026-12-03T13:57:46Z"}]""")
        val s = Fixture.changed { tree -> tree.having("pullRequests", savedCards) { it.with("commits", commits).with("toPush", json("2")) } }
        val p = checkNotNull(page(savedCards, s))
        assertEquals(
            listOf(
                CommitLine("c3c3c3c", "Keep the card's last four digits", "not pushed · " + Words.ago("2026-12-04T12:57:46Z", Fixture.now), unpushed = true),
                CommitLine("b2b2b2b", "Ask before saving a card", "not pushed · " + Words.ago("2026-12-04T11:57:46Z", Fixture.now), unpushed = true),
                CommitLine("a1a1a1a", "Save a card after paying", Words.ago("2026-12-03T13:57:46Z", Fixture.now)),
            ),
            p.commits,
        )
        assertEquals("3 commits", p.commitsTitle)
        assertEquals("2 commits to push", p.commitsNote)
        assertTrue(p.bottomNotes.toString(), "2 commits to push" in p.bottomNotes)

        val plain = checkNotNull(page(savedCards))
        assertEquals("a branch whose commits were not read shows none", emptyList<CommitLine>(), plain.commits)
        assertEquals("", plain.commitsNote)
        assertFalse(plain.bottomNotes.any { "to push" in it })
    }
}
