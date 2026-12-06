// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.ApplyLine
import com.vossforge.slackoff.model.ApplyLine.Press
import com.vossforge.slackoff.model.Attached
import com.vossforge.slackoff.model.CodeHost
import com.vossforge.slackoff.model.Deed
import com.vossforge.slackoff.model.Files
import com.vossforge.slackoff.model.Fix
import com.vossforge.slackoff.model.KnowledgePart
import com.vossforge.slackoff.model.Own
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.Snapshot
import com.vossforge.slackoff.model.SystemPage
import com.vossforge.slackoff.model.Works
import com.vossforge.slackoff.model.systemPage
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assert.assertNull
import org.junit.Test

class OwnTest {
    private fun applying(apply: String?) = Fixture.changed { tree ->
        tree.with("app", json("""{"name":"Slackoff","mode":"real"${if (apply == null) "" else ""","apply":$apply"""}}"""))
    }

    @Test
    fun `the chat that changes the app says where applying stands`() {
        assertNull("nothing waits", ApplyLine.of(applying(null)))
        assertEquals(ApplyLine("The app's code changed", listOf(Press("Apply", "apply"))), ApplyLine.of(applying("""{"state":"changed"}""")))
        assertEquals(ApplyLine("Applying…"), ApplyLine.of(applying("""{"state":"applying"}""")))
        val ok = listOf(Press("OK", "dismiss"))
        assertEquals(ApplyLine("Not applied: it did not build", ok), ApplyLine.of(applying("""{"state":"failed","step":"build"}""")))
        assertEquals(ApplyLine("Not applied: the checks failed", ok), ApplyLine.of(applying("""{"state":"failed","step":"vet"}""")))
        assertEquals(ApplyLine("Not applied: the tests failed", ok), ApplyLine.of(applying("""{"state":"failed","step":"tests"}""")))
        assertEquals(ApplyLine("Not applied: it failed", ok), ApplyLine.of(applying("""{"state":"failed"}""")))
        assertEquals(ApplyLine("The new code did not start · rolled back", ok), ApplyLine.of(applying("""{"state":"rolledBack"}""")))
        assertNull("not with the test data", ApplyLine.of(Fixture.changed { it.with("app", json("""{"name":"Slackoff","mode":"demo","apply":{"state":"changed"}}""")) }))
    }

    @Test
    fun `after a press the line says it was applied until the chat goes on`() {
        val gone = applying(null)
        assertEquals(ApplyLine("Applied"), ApplyLine.of(gone, pressed = true))
        assertEquals(3, ApplyLine.kept(gone, 3, 3))
        assertNull("the chat went on", ApplyLine.kept(gone, 3, 4))
        assertNull("never pressed", ApplyLine.kept(gone, null, 3))
        assertEquals(3, ApplyLine.kept(applying("""{"state":"applying"}"""), 3, 3))
        assertNull("new code waits again", ApplyLine.kept(applying("""{"state":"changed"}"""), 3, 3))
        assertNull("rolled back", ApplyLine.kept(applying("""{"state":"rolledBack"}"""), 3, 3))
    }

    @Test
    fun `what works lists the steps first and folds what is not set up`() {
        val s = Fixture.changed { tree ->
            tree.asOwn().with(
                "capabilities",
                json(
                    """[
                    {"id":"tasks","state":"ready","name":"Tasks"},
                    {"id":"errors","state":"later","name":"Errors"},
                    {"id":"chat","state":"optional","name":"Chat","link":"#/settings/connections?at=connectors"},
                    {"id":"repos","state":"optional","name":"Copies","act":"repos.get"},
                    {"id":"agent","state":"needs","name":"Agent","waits":"agent"},
                    {"id":"pulls","state":"needs","name":"Pull requests","link":"#/settings/connections?at=hosts"},
                    {"id":"code","state":"needs","name":"Code","act":"repos.get"}
                    ]""",
                ),
            )
        }
        val works = Own.works(s)
        assertEquals(listOf("pulls", "code", "agent", "tasks", "repos"), works.rows.map { it.id })
        assertEquals("what comes later is folded with what is not set up", listOf("errors", "chat"), works.unset.map { it.id })
        assertEquals("Not set up · 2", works.unsetLine)
        assertEquals("only what needs the owner is open", listOf("pulls", "code", "agent"), works.todo.map { it.id })
        assertEquals(listOf("repos"), works.offered.map { it.id })
        assertEquals("Works · 1", works.workingLine)
        assertFalse(works.allWork)

        val pulls = works.rows[0]
        assertEquals("●" to "Your step", pulls.mark to pulls.word)
        assertEquals("Fix" to Fix(part = CodeHost.TITLE), pulls.fix)
        assertEquals("Set up" to Fix(part = Own.CONNECTORS), works.unset[1].fix)
        assertNull("what works has nothing to fix", works.rows[3].fix)

        val again = checkNotNull(works.rows[1].button)
        assertEquals("Try again", again.label)
        assertEquals("Getting a copy…", again.done)
        assertEquals(Action("repos.get"), (again.does as Deed.Send).action)
        assertNull(works.rows[1].fix)
        assertEquals("Try again", works.rows[4].button?.label)
        assertEquals("waits", works.rows[2].look)
    }

