// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The changes of one pull request say what the browser client says for the
// same snapshot.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.Changes
import com.vossforge.slackoff.model.CheckRow
import com.vossforge.slackoff.model.Confirm
import com.vossforge.slackoff.model.Editor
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
import com.vossforge.slackoff.model.changesPage
import com.vossforge.slackoff.model.taskPage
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
                ThreadLine("t1", "checkout/address-form.ts", "Priya Raman: Why wait 250 ms before suggesting? On fast internet it feels like the form is rethinking its life."),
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
                placeholder = "Your comment, or what to discuss about this line", discuss = "Discuss with the assistant",
                discussDone = "Sent. The assistant answers in the task's chat", comment = "Leave a comment", there = "the code host",
                task = "LAN-198", first = "Leave a comment",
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
        assertEquals("No reply drafted yet.", box.noDraft)
        assertEquals("Reply myself", box.replyLabel)
        assertTrue("the comment can go to the assistant of the task", box.canHand)
        assertFalse(box.canSkip)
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
                placeholder = "Your comment: the assistant answers here, under the line",
                hint = "The assistant answers your comment here; you can reply, resolve it or reopen it. Nothing is posted.",
                discuss = "Comment", comment = "Note for reviewers", commentDone = "Kept. It is posted when you publish this branch",
                onlyLocal = true, task = "LAN-204", first = "Comment",
            ),
            p.editor,
        )

        val asks = Confirm(
            "Approve and publish?",
            listOf(
                "These changes will be published under your name:",
                "• Pay without finding the wallet — lantern/api, code",
                "• Explain saved cards to future us — lantern/docs, docs",
                "Code merges first; documentation and reports follow it.",
                "With the test data nothing is really pushed.",
            ),
            yes = "Approve and publish",
        )
        assertEquals(listOf(Offer("Approve", confirm = asks, action = Action("task.approve", task = "LAN-204"))), p.offers)
        assertFalse(p.approveDisabled)
    }

    @Test
    fun `a note that is resolved or meant for colleagues`() {
        val s = Fixture.changed { tree -> tree.at("lineNotes", 1) { it.with("status", "resolved") }.at("lineNotes", 2) { it.with("status", "waiting") } }
        val p = checkNotNull(page(savedCards, s))
        assertEquals("1 resolved comment is hidden.", p.settled)
        assertEquals(listOf("n3"), p.notes.map { it.id })
        assertEquals("For reviewers · posted when you publish this · 1 day ago", p.notes[0].forReviewers)
        assertEquals(true, p.offers.firstOrNull()?.confirm?.lines?.contains("Your comment on the code is posted with them."))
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
        assertEquals("a note for colleagues is posted with the branch, which the app does not do with own data", "", p.editor.comment)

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

    @Test
    fun `an approved pull request is merged after one more yes`() {
        val p = checkNotNull(page("lantern/api#405"))
        assertEquals("Approved; ready to merge", p.turnText)
        val asks = Confirm(
            "Merge this pull request?",
            listOf("Fix the one-cent bug accounting found — lantern/api #405", "It merges agent/LAN-187-tax-rounding into main, under your name."),
            yes = "Merge into main",
        )
        assertEquals(listOf(Offer("Merge into main", confirm = asks, action = Action("pr.merge", pr = "lantern/api#405"), done = "Merged into main")), p.offers)

        val waits = checkNotNull(page("lantern/docs#77"))
        assertEquals(nothing, waits.offers)
        assertEquals(listOf("“Fix the one-cent bug accounting found” must merge first"), waits.bottomNotes)
        assertEquals(
            "Approved; “Fix the one-cent bug accounting found” must merge first · “Fix the one-cent bug accounting found” must merge first",
            waits.turnText,
        )

        val elsewhere = checkNotNull(page("lantern/api#405", Fixture.changed { tree -> tree.at("pullRequests", 3) { it.with("base", "release").with("host", "GitLab") } }))
        assertEquals("It merges agent/LAN-187-tax-rounding into release on GitLab, under your name.", elsewhere.offers[0].confirm?.lines?.get(1))
        assertEquals("Careful: release is not the repository's default branch (main).", elsewhere.offers[0].confirm?.warning)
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
}
