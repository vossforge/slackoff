// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package com.vossforge.slackoff.model

/** A place the assistant works in now: the tab it is under, the page on that tab (null for the tab itself), and its name. */
data class WorkPlace(val tab: String, val to: Place?, val name: String)

object WorkPlaces {
    /** Where the line about the assistant leads: one place for each agent, in the order they started, each place once. */
    fun of(agents: List<Agent>): List<WorkPlace> {
        val out = mutableListOf<WorkPlace>()
        for (a in agents) {
            val p = a.place?.let(::place) ?: continue
            if (out.none { it.tab == p.tab && it.to == p.to }) out += p
        }
        return out
    }

    /** The page for a place the server names; null for one this app does not know. */
    fun place(p: AgentPlace): WorkPlace? {
        val name = p.name.ifEmpty { p.id }
        return when (p.kind) {
            "task" -> WorkPlace("home", Place.Chat(p.id), name)
            "changes" -> WorkPlace("pulls", Place.Changes(p.id), name)
            "review" -> WorkPlace("pulls", Place.Review(p.id), name)
            "prs" -> WorkPlace("pulls", null, name)
            "colleagues" -> WorkPlace("home", null, name)
            "errors" -> WorkPlace("home", Place.Errors, name)
            "projects" -> WorkPlace("projects", null, name)
            "project" -> WorkPlace("projects", Place.Project(p.id), name)
            "note" -> WorkPlace("projects", Place.Note(p.project, p.id), name)
            "assistant", "knowledge", "learned" -> WorkPlace("assistant", null, name)
            "app" -> WorkPlace("system", Place.AppChat, name)
            else -> null
        }
    }
}
