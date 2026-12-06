// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What goes along with a request to the assistant: who answers and how hard
// it thinks, and a document asked for about a project or a task. The same
// words as in the browser client.

package com.vossforge.slackoff.model

/**
 * Who answers and how hard it thinks. It applies to one request and is not remembered.
 *
 * @property model empty for the usual one; [effort] likewise.
 */
data class Picker(val model: String = "", val effort: String = "") {
    /** "Model: Opus · effort: Automatic" */
    val label get() = "Model: ${name(model)} · effort: " + (efforts.firstOrNull { it.first == effort }?.second ?: "Automatic")

    /** What the button beside a starting button shows: the model's name, or "Auto". */
    val face get() = if (model.isEmpty()) "Auto" else name(model)

    /** Beside a starting button Auto is the accent's star alone, without its name. */
    val starOnly get() = model.isEmpty()

    /** What that half is called for those who listen: "Auto" (with a chosen effort), or [label]. */
    val joinedLabel get() = if (model.isEmpty()) "Auto" + (efforts.firstOrNull { it.first == effort && effort.isNotEmpty() }?.let { " · effort: ${it.second}" } ?: "") else label

    /** Something other than the usual was chosen. */
    val chosen get() = model.isNotEmpty() || effort.isNotEmpty()

    /** The action with the choice: both travel, empty for the usual one, as the browser sends them. */
    fun apply(action: Action) = action.copy(model = model, effort = effort)

    companion object {
        const val WHO = "Who answers"
        const val HOW = "How hard it thinks"
        const val EFFORT = "Effort"
        val models = listOf("" to "Automatic", "opus" to "Opus", "fable" to "Fable", "sonnet" to "Sonnet", "haiku" to "Haiku", "codex" to "Codex", "gemini" to "Gemini")
        val efforts = listOf("" to "Automatic", "low" to "Low", "medium" to "Medium", "high" to "High", "xhigh" to "Extra high", "max" to "Max")

        private fun name(model: String) = models.firstOrNull { it.first == model }?.second ?: models[0].second
    }
}

/**
 * Asks the assistant for a document about a project or one of its tasks. It lands in the project's notes; nothing is published.
 *
 * @property task the task it is about; empty for the project.
 */
data class DocumentAsk(val project: String, val task: String = "") {
    val title get() = if (task.isEmpty()) "A document about this project" else "A document about this task"

    /** The hint in the box for one kind; what is not "other" may stay empty. */
    fun placeholder(kind: String) = (hints[kind] ?: hints.getValue("summary")) + if (kind == "other") "" else " (optional)"

    /** Null while "Something else" has no words yet. */
    fun action(kind: String, text: String, picker: Picker = Picker()): Action? {
        val words = text.trim()
        if (kind == "other" && words.isEmpty()) return null
        return picker.apply(Action("document.write", scope = project, task = task, mode = kind, text = words))
    }

    companion object {
        const val BUTTON = "Write a document"
        const val KINDS = "Which document"
        const val WRITE = "Write it"
        const val CANCEL = "Cancel"
        const val NOTE = "Saved in this project's notes on this machine. Nothing is published."
        const val DONE = "The assistant is writing it. It appears in the project's notes"
        val kinds = listOf("summary" to "Summary", "design" to "Design note", "release" to "Release notes", "handover" to "Handover", "other" to "Something else")
        private val hints = mapOf(
            "summary" to "Who is it for, and how long?", "design" to "What should it explain or decide?", "release" to "Since when, and for whom?",
            "handover" to "Who takes it over?", "other" to "What should the document be about?",
        )
    }
}

/** A page of the app named by the browser's address of it ("#/task/LAN-204", "#/note/checkout/n1"); null for any other. */
fun placeOf(link: String): Place? {
    val parts = link.removePrefix("#/").split("/").map { java.net.URLDecoder.decode(it, "UTF-8") }
    if (!link.startsWith("#/")) return null
    return when {
        parts.size == 2 && parts[0] == "task" -> Place.Task(parts[1])
        parts.size == 3 && parts[0] == "task" && parts[2] == "chat" -> Place.Chat(parts[1])
        parts.size == 3 && parts[0] == "note" -> Place.Note(parts[1], parts[2])
        parts.size == 2 && parts[0] == "project" -> Place.Project(parts[1])
        parts.size == 2 && parts[0] == "changes" -> Place.Changes(parts[1])
        else -> null
    }
}
