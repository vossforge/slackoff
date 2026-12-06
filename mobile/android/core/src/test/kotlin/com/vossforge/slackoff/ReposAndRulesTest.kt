// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Without the folder of repositories the phone says so where it matters,
// as the web does; the owner's own rules are shown, read only.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.MyRules
import com.vossforge.slackoff.model.ReposNote
import com.vossforge.slackoff.model.WayOn
import com.vossforge.slackoff.model.fixingConflict
import com.vossforge.slackoff.model.Snapshot
import com.vossforge.slackoff.model.systemPage
import com.vossforge.slackoff.model.taskPage
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import java.time.ZoneOffset

class ReposAndRulesTest {
    private fun missing(container: Boolean) = Fixture.changed { tree ->
        tree.asOwn().inside("setup") { it.with("reposMissing", json("true")).with("container", json("$container")) }
            .having("pullRequests", "lantern/web#388") { it.with("task", "").with("yours", json("true")).with("conflict", json("true")) }
    }

    @Test
    fun `without the folder tasks, conflict fixes and the study say so and how to connect it`() {
        val s = missing(container = true)
        val compose = "In compose.yaml, uncomment the line under “The folder with your repositories”, put your folder before the colon, then run docker compose up -d."
        assertEquals("No folder with your repositories is connected. Tasks won't work without it. $compose", taskPage(s, "LAN-215", Fixture.now, ZoneOffset.UTC)?.problem)
        val pr = s.pullRequests.first { it.id == "lantern/web#388" }
        assertEquals(listOf(WayOn.Note("No folder with your repositories is connected. Conflict fixes won't work without it. $compose")), s.fixingConflict(pr, Fixture.now))
        assertEquals(
            "No folder with your repositories is connected. Study my repositories won't work without it. $compose",
            systemPage(s, null, false, Fixture.now).learned?.missing,
        )
        assertEquals(
            "No folder with your repositories is connected. Tasks won't work without it. Name the folder on the web, or start the app with -repos and the folder.",
            ReposNote.of(missing(container = false), "Tasks"),
        )
    }

    @Test
    fun `with the folder nothing is said`() {
        val s = Fixture.ownData
        assertNull(taskPage(s, "LAN-215", Fixture.now, ZoneOffset.UTC)?.problem)
        assertNull(systemPage(s, null, false, Fixture.now).learned?.missing)
    }

    @Test
    fun `the owner's rules are read on the phone`() {
        val p = systemPage(Fixture.ownData, null, false, Fixture.now)
        assertEquals("Tests go next to the code.\nNever change the generated files.", p.myRules)
        assertEquals("2 lines · every agent gets them with each task, review and answer", MyRules.line(p.myRules))
        assertEquals("1 line · every agent gets them with each task, review and answer", MyRules.line("  One.\n\n"))
        assertEquals(MyRules.NONE, MyRules.line(systemPage(Fixture.snapshot, null, false, Fixture.now).myRules))
        assertEquals("", Snapshot.of(Fixture.tree).settings.myRules)
    }
}
