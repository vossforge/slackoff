// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A task's pull requests from every repository, as the browser client lists them.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.KeyLink
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.TaskPullList
import com.vossforge.slackoff.model.keyLink
import com.vossforge.slackoff.model.projectPage
import com.vossforge.slackoff.model.pullsPage
import com.vossforge.slackoff.model.taskPage
import com.vossforge.slackoff.model.taskPulls
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class TaskPullsTest {
    private val s = Fixture.snapshot

    @Test
    fun `pull requests in two repositories are listed by repository under one task`() {
        assertEquals(
            TaskPullList(
                "2 pull requests · 2 repos",
                groups = listOf(
                    TaskPullList.Group(
                        "lantern/api",
                        listOf(
                            TaskPullList.Row(
                                "Order confirmation, sent only once", listOf("#398", "open"), Place.Changes("lantern/api#398"), "https://code.example.test/lantern/api/pull/398",
                            ),
                        ),
                    ),
                    // read from a repository not worked on: there is no page for it in the app, only the code host
                    TaskPullList.Group(
                        "lantern/web",
                        listOf(TaskPullList.Row("Order confirmation page reads the sent flag", listOf("#379", "merged"), null, "https://code.example.test/lantern/web/pull/379")),
                    ),
                ),
            ),
            taskPulls(s, "LAN-176"),
        )
    }

    @Test
    fun `one repository is named on each row`() {
        val one = taskPulls(s, "LAN-198")!!
        assertEquals("1 pull request", one.count)
        assertEquals("", one.groups.single().repo)
        assertEquals(listOf("lantern/web #388", "open"), one.groups.single().rows.single().facts)
        assertNull("a task with no pull request lists none", taskPulls(s, "LAN-215"))
    }

    @Test
    fun `the mark comes only where the task and its pull requests disagree`() {
        assertEquals("All merged, the task is not done", taskPulls(s, "LAN-169")!!.off)
        assertEquals("", taskPulls(s, "LAN-176")!!.off)
    }

    @Test
    fun `the task page says the tracker state and the assignee, and lists its pull requests`() {
        val page = taskPage(s, "LAN-176", Fixture.now)!!
        assertEquals("Checkout rewrite, take 3 › LAN-176 · In review · Demo Owner", page.crumb)
        assertEquals("its key in the crumb opens the ticket in the tracker", "https://tracker.example.test/LAN-176", page.tracker)
        assertEquals("https://tracker.example.test/LAN-176", keyLink(s, "LAN-176")!!.tracker)
        assertEquals(taskPulls(s, "LAN-176"), page.pulls)
    }

    @Test
    fun `its card on the project page lists them too`() {
        val card = projectPage(s, "checkout", Fixture.now)!!.board.flatMap { it.cards }.first { it.key == "LAN-176" }
        assertEquals(taskPulls(s, "LAN-176"), card.pulls)
    }

    @Test
    fun `a key leads to its task and to the tracker`() {
        assertEquals(KeyLink("LAN-176", Place.Task("LAN-176"), "https://tracker.example.test/LAN-176"), keyLink(s, "LAN-176"))
        assertEquals("a key no task of the app has is only named", KeyLink("OPS-9"), keyLink(s, "OPS-9"))
        val failing = pullsPage(s, Fixture.now).groups[0].rows[0]
        assertEquals(listOf(KeyLink("LAN-176", Place.Task("LAN-176"), "https://tracker.example.test/LAN-176")), failing.keys)
    }

    @Test
    fun `a closed one says why on its task`() {
        val closed = Fixture.changed { tree ->
            tree.inside("derived") { d ->
                d.inside("tasks") { t ->
                    t.inside("LAN-198") {
                        it.with("pulls", json("""[{"id":"lantern/web#370","repo":"lantern/web","number":370,"title":"Old","state":"closed","reason":"No longer needed"}]"""))
                    }
                }
            }
        }
        assertEquals(listOf("lantern/web #370", "closed", "Closed: No longer needed"), taskPulls(closed, "LAN-198")!!.groups.single().rows.single().facts)
    }
}

