// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The changed files as folders, as web/testdata/filetree.mjs checks them on the web.

package com.vossforge.slackoff

import com.vossforge.slackoff.model.DiffFile
import com.vossforge.slackoff.model.FileTree
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class FileTreeTest {
    private val files = listOf(
        DiffFile("README.md", 2, 1),
        DiffFile("src/app/ui/Button.tsx", 10, 2),
        DiffFile("src/app/ui/Card.tsx", 5, 5),
        DiffFile("src/app/ui/icons/Close.svg", 1, 0),
        DiffFile("src/server/main.go", 3, 1),
        DiffFile("docs/guide/setup/install.md", 4, 0),
    )

    @Test
    fun foldersHoldTheirFilesWithCountsAndAChainIsOneRow() {
        val top = FileTree.of(files)
        assertEquals(6, top.count)
        assertEquals(25, top.added)
        assertEquals(9, top.removed)
        assertEquals(listOf("README.md"), top.files.map { it.name })
        assertEquals(listOf("docs/guide/setup", "src"), top.folders.map { it.name })
        val src = top.folders[1]
        assertEquals(4, src.count)
        assertEquals(19, src.added)
        assertEquals(8, src.removed)
        assertEquals(listOf("app/ui", "server"), src.folders.map { it.name })
        val ui = src.folders[0]
        assertEquals("src/app/ui", ui.path)
        assertEquals(listOf("Button.tsx", "Card.tsx"), ui.files.map { it.name })
        assertEquals(listOf("icons"), ui.folders.map { it.name })
        assertEquals("src/app/ui/icons/Close.svg", ui.folders[0].files[0].path)
    }

    @Test
    fun aChainStopsWhereAFolderHasAFileOfItsOwn() {
        val top = FileTree.of(listOf(DiffFile("a/b/c.txt"), DiffFile("a/b/d/e/f.txt"), DiffFile("x.txt")))
        assertEquals(listOf("a/b"), top.folders.map { it.name })
        assertEquals(listOf("d/e"), top.folders[0].folders.map { it.name })
    }

    @Test
    fun aFewFilesStayFlatAndOneNeedsNoList() {
        assertFalse(FileTree.asTree(files.take(5)))
        assertTrue(FileTree.asTree(files))
        assertFalse(FileTree.asTree((1..6).map { DiffFile("n$it.md") }))
        assertEquals(emptyList<Any>(), FileTree.rows(files.take(1)))
        val flat = FileTree.rows(files.take(3))
        assertEquals(listOf("README.md", "src/app/ui/Button.tsx", "src/app/ui/Card.tsx"), flat.map { it.label })
        assertTrue(flat.none { it.folder })
    }

    @Test
    fun rowsAreFoldersFirstAndAFoldedFolderHidesItsOwn() {
        val rows = FileTree.rows(files)
        assertEquals(
            listOf("docs/guide/setup/ · 1 file", "install.md", "src/ · 4 files", "app/ui/ · 3 files", "icons/ · 1 file", "Close.svg", "Button.tsx", "Card.tsx", "server/ · 1 file", "main.go", "README.md"),
            rows.map { it.title },
        )
        assertEquals(listOf(0, 1, 0, 1, 2, 3, 2, 2, 1, 2, 0), rows.map { it.depth })
        val folded = FileTree.rows(files) { if (it == FileTree.key("src")) false else null }
        assertEquals(listOf("docs/guide/setup/ · 1 file", "install.md", "src/ · 4 files", "README.md"), folded.map { it.title })
        assertFalse(folded[2].open)
        assertEquals("src/server/main.go", rows[9].path)
    }
}
