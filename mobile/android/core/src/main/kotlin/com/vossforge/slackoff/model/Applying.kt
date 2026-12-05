// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// One line above the input of the chat that changes the app, when the
// assistant changed the app's own code: the owner applies it there. After a
// press it says how it went. The words of the browser client.

package com.vossforge.slackoff.model

/**
 * The line and its button; the button sends what it [Press.does] to `api/apply`.
 */
data class ApplyLine(val text: String, val buttons: List<Press> = emptyList()) {
    /** A button: its word, and "apply" or "dismiss". */
    data class Press(val label: String, val does: String)

    companion object {
        private val FAILED = mapOf("build" to "it did not build", "vet" to "the checks failed", "tests" to "the tests failed")
        private val OK = Press("OK", "dismiss")

        /**
         * Whether a press of Apply still has its result to show: [pressed] is how many turns the chat had then.
         * It ends when the chat goes on, or when new code waits again.
         */
        fun kept(s: Snapshot, pressed: Int?, turns: Int): Int? =
            pressed?.takeIf { it == turns && s.app.apply?.state != "changed" && s.app.apply?.state != "rolledBack" }

        /** The line for where applying stands; null with the test data or when there is nothing to say. [pressed]: Apply was pressed here. */
        fun of(s: Snapshot, pressed: Boolean = false): ApplyLine? {
            if (!s.isOwn) return null
            val a = s.app.apply ?: return if (pressed) ApplyLine("Applied") else null
            return when (a.state) {
                "applying" -> ApplyLine("Applying…")
                "failed" -> ApplyLine("Not applied: " + (FAILED[a.step] ?: "it failed"), listOf(OK))
                "rolledBack" -> ApplyLine("The new code did not start · rolled back", listOf(OK))
                else -> ApplyLine("The app's code changed", listOf(Press("Apply", "apply")))
            }
        }
    }
}
