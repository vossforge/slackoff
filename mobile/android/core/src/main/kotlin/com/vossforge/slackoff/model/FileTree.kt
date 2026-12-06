// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The changed files of a pull request as folders, as the web shows them: one
// row per folder with how many files changed under it and its +/−, and a
// folder that only holds one folder is one row with it ("src/app/ui").

package com.vossforge.slackoff.model

/** A folder: [name] is what its row shows, [path] the whole way from the top. */
data class Folder(
    val name: String,
    val path: String,
    val folders: List<Folder> = emptyList(),
    val files: List<TreeFile> = emptyList(),
) {
    val count: Int get() = files.size + folders.sumOf { it.count }
    val added: Int get() = files.sumOf { it.added } + folders.sumOf { it.added }
    val removed: Int get() = files.sumOf { it.removed } + folders.sumOf { it.removed }
}

/** A file: [name] is its last part, [path] the name its diff goes by. */
data class TreeFile(val name: String, val path: String, val added: Int, val removed: Int)

/** A row of the list: a folder that folds, or a file that goes to its diff. [depth] is how far it is indented. */
data class TreeRow(
    val depth: Int,
    val label: String,
    val path: String,
    val folder: Boolean,
    val added: Int,
    val removed: Int,
    val count: Int = 1,
    val open: Boolean = true,
) {
    /** "src/app/ui/ · 3 files" for a folder; a file is its name. */
    val title get() = if (folder) "$label/ · ${if (count == 1) "1 file" else "$count files"}" else label
}

object FileTree {
    /** At or under this many files the list stays flat: a tree would only add rows. */
    const val FLAT_UP_TO = 5

    fun asTree(files: List<DiffFile>) = files.size > FLAT_UP_TO && files.any { '/' in it.name }

    /** The key a folder's folding is kept under on the page, apart from the files'. */
    fun key(path: String) = "tree:$path"

    /** The files under a top folder with no name, which is never a row of its own. */
    fun of(files: List<DiffFile>): Folder {
        class Node(val name: String, val path: String) {
            val folders = linkedMapOf<String, Node>()
            val files = mutableListOf<TreeFile>()
        }
        val top = Node("", "")
        for (f in files) {
            val parts = f.name.split('/').filter { it.isNotEmpty() }
            var at = top
            for (part in parts.dropLast(1)) {
                val path = if (at.path.isEmpty()) part else "${at.path}/$part"
                at = at.folders.getOrPut(part) { Node(part, path) }
            }
            at.files += TreeFile(parts.lastOrNull() ?: f.name, f.name, f.added, f.removed)
        }
        fun build(n: Node, name: String = n.name): Folder {
            var node = n
            var label = name
            // one folder in a folder and nothing else: one row
            while (node !== top && node.files.isEmpty() && node.folders.size == 1) {
                node = node.folders.values.first()
                label = "$label/${node.name}"
            }
            return Folder(
                label, node.path,
                node.folders.values.map { build(it) }.sortedBy { it.name.lowercase() },
                node.files.sortedBy { it.name.lowercase() },
            )
        }
        return build(top)
    }

    /**
     * The rows to draw: a few files flat by their whole names, more as folders
     * first and then files, each folder's own rows left out while it is folded.
     * [open] says whether the owner folded a folder; one not touched is open.
     */
    fun rows(files: List<DiffFile>, open: (String) -> Boolean? = { null }): List<TreeRow> {
        if (files.size < 2) return emptyList()
        if (!asTree(files)) return files.map { TreeRow(0, it.name, it.name, false, it.added, it.removed) }
        val out = mutableListOf<TreeRow>()
        fun walk(d: Folder, depth: Int) {
            for (c in d.folders) {
                val unfolded = open(key(c.path)) ?: true
                out += TreeRow(depth, c.name, c.path, true, c.added, c.removed, c.count, unfolded)
                if (unfolded) walk(c, depth + 1)
            }
            for (f in d.files) out += TreeRow(depth, f.name, f.path, false, f.added, f.removed)
        }
        walk(of(files), 0)
        return out
    }
}
