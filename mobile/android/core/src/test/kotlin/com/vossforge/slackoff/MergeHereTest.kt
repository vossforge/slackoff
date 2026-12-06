// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A pull request the server calls ready to merge has its Merge button wherever it is shown: a Home card,
// a row of My pull requests, a line of its task. One that cannot merge has none, and its line says why.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.Deed.Send
import com.vossforge.slackoff.model.pullsPage
import com.vossforge.slackoff.model.taskPulls
import kotlinx.serialization.json.JsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class MergeHereTest {
    /** lantern/api#412 and #398 need no review and the server says they can merge; #412 is held by no task. */
    private val ready = Fixture.changed { tree ->
        tree.having("pullRequests", "lantern/api#412") { it.with("task", "") }
            .inside("derived") { d ->
                d.inside("prs") { prs ->
                    prs.inside("lantern/api#412") { it.with("mergeable", JsonPrimitive(true)).with("text", "No review is needed; ready to merge") }
                        .inside("lantern/api#398") { it.with("mergeable", JsonPrimitive(true)) }
                }.inside("home") { it.with("pulls", json("""["lantern/api#412"]""")) }
            }
    }

    @Test
    fun `a ready pull request no task holds has the button on its Home card`() {
        val card = blocks(ready, Fixture.now).sections.flatMap { it.cards }.first { it.id == "pull:lantern/api#412" }
        val merge = card.buttons.single { it.label == "Merge into main" }
        assertEquals(Send(Action("pr.merge", pr = "lantern/api#412")), merge.does)
        assertNotNull("it asks first: a merge cannot be taken back from the phone", merge.confirm)
    }

    @Test
    fun `a ready pull request has it on its row, and one that cannot merge has none`() {
        val rows = pullsPage(ready, Fixture.now).groups.flatMap { it.rows }
        assertEquals("pr.merge", rows.single { it.id == "lantern/api#412" }.merge?.action?.type)
        assertNotNull("approved and mergeable", rows.single { it.id == "lantern/api#405" }.merge)
        assertNull("approved, and the server says it cannot merge", rows.single { it.id == "lantern/docs#77" }.merge)
        assertTrue("merged long ago", rows.none { it.id == "lantern/web#371" && it.merge != null })
    }

    @Test
    fun `a ready pull request has it on its task's line`() {
        val rows = taskPulls(ready, "LAN-176")!!.groups.flatMap { it.rows }
        assertEquals("pr.merge", rows.single { it.title == "Order confirmation, sent only once" }.merge?.action?.type)
        assertNull("only on the code host: the app cannot merge it", rows.single { it.title == "Order confirmation page reads the sent flag" }.merge)
        assertNull(taskPulls(Fixture.snapshot, "LAN-176")!!.groups.flatMap { it.rows }.firstNotNullOfOrNull { it.merge })
    }
}
