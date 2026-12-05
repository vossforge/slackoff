// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The changes of a pull request as the server gives them at `api/diff`:
// files, and in each the lines that were added, removed or stand around them.

package com.vossforge.slackoff.model

import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject

data class DiffFile(val name: String, val added: Int = 0, val removed: Int = 0, val lines: List<DiffLine> = emptyList()) {
    /** A test is folded until something is said about it: the change itself is read first. */
    val isTest get() = "_test." in name || ".test." in name || ".spec." in name || "/test/" in "/$name" || "/tests/" in "/$name"
}

/** `kind` is add, del, ctx, or cut for a place where lines were left out. */
data class DiffLine(val kind: String, val old: Int = 0, val new: Int = 0, val text: String = "") {
    /** The number a comment on this line is filed under, and on which [side] of the change. */
    val number get() = if (kind == "del") old else new
    val side get() = if (kind == "del") "old" else "new"
}

/** The changes of one pull request, as far as the phone has them. */
sealed interface Changes {
    data object Loading : Changes

    data object Failed : Changes

    data class Files(val files: List<DiffFile>) : Changes
}

/** The files of an answer from `api/diff`; null for an answer that names none. */
internal fun JsonObject.diffFiles(): List<DiffFile>? = (this["files"] as? JsonArray)?.let {
    list("files") { f ->
        DiffFile(f.text("name"), f.number("added"), f.number("removed"), f.list("lines") { DiffLine(it.text("kind"), it.number("old"), it.number("new"), it.text("text")) })
    }
}
