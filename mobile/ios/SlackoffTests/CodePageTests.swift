// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The code of a pull request beyond its changes: what api/code answers, and
// the words the browser client puts around it.

import XCTest
@testable import Slackoff

final class CodePageTests: XCTestCase {
    private func answer(_ json: String) throws -> Code {
        try JSONDecoder().decode(Code.self, from: Data(json.utf8))
    }

    func testTheAnswersOfApiCodeAreRead() throws {
        let whole = try answer(#"{"text":"a\nb\n","note":"As the pull request leaves it."}"#)
        XCTAssertEqual([whole.text, whole.note], ["a\nb\n", "As the pull request leaves it."])
        XCTAssertEqual(try answer(#"{"files":["src/a.ts","README.md"]}"#).files, ["src/a.ts", "README.md"])
        let found = try answer(#"{"found":[{"file":"src/a.ts","line":3,"text":"  total()"}],"more":true}"#)
        XCTAssertEqual(found.found, [Code.Line(file: "src/a.ts", line: 3, text: "  total()")])
        XCTAssertTrue(found.more)
        XCTAssertEqual(try answer("{}"), Code())
    }

    func testWhatIsReadIsNamedWhileItIsRead() {
        XCTAssertEqual(CodePage.title(.file("src/a.ts")), "src/a.ts")
        XCTAssertEqual(CodePage.title(.word("total")), "Where “total” is used")
        XCTAssertEqual(CodePage.title(.allFiles), "All files")
        XCTAssertEqual(CodePage(.allFiles, read: .reading).reading, "Reading the code…")
        XCTAssertEqual(CodePage(.allFiles, read: .failed("no such file")).problem, "No such file.")
        XCTAssertEqual(CodePage(.allFiles, read: .failed("")).problem, "The code could not be read.")
    }

    func testAllFilesByFolder() {
        var code = Code()
        code.files = ["README.md", "checkout/a.ts", "checkout/address-form.ts", "checkout/deep/c.ts"]
        let page = CodePage(.allFiles, read: .read(code), diff: Fixture.files)
        XCTAssertEqual(page.filterPlaceholder, "Filter 4 files by name")
        XCTAssertEqual(page.files.map(\.label), ["checkout", "README.md"])
        XCTAssertEqual(page.files[0].counted(), "3 files · 1 changed")
        XCTAssertNil(page.noFile)
        let found = CodePage(.allFiles, read: .read(code), filter: " CHECKOUT  a. ")
        XCTAssertEqual(found.files.map(\.label), ["checkout", "a.ts"])
        XCTAssertEqual(found.firstFile, "checkout/a.ts")
        let open = CodePage(.allFiles, read: .read(code), open: { $0 == "checkout" ? true : nil })
        XCTAssertEqual(open.files.map(\.label), ["checkout", "deep", "a.ts", "address-form.ts", "README.md"])
        XCTAssertEqual(CodePage(.allFiles, read: .read(code), filter: "zzz").noFile, "No file has this in its name.")
        code.files = (1...405).map { "f\($0)" }
        let many = CodePage(.allFiles, read: .read(code))
        XCTAssertEqual(many.files.count, 400)
        XCTAssertEqual(many.moreFiles, "And 5 more: type a part of the name to narrow the list.")
    }

    func testAWholeFileShowsItsChangedLinesInGreen() throws {
        let f = try XCTUnwrap(Fixture.files.first { $0.lines.contains { $0.kind == "add" } })
        XCTAssertTrue(f.hasWholeFile, "a file that is still there can be shown whole")
        let green = try XCTUnwrap(f.lines.first { $0.kind == "add" }).new
        var code = Code()
        code.text = (1...(green + 2)).map { "line \($0)" }.joined(separator: "\n") + "\n"
        let whole = CodePage(.file(f.name), read: .read(code), diff: Fixture.files)
        XCTAssertEqual(whole.title, f.name)
        XCTAssertEqual(whole.hint, "Green lines are changed by this pull request. Type a name above to see where it is used.")
        XCTAssertEqual(whole.lines.count, green + 2)
        XCTAssertTrue(whole.lines[green - 1].green)
        XCTAssertEqual(CodePage(.file("other.txt"), read: .read(code), diff: Fixture.files).hint, "Type a name above to see where it is used.")
        XCTAssertEqual([CodePage.allFiles, CodePage.wholeFile, CodePage.changedTag], ["All files", "Whole file", "changed"])
    }

    func testWhereANameIsUsedByFile() {
        var code = Code()
        code.found = [Code.Line(file: "a.ts", line: 3, text: "  total()"), Code.Line(file: "a.ts", line: 9, text: "total"), Code.Line(file: "checkout/address-form.ts", line: 1, text: "total")]
        let page = CodePage(.word("total"), read: .read(code), diff: Fixture.files)
        XCTAssertEqual(page.title, "Where “total” is used")
        XCTAssertEqual(page.summary, "3 lines in 2 files.")
        XCTAssertEqual(page.groups.map(\.file), ["a.ts", "checkout/address-form.ts"])
        XCTAssertEqual(page.groups[0].lines[0].text, "total()")
        XCTAssertTrue(page.groups[1].changed)
        var one = Code()
        one.found = [Code.Line(file: "a", line: 1, text: "x")]
        one.more = true
        XCTAssertEqual(CodePage(.word("x"), read: .read(one)).summary, "1 line in 1 file; there are more, only the first are shown.")
        XCTAssertEqual(CodePage(.word("x"), read: .read(Code())).nothingFound, "No file of the project has this name in it.")
    }

    // The changed files as folders, as web/testdata/filetree.mjs checks them on the web.
    private let changed = [
        DiffFile(name: "README.md", added: 2, removed: 1),
        DiffFile(name: "src/app/ui/Button.tsx", added: 10, removed: 2),
        DiffFile(name: "src/app/ui/Card.tsx", added: 5, removed: 5),
        DiffFile(name: "src/app/ui/icons/Close.svg", added: 1),
        DiffFile(name: "src/server/main.go", added: 3, removed: 1),
        DiffFile(name: "docs/guide/setup/install.md", added: 4),
    ]

    func testChangedFilesAreGroupedByFolderAndALoneChainIsOneRow() {
        let top = FileTree.of(changed)
        XCTAssertEqual([top.count, top.added, top.removed], [6, 25, 9])
        XCTAssertEqual(top.files.map(\.name), ["README.md"])
        XCTAssertEqual(top.folders.map(\.name), ["docs/guide/setup", "src"])
        let src = top.folders[1]
        XCTAssertEqual([src.count, src.added, src.removed], [4, 19, 8])
        XCTAssertEqual(src.folders.map(\.name), ["app/ui", "server"])
        let ui = src.folders[0]
        XCTAssertEqual(ui.path, "src/app/ui")
        XCTAssertEqual(ui.files.map(\.name), ["Button.tsx", "Card.tsx"])
        XCTAssertEqual(ui.folders.map(\.name), ["icons"])
        XCTAssertEqual(ui.folders[0].files[0].path, "src/app/ui/icons/Close.svg")

        let chain = FileTree.of([DiffFile(name: "a/b/c.txt"), DiffFile(name: "a/b/d/e/f.txt"), DiffFile(name: "x.txt")])
        XCTAssertEqual(chain.folders.map(\.name), ["a/b"])
        XCTAssertEqual(chain.folders[0].folders.map(\.name), ["d/e"])
    }

    func testAFewChangedFilesStayFlatAndFoldersAreClosedUntilOpened() {
        XCTAssertFalse(FileTree.asTree(Array(changed.prefix(5))))
        XCTAssertTrue(FileTree.asTree(changed))
        XCTAssertFalse(FileTree.asTree((1...6).map { DiffFile(name: "n\($0).md") }))
        XCTAssertEqual(FileTree.rows(Array(changed.prefix(1))), [])
        XCTAssertEqual(FileTree.rows(Array(changed.prefix(3))).map(\.label), ["README.md", "src/app/ui/Button.tsx", "src/app/ui/Card.tsx"])

        let closed = FileTree.rows(changed)
        XCTAssertEqual(closed.map(\.title), ["docs/guide/setup/ · 1 file", "src/ · 4 files", "README.md"])
        XCTAssertTrue(closed.filter(\.folder).allSatisfy { !$0.open })
        let opened = Set(["src", "src/app/ui", "src/app/ui/icons", "src/server", "docs/guide/setup"].map(FileTree.key))
        let rows = FileTree.rows(changed) { opened.contains($0) ? true : nil }
        XCTAssertEqual(rows.map(\.title), ["docs/guide/setup/ · 1 file", "install.md", "src/ · 4 files", "app/ui/ · 3 files", "icons/ · 1 file", "Close.svg", "Button.tsx", "Card.tsx", "server/ · 1 file", "main.go", "README.md"])
        XCTAssertEqual(rows.map(\.depth), [0, 1, 0, 1, 2, 3, 2, 2, 1, 2, 0])
        XCTAssertEqual(rows[9].path, "src/server/main.go")
    }

    private let project = ["go.mod", "cmd/tool/main.go", "lib/parse/lexer.go", "lib/parse/parser.go", "lib/parse/parser_test.go", "lib/print/print.go", "docs/intro.md"]

    func testAFolderCountsItsFilesAndTheChangedOnes() {
        let walked = FileTree.walk(FileTree.ofNames(project, changed: ["lib/parse/parser.go", "lib/print/print.go"]))
        XCTAssertEqual(walked.rows.map(\.label), ["cmd/tool", "docs", "lib", "go.mod"])
        XCTAssertEqual(walked.rows[2].counted(), "4 files · 2 changed")
        XCTAssertEqual(walked.rows[2].counted(changesOnly: true), "4 files")
        XCTAssertEqual([walked.found, walked.more], [7, 0])
        XCTAssertEqual(walked.firstFile, "go.mod")
    }

    func testASearchKeepsWhatMatchesInsideOpenedFolders() {
        let top = FileTree.ofNames(project, changed: ["lib/parse/parser.go"])
        let found = FileTree.walk(top, words: FileTree.words("  PARSER "))
        XCTAssertEqual(found.rows.map(\.label), ["lib", "parse", "parser.go", "parser_test.go"])
        XCTAssertEqual(found.rows[0].counted(), "2 files · 1 changed")
        XCTAssertEqual(found.firstFile, "lib/parse/parser.go")
        let closed = FileTree.walk(top, open: { $0 == "lib" ? false : nil }, words: FileTree.words("parser"))
        XCTAssertEqual(closed.rows.map(\.label), ["lib"])
        XCTAssertEqual(closed.rows[0].count, 2)
        XCTAssertTrue(FileTree.walk(top, words: ["zzz"]).rows.isEmpty)
    }

    func testALargeProjectDrawsOnlyWhatIsOpen() {
        let top = FileTree.ofNames((0..<50000).map { "pkg\($0 % 40)/sub\($0 % 7)/file\($0).go" })
        XCTAssertEqual(top.count, 50000)
        XCTAssertEqual(FileTree.walk(top).rows.count, 40)
        let search = FileTree.walk(top, words: ["file1"], most: 400)
        XCTAssertEqual(search.rows.count, 400)
        XCTAssertGreaterThan(search.more, 0)
    }

    func testOneFolderOverAllIsSaidOnceAndALongChainIsShortened() {
        let deep = ["a.kt", "b.kt", "api/c.kt", "model/d.kt", "model/e.kt", "ui/f.kt"].map { DiffFile(name: "client/shared/src/" + $0, added: 1) }
        let list = FileTree.changedList(deep)
        XCTAssertEqual(list.prefix, "client/shared/src/")
        XCTAssertEqual(list.rows.map(\.label), ["api", "model", "ui", "a.kt", "b.kt"])
        XCTAssertEqual(list.rows.map(\.depth), [0, 0, 0, 0, 0])
        XCTAssertNil(FileTree.changedList(changed).prefix)
        XCTAssertEqual(FileTree.shortName("src/app"), "src/app")
        XCTAssertEqual(FileTree.shortName("commonMain/kotlin/com/lantern/client"), "commonMain/…/lantern/client")
    }

    func testOpenCommentsAreCountedOnFilesAndTheFoldersOverThem() {
        let talk = FileTree.talk(["src/app/ui/Card.tsx", "src/app/ui/Card.tsx", "src/server/main.go", "src/serverx/z.go"])
        let opened = Set(["src", "src/app/ui"].map(FileTree.key))
        let rows = FileTree.rows(changed) { opened.contains($0) ? true : nil }
        let by = Dictionary(uniqueKeysWithValues: rows.map { ($0.path, FileTree.talkUnder($0, talk)) })
        XCTAssertEqual(by["src"], 4)
        XCTAssertEqual(by["src/app/ui"], 2)
        XCTAssertEqual(by["src/app/ui/Card.tsx"], 2)
        XCTAssertEqual(by["src/app/ui/Button.tsx"], 0)
        XCTAssertEqual(by["src/server"], 1)
    }
}
