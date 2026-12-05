// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The page of the bar at the bottom that stays chosen. A page that is gone
// leads back to Home; one that is only not known yet stays.

package com.vossforge.slackoff.model

object Tabs {
    const val HOME = "home"

    /**
     * The tab still shown for [tab]: Home when its page is gone from the bar.
     * Without a snapshot (while it is read again) nothing is known to be gone, so the tab stays.
     */
    fun kept(tab: String, snapshot: Snapshot?): String {
        val s = snapshot ?: return tab
        val gone = when (tab) {
            "assistant" -> !s.can("assistant")
            "pulls" -> !s.can("pulls")
            "team" -> !s.settings.team.on
            else -> false
        }
        return if (gone) HOME else tab
    }
}
