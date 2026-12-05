// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The chosen page of the bar stays chosen while the snapshot is read again.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.TeamSettings
import com.vossforge.slackoff.model.Tabs
import org.junit.Assert.assertEquals
import org.junit.Test

class TabsTest {
    private val teamOn = Fixture.snapshot.copy(settings = Fixture.snapshot.settings.copy(team = TeamSettings(on = true)))
    private val teamOff = Fixture.snapshot.copy(settings = Fixture.snapshot.settings.copy(team = TeamSettings(on = false)))

    @Test
    fun `a tab stays while its page is there`() {
        assertEquals("team", Tabs.kept("team", teamOn))
        assertEquals("system", Tabs.kept("system", teamOff))
        assertEquals("projects", Tabs.kept("projects", teamOff))
    }

    @Test
    fun `a page that is gone leads to Home`() {
        assertEquals("home", Tabs.kept("team", teamOff))
    }

    @Test
    fun `nothing is gone while the snapshot is not known`() {
        assertEquals("team", Tabs.kept("team", null))
        assertEquals("assistant", Tabs.kept("assistant", null))
        assertEquals("pulls", Tabs.kept("pulls", null))
    }
}
