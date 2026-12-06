// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package com.vossforge.slackoff.model

/**
 * Tasks newest first, wherever they are listed: by when something last happened to each, the
 * `latest` the server works out (rules/latest.go); one with no time goes last, and tasks of one
 * time go by key. The browser client and the iOS app sort the same way.
 */
fun newestFirst(tasks: List<WorkTask>, s: Snapshot): List<WorkTask> {
    fun at(t: WorkTask) = Words.instant(s.derived.tasks[t.key]?.latest.orEmpty())
    return tasks.sortedWith(compareByDescending<WorkTask> { at(it) }.thenBy { it.key })
}
