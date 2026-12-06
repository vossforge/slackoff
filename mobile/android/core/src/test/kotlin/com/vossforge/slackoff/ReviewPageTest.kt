// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A colleague's pull request to review says what the browser client says for
// the same data.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.Changes
import com.vossforge.slackoff.model.Offer
import com.vossforge.slackoff.model.ReviewPage
import com.vossforge.slackoff.model.ReviewPage.Again
import com.vossforge.slackoff.model.ReviewPage.Assistant
import com.vossforge.slackoff.model.ReviewPage.DraftBox
import com.vossforge.slackoff.model.ReviewPage.Verdict
import com.vossforge.slackoff.model.reviewPage
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Test

class ReviewPageTest {
    private val read = Changes.Files(Fixture.files)
    private val nothing = emptyList<Verdict>()

    /** The fixture with its one review request changed. */
    private fun request(own: Boolean = false, change: (JsonObject) -> JsonObject) =
        Fixture.changed { tree -> tree.at("reviewRequests", 0, change).let { if (own) it.asOwn() else it } }

    private fun page(change: (JsonObject) -> JsonObject, changes: Changes? = read, own: Boolean = false) =
        checkNotNull(reviewPage(request(own, change), "rr2", changes, Fixture.now))

    private val drafts = json(
        """[
            {"id": "d1", "file": "checkout/address-form.ts", "line": 14, "side": "new", "text": "Why 250?", "mine": true},
            {"id": "d2", "file": "", "line": 0, "side": "", "text": "A short test for the empty state would make this safer.", "mine": false},
            {"id": "d3", "file": "gone.ts", "line": 3, "side": "new", "text": "This file is not in the changes any more.", "mine": false}
        ]""",
    ) as JsonArray

    @Test
    fun `a new request offers the assistant's review and the two verdicts`() {
        val waiting = checkNotNull(reviewPage(Fixture.snapshot, "rr2", Changes.Loading, Fixture.now))
        assertEquals("lantern/web #392 · by Elif Kaya · main ← grid-skeletons", waiting.name)
        assertEquals("Skeleton loaders instead of the eternal spinner", waiting.title)
        assertEquals("Shows grey placeholders while products load, so the page at least looks fast.", waiting.explanation)
        assertEquals("the demo keeps to the short words", "", waiting.description)
        assertNull(waiting.verdict)
        assertNull(waiting.asks)
        assertEquals(Assistant.Fresh, waiting.assistant)
        assertEquals("review:rr2", waiting.scope)
        assertEquals("a comment can be written, and the assistant asked before it reviewed", ReviewPage.Writing(), waiting.writing)
        assertEquals("Add to my review", waiting.writing?.add)
        assertEquals("Ask the assistant", waiting.writing?.ask)
        assertEquals("nothing is sent before the changes were read", nothing, waiting.verdicts)
        assertNull(waiting.noCode)

        val page = checkNotNull(reviewPage(Fixture.snapshot, "rr2", read, Fixture.now))
        assertEquals(listOf("Request changes", "Approve"), page.verdicts.map { it.label })
        assertEquals(
            Verdict(
                "approve", "Approve", primary = true, title = "Approve this pull request?",
                line = "Your review of lantern/web #392 will be posted on the code host under your name.", includes = false, yes = "Approve",
            ),
            page.verdicts[1],
        )
        assertEquals("Request changes?", page.verdicts[0].title)
        assertEquals("there are no comments to include", "", page.verdicts[0].include)

        assertEquals("The changes could not be loaded.", reviewPage(Fixture.snapshot, "rr2", Changes.Failed, Fixture.now)?.noCode)
        assertEquals("Nothing to show yet.", reviewPage(Fixture.snapshot, "rr2", Changes.Files(emptyList()), Fixture.now)?.noCode)
        assertNull("a request that is not there has no page", reviewPage(Fixture.snapshot, "rr9", null, Fixture.now))
    }

