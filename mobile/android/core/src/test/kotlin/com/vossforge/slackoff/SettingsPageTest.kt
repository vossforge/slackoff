// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The Settings page says what the browser client's settings page says for
// the same snapshot, and sends the same changes.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.model.AlertSource
import com.vossforge.slackoff.model.SettingsPage
import com.vossforge.slackoff.model.Snapshot
import com.vossforge.slackoff.model.StageRule
import com.vossforge.slackoff.model.settingsPage
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SettingsPageTest {
    private val page = settingsPage(Fixture.ownData)

    @Test
    fun `the test data shows the same settings, filled from its snapshot`() {
        val demo = settingsPage(Fixture.snapshot)
        assertNull(demo.empty)
        assertEquals("The test data reads nothing. These settings are for your own data. ", SettingsPage().empty)
        assertEquals("Open System.", SettingsPage.OPEN_SYSTEM)
        val t = checkNotNull(demo.tracker)
        assertEquals("none" to "No tracker", t.choices.first())
        assertTrue("a part with nothing in it says so", checkNotNull(demo.errors).empty != null || checkNotNull(demo.errors).sources.isNotEmpty())
        assertEquals(listOf("Overnight work", "Read the tracker at night", "Quiet hours"), demo.night.map { it.title })
    }

    @Test
    fun `the tracker, how often it is read and which state is which stage`() {
        assertNull(page.empty)
        assertEquals("Your tracker and your sources of errors are read through Claude Code's own connectors, and only read. A part whose connector is missing says what to add and how.", page.lead)
        val t = checkNotNull(page.tracker)
        assertEquals("Tasks and their states are read from it through Claude Code's connector, and only read.", t.text)
        assertEquals("jira", t.chosen)
        assertEquals(listOf("none" to "No tracker", "jira" to "Jira"), t.choices.take(2))
        assertEquals("other" to "Another tracker", t.choices.last())
        assertEquals("Jira", t.kind?.name)
        assertNull("which tracker is asked only for another tracker", t.about)
        assertEquals("jira", t.connectorPlaceholder)
        assertEquals("The connector's name as Claude Code lists it. Leave it empty and it is found by the tracker's name.", t.connectorText)
        assertEquals("0 stands for the usual", 15, t.every)
        assertEquals("Jira's connector was not found in Claude Code. Add it, then refresh.", t.warning)
        assertEquals("How to connect Jira in Claude Code", t.helpTitle)
        assertTrue(t.help.isNotEmpty())
        assertEquals(listOf("Every 2 minutes", "Every 5 minutes", "Every 15 minutes", "Every 30 minutes", "Every hour", "Only when I press refresh"), SettingsPage.EVERY.map { it.second })

        val stages = checkNotNull(t.stages)
        assertTrue(stages.own)
        assertEquals("Your own rules. A state that is not listed moves nothing; a resolved issue is always released.", stages.text)
        assertEquals(listOf(StageRule("In Progress", 1), StageRule("Ready for QA", 5)), stages.rules)
        assertEquals("1 · Assistant works", stages.stages[1].second)

        assertEquals(Action("settings.update", settings = Action.Change(tracker = "linear")), t.choose("linear"))
        assertEquals(Action("settings.update", settings = Action.Change(trackerEvery = -1)), t.saveEvery(-1))
        assertEquals(Action("settings.update", settings = Action.Change(trackerConnector = "atlassian")), t.saveConnector(" atlassian "))
        assertEquals(
            "a rule without a state is left out",
            Action("settings.update", settings = Action.Change(trackerStages = Action.StagesPatch("jira", listOf(StageRule("QA", 5))))),
            stages.save(listOf(StageRule(" QA ", 5), StageRule("  ", 1))),
        )
        assertEquals(Action("settings.update", settings = Action.Change(trackerStages = Action.StagesPatch("jira"))), stages.usual)
        assertEquals("the usual rules are asked for by leaving the rules out", """{"type":"settings.update","settings":{"trackerStages":{"kind":"jira"}}}""", stages.usual.json())

        val none = checkNotNull(settingsPage(Snapshot.of(Fixture.ownTree.inside("settings") { it.with("tracker", "") })).tracker)
        assertEquals("none", none.chosen)
        assertNull("no tracker, nothing more", none.kind)
        assertNull(none.stages)
    }

    @Test
    fun `the sources of errors`() {
        val e = checkNotNull(page.errors)
        assertEquals(listOf("sentry-lantern", "gcp-lantern-shop"), e.sources.map { it.id })
        assertEquals("Sentry: lantern", e.sources[0].name)
        assertNull(e.sources[0].filter)
        assertEquals("resource.type=\"k8s_container\"", e.sources[1].filter)
        assertNull(e.empty)
        assertFalse(e.addOpen)
        assertEquals(
            Action("settings.update", settings = Action.Change(alertSources = listOf(Fixture.ownData.settings.alertSources[1]))),
            e.sources[0].remove,
        )
        val add = checkNotNull(e.add)
        assertEquals("A chat channel", add.choices[0].second)
        val sent = add.action("sentry", " acme ", "", "ignored filter")
        val all = sent.settings?.alertSources.orEmpty()
        assertEquals(3, all.size)
        assertEquals("a new source has no id yet: the server gives it one", AlertSource("", "sentry", "acme", "", "", ""), all.last())
        assertEquals(
            """{"type":"settings.update","settings":{"alertSources":[{"id":"sentry-lantern","kind":"sentry","place":"lantern"},""" +
                """{"id":"gcp-lantern-shop","kind":"gcp","place":"lantern-shop","filter":"resource.type=\"k8s_container\""},{"kind":"sentry","place":"acme"}]}}""",
            sent.json(),
        )
    }

    @Test
    fun `at night`() {
        assertEquals(listOf("Overnight work", "Read the tracker at night", "Quiet hours"), page.night.map { it.title })
        assertEquals(listOf(true, false), page.night.take(2).map { it.on })
        assertEquals(Action("settings.update", settings = Action.Change(overnight = false)), page.night[0].press)
        assertEquals(Action("settings.update", settings = Action.Change(trackerSync = true)), page.night[1].press)
        assertEquals("22:30" to "07:30", page.night[2].from to page.night[2].to)
        assertEquals("""{"type":"settings.update","settings":{"quietFrom":"23:00"}}""", com.vossforge.slackoff.model.NightRow.quietFrom("23:00").json())
    }
}
