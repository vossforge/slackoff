// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Files as folders, the one way the app lists files, as the web shows them
// (web/static/js/filetree.js): the changed files above a diff and every file
// of a pull request in the code sheet. Folders are closed until opened,
// folders come first and then files, each by name; a folder that only holds
// one folder is one row with it ("src/app/ui"); a folder says how many files
// are under it, and how many of them changed. A search keeps only the files
// that match, inside their folders, opened.

package com.vossforge.slackoff.model

/** A folder: [name] is what its row shows, [path] the whole way from the top. */
data class Folder(
    val name: String,
    val path: String,
    val folders: List<Folder> = emptyList(),
    val files: List<TreeFile> = emptyList(),
) {
    val count: Int = files.size + folders.sumOf { it.count }
    val changed: Int = files.count { it.changed } + folders.sumOf { it.changed }
    val added: Int = files.sumOf { it.added } + folders.sumOf { it.added }
    val removed: Int = files.sumOf { it.removed } + folders.sumOf { it.removed }
}

/** A file: [name] is its last part, [path] the name it goes by. */
data class TreeFile(val name: String, val path: String, val added: Int, val removed: Int, val changed: Boolean = false) {
    internal val low = path.lowercase()
}

/**
 * A row of the list: a folder that folds, or a file that opens. [depth] is how
 * far it is indented. A folder's [count] and [changed] count only what a
 * search kept; a file's [changed] is 1 when it is changed.
 */
data class TreeRow(
    val depth: Int,
    val label: String,
    val path: String,
    val folder: Boolean,
    val added: Int,
    val removed: Int,
    val count: Int = 1,
    val open: Boolean = true,
    val changed: Int = 0,
) {
    /** "12 files", and "· 2 changed" when some are and the list is not of changes alone. */
    fun counted(changesOnly: Boolean = false): String {
        val files = if (count == 1) "1 file" else "$count files"
        return if (changesOnly || changed == 0) files else "$files · $changed changed"
    }

    /** "src/app/ui/ · 3 files" for a folder of changes; a file is its name. */
    val title get() = if (folder) "$label/ · ${counted(true)}" else label
}

/** The changed files above a diff: the one folder over all of them, said once ([prefix], or null), and the rows under it. */
data class ChangedList(val prefix: String?, val rows: List<TreeRow>)

/** What a walk drew: the [rows], how many files [found] match, and how many of them the cap left out ([more]). */
data class TreeRows(val rows: List<TreeRow>, val found: Int, val more: Int) {
    /** "And 5 more: …", or nothing. */
    val moreWords get() = if (more > 0) "And $more more: type a part of the name to narrow the list." else null

    /** The first file drawn, for Enter in a search box. */
    val firstFile get() = rows.firstOrNull { !it.folder }?.path
}

object FileTree {
    /** At or under this many changed files the list above a diff stays flat: a tree would only add rows. */
    const val FLAT_UP_TO = 5

    fun asTree(files: List<DiffFile>) = files.size > FLAT_UP_TO && files.any { '/' in it.name }

    /** The key a folder's folding is kept under on the page, apart from the files'. */
    fun key(path: String) = "tree:$path"

    /** The words a search is made of: lower case, split at spaces. */
    fun words(text: String) = text.lowercase().split(Regex("\\s+")).filter { it.isNotEmpty() }

    /** The changed files of a diff under a top folder with no name, which is never a row of its own. */
    fun of(files: List<DiffFile>): Folder = build(files.map { TreeFile("", it.name, it.added, it.removed, true) })

    /** Every file of a project by name, those in [changed] marked. */
    fun ofNames(files: List<String>, changed: Set<String> = emptySet()): Folder =
        build(files.map { TreeFile("", it, 0, 0, it in changed) })