    @Test
    fun `when everything works it is one line, and so are the agent's connectors`() {
        val fine = Fixture.changed { tree ->
            tree.asOwn().with("capabilities", json("""[{"id":"tasks","state":"ready","name":"Tasks"},{"id":"chat","state":"optional","name":"Chat"}]"""))
        }
        assertTrue(Own.works(fine).allWork)
        assertEquals("Everything works ✓", Works.ALL_WORK)

        fun plugs(p: String) = checkNotNull(Snapshot.of(Fixture.ownTree.inside("setup") { it.with("plugs", json(p)) }).setup.plugs).let(SystemPage.PlugsPart::of)
        val all = plugs("""{"engine":"claude-code","signed":"claude.ai","list":[{"name":"claude.ai Slack","state":"connected"},{"name":"Linear","state":"connected"}]}""")
        assertTrue(all.fine)
        assertEquals("2 connected ✓", all.line)
        assertEquals(listOf("Slack", "Linear"), all.working.map { it.name })
        val one = plugs("""{"engine":"claude-code","signed":"claude.ai","list":[{"name":"Slack","state":"connected"},{"name":"Linear","state":"sign-in"}]}""")
        assertFalse(one.fine)
        assertEquals("only the one that does not work is open", listOf(SystemPage.PlugsPart.PlugRow("Linear", "Needs a sign-in")), one.broken)
        val out = plugs("""{"engine":"claude-code","signed":"none","list":[{"name":"Slack","state":"connected"}]}""")
        assertFalse(out.fine)
        assertEquals("Not signed in", out.note)
        assertNull("nothing said before the agent was asked", Snapshot.of(Fixture.ownTree).setup.plugs)
    }

    @Test
    fun `the browser's settings lead to their place on the phone`() {
        assertEquals(Fix(part = Own.AGENT), Own.fix("#/settings/connections?at=agents"))
        assertEquals(Fix(Place.Settings), Own.fix("#/settings/connections?at=tracker"))
        assertEquals(Fix(Place.Settings), Own.fix("#/settings/behaviour"))
        assertEquals(Fix(part = KnowledgePart.FOLD), Own.fix("#/assistant?at=knowledge"))
        assertEquals(Fix(part = Own.WORKS), Own.fix("#/settings/connections"))
    }

    @Test
    fun `a spreadsheet is a table`() {
        assertEquals("table", Files.kind("application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "plan.xlsx"))
        assertEquals("table", Files.kind("text/csv", "LIST.CSV"))
        assertEquals("picture", Files.kind("image/png", "shot.png"))
        assertEquals("Reading the spreadsheet…", Files.busy("table"))
        assertEquals("Spreadsheet", Files.name(Attached("a1", "table")))
        assertEquals("plan.xlsx", Files.name(Attached("a1", "table", "plan.xlsx")))
    }

    @Test
    fun `knowledge without files says so in its one line`() {
        val s = Fixture.changed { it.asOwn().with("knowledge", json("""{"archives":[]}""")) }
        assertEquals("Knowledge · no files yet", systemPage(s, null, false, Fixture.now).knowledge?.line)
    }
}
