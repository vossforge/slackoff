// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A reviewer asked for changes: Home says what, short, and the pull
// request's page has all of it, as plain text. The review is made up.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.AskedComment
import com.vossforge.slackoff.model.AskedThread
import com.vossforge.slackoff.model.CardPiece
import com.vossforge.slackoff.model.HostLink
import com.vossforge.slackoff.model.changesPage
import com.vossforge.slackoff.model.homePage
import kotlinx.serialization.json.JsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ChangesAskedTest {
    private val id = "lantern/api#398"
    private val ago3h = Fixture.now.minusSeconds(3 * 3600).toString()
    private fun said(who: String, text: String) = """{"person":"$who","text":${JsonPrimitive(text)},"time":"$ago3h","link":"https://example.com/c/$who"}"""
    private val asked = json(
        """{"person":"sam-okoro","time":"$ago3h","summary":"Two things before it goes in.\nSee below.","link":"https://example.com/review/1","threads":[
          {"id":"t1","file":"src/cart.go","line":11,"code":"+\ttotal := 0\n+\tfor _, x := range items {","link":"https://example.com/t1","comments":[${said("sam-okoro", "Why start from zero here?")},${said("ada", "The old total\nwas wrong.")}]},
          {"id":"t2","file":"src/cart.go","comments":[${said("sam-okoro", "<b>Name</b> this better")}]},
          {"id":"t3","file":"README.md","line":2,"comments":[${said("sam-okoro", "A test, please")}]},
          {"id":"t4","file":"empty.go","comments":[]}]}""",
    )
    private val s = Fixture.changed { tree ->
        tree.having("pullRequests", id) { it.with("changesAsked", asked).with("state", "changes").with("task", "") }
            .inside("derived") { d -> d.inside("home") { it.with("pulls", json("""["$id"]""")) }.inside("prs") { it.inside(id) { v -> v.with("text", "sam-okoro asked for changes") } } }
    }

    @Test
    fun `Home quotes the review and the first two conversations`() {
        val card = homePage(s, Fixture.now).sections.flatMap { it.cards }.first { it.id == "pull:$id" }
        assertEquals("sam-okoro asked for changes", card.what)
        assertEquals(true, card.facts.contains("3 hours ago"))
        assertEquals(
            listOf(
                CardPiece.Quote("Two things before it goes in. See below."),
                CardPiece.Said("src/cart.go:11", "Why start from zero here?"),
                CardPiece.Said("src/cart.go", "<b>Name</b> this better"),
                CardPiece.Muted("1 more"),
            ),
            card.pieces.drop(1),
        )
    }

    @Test
    fun `the page has every conversation with its code and its way to the code host`() {
        val a = checkNotNull(checkNotNull(changesPage(s, id, null, now = Fixture.now)).asked)
        assertEquals("sam-okoro", a.person)
        assertEquals("3 hours ago", a.time)
        assertEquals("Two things before it goes in.\nSee below.", a.summary)
        assertEquals("https://example.com/review/1", a.link?.url)
        assertEquals(3, a.threads.size)
        assertEquals(
            AskedThread(
                "src/cart.go:11", "+\ttotal := 0\n+\tfor _, x := range items {",
                listOf(AskedComment("sam-okoro", "3 hours ago", "Why start from zero here?"), AskedComment("ada", "3 hours ago", "The old total\nwas wrong.")),
                HostLink(a.link!!.label, "https://example.com/t1"),
            ),
            a.threads[0],
        )
        assertNull("no way where the code host gave none", a.threads[1].link)
    }

    @Test
    fun `nothing is asked without a request for changes`() {
        assertNull(checkNotNull(changesPage(Fixture.snapshot, id, null, now = Fixture.now)).asked)
    }
}