    private fun build(files: List<TreeFile>): Folder {
        class Node(val name: String, val path: String) {
            val folders = linkedMapOf<String, Node>()
            val files = mutableListOf<TreeFile>()
        }
        val top = Node("", "")
        for (f in files) {
            val parts = f.path.split('/').filter { it.isNotEmpty() }
            var at = top
            for (part in parts.dropLast(1)) {
                val path = if (at.path.isEmpty()) part else "${at.path}/$part"
                at = at.folders.getOrPut(part) { Node(part, path) }
            }
            at.files += f.copy(name = parts.lastOrNull() ?: f.path)
        }
        fun make(n: Node, name: String = n.name): Folder {
            var node = n
            var label = name
            // one folder in a folder and nothing else: one row
            while (node !== top && node.files.isEmpty() && node.folders.size == 1) {
                node = node.folders.values.first()
                label = "$label/${node.name}"
            }
            return Folder(
                label, node.path,
                node.folders.values.map { make(it) }.sortedBy { it.name.lowercase() },
                node.files.sortedBy { it.name.lowercase() },
            )
        }
        return make(top)
    }

    /**
     * The rows to draw, walking only into open folders, at most [most] of them.
     * Without [words] a folder is closed until [open] says true; with words only
     * the files whose whole path holds every word are kept, inside their
     * folders, and those are open until [open] says false.
     */
    fun walk(top: Folder, open: (String) -> Boolean? = { null }, words: List<String> = emptyList(), most: Int = Int.MAX_VALUE): TreeRows {
        val searching = words.isNotEmpty()
        fun fits(f: TreeFile) = words.all { f.low.contains(it) }
        val hits = HashMap<String, Pair<Int, Int>>()
        fun tally(d: Folder): Pair<Int, Int> {
            var n = 0
            var c = 0
            for (f in d.files) if (fits(f)) { n++; if (f.changed) c++ }
            for (s in d.folders) tally(s).let { n += it.first; c += it.second }
            return (n to c).also { hits[d.path] = it }
        }
        val found = if (searching) tally(top).first else top.count
        val out = mutableListOf<TreeRow>()
        var seen = 0
        fun go(d: Folder, depth: Int) {
            for (s in d.folders) {
                if (out.size >= most) return
                val (n, c) = if (searching) hits.getValue(s.path) else s.count to s.changed
                if (n == 0) continue
                val opened = open(s.path) ?: searching
                out += TreeRow(depth, s.name, s.path, true, s.added, s.removed, n, opened, c)
                if (opened) go(s, depth + 1) else seen += n
            }
            for (f in d.files) {
                if (out.size >= most) return
                if (searching && !fits(f)) continue
                out += TreeRow(depth, f.name, f.path, false, f.added, f.removed, changed = if (f.changed) 1 else 0)
                seen++
            }
        }
        go(top, 0)
        return TreeRows(out, found, maxOf(0, found - seen))
    }

    /** The one folder everything is under, when there is one: its name is said once above the tree, which starts inside it. */
    fun lone(top: Folder): Folder? = if (top.files.isEmpty() && top.folders.size == 1) top.folders[0] else null

    /** A long chain of folders, shortened in the middle: "commonMain/…/lantern/client". */
    fun shortName(name: String): String {
        val parts = name.split('/')
        return if (parts.size > 3) "${parts[0]}/…/${parts[parts.size - 2]}/${parts.last()}" else name
    }

    /** Open comments on a row: a file's own, a folder's all under it. [talk] counts them by file. */
    fun talkUnder(row: TreeRow, talk: Map<String, Int>): Int =
        if (!row.folder) talk[row.path] ?: 0 else talk.entries.sumOf { (file, n) -> if (file.startsWith(row.path + "/")) n else 0 }

    /** Comments counted by the file they are on. */
    fun talk(files: List<String>): Map<String, Int> = files.groupingBy { it }.eachCount()

    /**
     * The changed files above a diff: a few flat by their whole names, more as
     * the tree, from inside the one folder over all when there is one. [open]
     * says whether the owner opened a folder (under [key]); [top] is the tree
     * when it was built before.
     */
    fun changedList(files: List<DiffFile>, open: (String) -> Boolean? = { null }, top: Folder? = null): ChangedList {
        if (files.size < 2) return ChangedList(null, emptyList())
        if (!asTree(files)) return ChangedList(null, files.map { TreeRow(0, it.name, it.name, false, it.added, it.removed, changed = 1) })
        val all = top ?: of(files)
        val lone = lone(all)
        return ChangedList(lone?.path?.let { "$it/" }, walk(lone ?: all, { open(key(it)) }).rows)
    }

    fun rows(files: List<DiffFile>, open: (String) -> Boolean? = { null }, top: Folder? = null): List<TreeRow> = changedList(files, open, top).rows
}
