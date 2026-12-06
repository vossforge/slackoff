// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The line about the assistant leads where it works: one place straight, several as a short list.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Agent
import com.vossforge.slackoff.model.AgentPlace
import com.vossforge.slackoff.model.Place
import com.vossforge.slackoff.model.WorkPlace
import com.vossforge.slackoff.model.WorkPlaces
import com.vossforge.slackoff.model.homePage
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class WorkPlacesTest {
    @Test
    fun `each kind of place leads to its page`() {
        val cases = mapOf(
            AgentPlace("task", "T-1", name = "T-1") to WorkPlace("home", Place.Chat("T-1"), "T-1"),
            AgentPlace("changes", "acme/web#4", name = "acme/web#4") to WorkPlace("pulls", Place.Changes("acme/web#4"), "acme/web#4"),
            AgentPlace("review", "acme/web#5", name = "acme/web#5") to WorkPlace("pulls", Place.Review("acme/web#5"), "acme/web#5"),
            AgentPlace("prs", name = "My pull requests") to WorkPlace("pulls", null, "My pull requests"),
            AgentPlace("colleagues", name = "Colleagues ask") to WorkPlace("home", null, "Colleagues ask"),
            AgentPlace("errors", name = "Errors") to WorkPlace("home", Place.Errors, "Errors"),
            AgentPlace("projects", name = "Projects") to WorkPlace("projects", null, "Projects"),
            AgentPlace("project", "lantern", name = "Lantern") to WorkPlace("projects", Place.Project("lantern"), "Lantern"),
            AgentPlace("note", "doc-1", "lantern", "Release plan") to WorkPlace("projects", Place.Note("lantern", "doc-1"), "Release plan"),
            AgentPlace("knowledge", name = "What it knows") to WorkPlace("assistant", null, "What it knows"),
            AgentPlace("app", name = "Change this app") to WorkPlace("system", Place.AppChat, "Change this app"),
        )
        for ((place, want) in cases) assertEquals(place.kind, want, WorkPlaces.place(place))
        assertNull(WorkPlaces.place(AgentPlace("nonsense")))
    }

    @Test
    fun `each place once, in the order the work started, none without a place`() {
        val task = AgentPlace("task", "T-1", name = "T-1")
        val agents = listOf(
            Agent("task:T-1", "T-1", "Answering", "", place = task),
            Agent("task:T-1#bg2", "T-1", "Working", "", place = task),
            Agent("read:alerts", "", "Reading the alerts", "", place = AgentPlace("errors", name = "Errors")),
            Agent("old", "", "Something", ""),
        )
        assertEquals(listOf(WorkPlace("home", Place.Chat("T-1"), "T-1"), WorkPlace("home", Place.Errors, "Errors")), WorkPlaces.of(agents))
    }

    @Test
    fun `the demo's line leads to the two tasks it works on`() {
        val page = homePage(Fixture.snapshot, Fixture.now)
        assertEquals(listOf("LAN-211", "LAN-219"), page.places.map { it.name })
        assertEquals(Place.Chat("LAN-211"), page.places.first().to)
    }

    @Test
    fun `an idle assistant leads nowhere`() {
        val free = Fixture.changed { tree -> tree.inside("derived") { it.with("live", json("""{"state":"free","count":0}""")) } }
        assertEquals(emptyList<WorkPlace>(), homePage(free, Fixture.now).places)
    }

    @Test
    fun `the place comes from the server's snapshot`() {
        assertEquals(AgentPlace("task", "LAN-211", name = "LAN-211"), Fixture.snapshot.agents.first().place)
        val bare = Fixture.changed { tree -> tree.inside("assistant") { a -> a.with("agents", json("""[{"id":"x","text":"t","since":""}]""")) } }
        assertNull(bare.agents.first().place)
    }
}