    @Test
    fun `what the assistant drafted waits for the owner`() {
        val page = page({ it.with("status", "ready").with("drafts", drafts).with("summaryForAuthor", "Looks good. One small remark below.").with("host", "GitLab") })
        assertEquals("its remarks are laid out by line already", Assistant.Read(emptyList(), lay = false, again = true), page.assistant)
        assertEquals("Ask the assistant", page.writing?.ask)
        assertEquals(listOf(DraftBox("d1", "checkout/address-form.ts", 14, by = "Your comment", text = "Why 250?")), page.drafts)
        assertEquals("a comment on a line that is not in the changes stands with those on the whole", listOf("d2", "d3"), page.whole.map { it.id })
        assertEquals("Drafted by the assistant", page.whole[0].by)
        assertEquals(listOf("Post the 3 comments only", "Request changes", "Approve"), page.verdicts.map { it.label })
        assertEquals(
            "Your comments on lantern/web !392 will be posted on GitLab under your name. You neither approve nor request changes yet.",
            page.verdicts[0].line,
        )
        assertEquals("Post the comments", page.verdicts[0].yes)
        assertEquals("what the assistant would tell the author stands in the note, to be changed", "Looks good. One small remark below.", page.verdicts[1].note)
        assertEquals(List(3) { "Include the 3 comments on the code" }, page.verdicts.map { it.include })
        assertEquals("an approval goes without the comments unless the owner says so", listOf(true, true, false), page.verdicts.map { it.includes })
        assertNull(page.verdicts[2].done)

        val single = page({ it.with("status", "ready").with("drafts", JsonArray(drafts.take(1))) })
        assertEquals("Post the comment only", single.verdicts[0].label)
        assertEquals("Include the comment on the code", single.verdicts[0].include)
        assertEquals(
            "only the owner's comment is there: the assistant can still lay its remarks out",
            Assistant.Read(emptyList(), lay = true, again = true), single.assistant,
        )

        assertEquals("> a.ts, line 7: let x = 1\nWhy?", ReviewPage.question("a.ts", 7, "   let x = 1  ", "Why?"))
    }

    @Test
    fun `what went wrong with the assistant's review is said with the way out`() {
        assertEquals(Assistant.Reading, page({ it.with("status", "working") }, changes = null).assistant)
        val failed = page({ it.with("status", "error") }, changes = null)
        assertEquals(Assistant.Read(listOf(Again("The assistant did not finish its review.", "Try again")), lay = false, again = false), failed.assistant)
        val stale = page({ it.with("status", "ready").with("stale", json("true")) }, changes = null)
        val held = Again("New commits arrived since the assistant read this. Its comments for the earlier commit are held back.", "Review the new commits")
        assertEquals(Assistant.Read(listOf(held), lay = false, again = false), stale.assistant)
    }

    @Test
    fun `a given review asks nothing more`() {
        val page = page({ it.with("verdict", json("""{"kind":"approve","time":"2026-12-04T18:27:50Z"}""")).with("drafts", drafts) })
        assertEquals("You approved this pull request 30 min ago.", page.verdict)
        assertNull(page.writing)
        assertEquals(nothing, page.verdicts)
        assertFalse("what was not sent with the review can only be read", page.drafts[0].open)
        val changes = page({ it.with("verdict", json("""{"kind":"changes","time":"2026-12-04T18:27:50Z"}""")) }, changes = null)
        assertEquals("You asked for changes 30 min ago.", changes.verdict)
    }

    @Test
    fun `with one's own data the page says who asks and that the review was posted`() {
        val page = page({ it.with("tickets", json("""["LAN-240","LAN-241"]""")) }, own = true)
        assertEquals("lantern/web #392 · by Elif Kaya · main ← grid-skeletons · LAN-240, LAN-241", page.name)
        assertEquals(
            ReviewPage.Asks("Elif Kaya asks for your review", "asked 3 hours ago. Select a line to comment on it; nothing is posted until you send the review."),
            page.asks,
        )
        assertEquals("Replaces the spinner with skeleton cards. The spinner has been informed.", page.description)
        assertEquals(listOf<String?>("Your review is posted", "Your review is posted"), page.verdicts.map { it.done })
    }

    @Test
    fun `the assistant tests a pull request under review and reports on this page`() {
        val fresh = page({ it }, own = true)
        assertEquals(Offer("Test it", primary = false, action = Action("pr.test", pr = "rr2"), done = "The assistant is testing it", picks = true), fresh.testing?.offer)

        val running = page({ it.with("testing", json("true")) }, own = true)
        assertNull(running.testing?.offer)
        assertEquals("Testing…", running.testing?.running)

        val tested = page({ it.with("tested", json("""{"time":"2026-12-04T18:52:50Z","commit":"abc123def456","text":"`make lint` fails in grid.ts:12."}""")) }, own = true)
        assertEquals("Test it again", tested.testing?.offer?.label)
        assertEquals("The assistant tested abc123def456 5 min ago", tested.testing?.report?.head)
        assertEquals("`make lint` fails in grid.ts:12.", tested.testing?.report?.text)
    }
}
