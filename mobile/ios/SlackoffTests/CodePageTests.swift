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

    func testAllFilesTheChangedFirst() {
        var code = Code()
        code.files = ["README.md", "checkout/a.ts", "checkout/address-form.ts"]
        let page = CodePage(.allFiles, read: .read(code), diff: Fixture.files)
        XCTAssertEqual(page.filterPlaceholder, "Filter 3 files by name")
        XCTAssertEqual(page.files, [.init(name: "checkout/address-form.ts", changed: true), .init(name: "README.md", changed: false), .init(name: "checkout/a.ts", changed: false)])
        XCTAssertNil(page.noFile)
        XCTAssertEqual(CodePage(.allFiles, read: .read(code), filter: " CHECKOUT  a. ").files.map(\.name), ["checkout/a.ts"])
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
}
