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
import org.junit.Assert.assertTrue
import org.junit.Test

class TaskPullsTest {
    private val s = Fixture.snapshot

    @Test
    fun `pull requests in two repositories are one short line each, the repository first`() {
        assertEquals(
            TaskPullList(
                "2 pull requests",
                rows = listOf(
                    TaskPullList.Row(
                        "lantern/api", "#398", "open", "Order confirmation, sent only once",
                        to = Place.Changes("lantern/api#398"), out = "https://code.example.test/lantern/api/pull/398",
                    ),
                    // read from a repository not worked on: there is no page for it in the app, only the code host
                    TaskPullList.Row("lantern/web", "#379", "merged", "Order confirmation page reads the sent flag", out = "https://code.example.test/lantern/web/pull/379"),
                ),
            ),
            taskPulls(s, "LAN-176"),
        )
    }

    @Test
    fun `one repository is said once, over the lines`() {
        val one = taskPulls(s, "LAN-198")!!
        assertEquals("1 pull request in lantern/web", one.count)
        assertEquals(listOf("", "#388", "open"), one.rows.single().let { listOf(it.repo, it.name, it.state) })
        assertNull("a task with no pull request lists none", taskPulls(s, "LAN-215"))
    }

    @Test
    fun `the mark comes only where the task and its pull requests disagree`() {
        assertEquals("All merged, the task is not done", taskPulls(s, "LAN-169")!!.off)
        assertEquals("", taskPulls(s, "LAN-176")!!.off)
    }

    @Test
    fun `the task page lists over its Code section only the pull requests the Code section does not show`() {
        val page = taskPage(s, "LAN-176", Fixture.now)!!
        assertEquals("Checkout rewrite, take 3 › LAN-176 · In review · Demo Owner", page.crumb)
        assertEquals("its key in the crumb opens the ticket in the tracker", "https://tracker.example.test/LAN-176", page.tracker)
        assertEquals("https://tracker.example.test/LAN-176", keyLink(s, "LAN-176")!!.tracker)
        val more = page.pulls!!
        assertEquals("1 more pull request", more.count)
        assertEquals(listOf("#379"), more.rows.map { it.name })
        assertTrue("the one in Code", page.code!!.any { it.id == "lantern/api#398" })
        assertNull("all of them in Code: nothing over it", taskPage(s, "LAN-187", Fixture.now)!!.pulls)
    }

    @Test
    fun `a board card names only the pull requests that wait on the owner`() {
        val cards = projectPage(s, "checkout", Fixture.now)!!.board.flatMap { it.cards }.associateBy { it.key }
        assertEquals(listOf(TaskPullList.Row(name = "#398", state = "Checks are failing", to = Place.Changes("lantern/api#398"), wrong = true)), cards.getValue("LAN-176").pulls!!.rows)
        assertEquals(listOf("#405" to "ready to merge"), cards.getValue("LAN-187").pulls!!.rows.map { it.name to it.state })
        assertEquals("local branches in two repositories are named by repository", listOf("lantern/api", "lantern/docs"), cards.getValue("LAN-204").pulls!!.rows.map { it.repo })
        assertNull("a calm card says nothing of them", cards.getValue("LAN-228").pulls)
        assertEquals("", cards.getValue("LAN-176").pulls!!.count)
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
        assertEquals("Closed: No longer needed", taskPulls(closed, "LAN-198")!!.rows.single().state)
    }
}

