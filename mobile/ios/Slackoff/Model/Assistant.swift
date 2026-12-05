// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What goes with a message to the assistant beyond its words: who answers and
// how hard it thinks, the pictures and recordings sent along, the skills, and
// the question asked from another page. In the browser client's words
// (parts.js picker, attach.js, skills.js, app.js askPanel).

import Foundation

/// The choice of who answers and how hard it thinks. Sent with one action and then forgotten.
struct Picker: Equatable, Sendable {
    var model = ""
    var effort = ""

    struct Choice: Equatable, Identifiable, Sendable {
        var value: String
        var name: String
        var id: String { value }
    }

    static let models = [Choice(value: "", name: "Automatic"), Choice(value: "opus", name: "Opus"), Choice(value: "fable", name: "Fable"),
                         Choice(value: "sonnet", name: "Sonnet"), Choice(value: "haiku", name: "Haiku"), Choice(value: "codex", name: "Codex"),
                         Choice(value: "gemini", name: "Gemini")]
    static let efforts = [Choice(value: "", name: "Automatic"), Choice(value: "low", name: "Low"), Choice(value: "medium", name: "Medium"),
                          Choice(value: "high", name: "High"), Choice(value: "xhigh", name: "Extra high"), Choice(value: "max", name: "Max")]
    static let modelTitle = "Who answers"
    static let effortTitle = "How hard it thinks"

    init(model: String = "", effort: String = "") { (self.model, self.effort) = (model, effort) }

    /// "Model: Opus · effort: High", the picker's title.
    var label: String {
        let name = Self.models.first { $0.value == model }?.name ?? "Automatic"
        return "Model: \(name) · effort: " + (Self.efforts.first { $0.value == effort }?.name ?? "Automatic")
    }

    /// The short word beside a button: "Auto" or the model's name.
    var short: String { model.isEmpty ? "Auto" : Self.models.first { $0.value == model }?.name ?? "Auto" }

    /// Something other than the automatic choice was made.
    var chosen: Bool { !model.isEmpty || !effort.isEmpty }

    /// The action with the choice on it; what is automatic is left out.
    func on(_ action: Action) -> Action {
        var a = action
        a.model = model.isEmpty ? nil : model
        a.effort = effort.isEmpty ? nil : effort
        return a
    }
}

/// A file being sent along with the next message: while the app prepares it, and when it is ready.
struct Attaching: Equatable, Identifiable, Sendable {
    /// The phone's own name for it, until the server gives one.
    var id: UUID = UUID()
    var kind: String
    var name = ""
    /// What the server made of it; nil while it is prepared.
    var file: Attached?

    var busy: Bool { file == nil }

    /// The largest file the app takes, a video.
    static let most = 500 << 20
    static let tooLarge = "This file is larger than 500 MB"
    static let stillPrepared = "A file is still being prepared; send when it is ready"
    static let notTaken = "The file was not taken"
    static let noConnection = "No connection to the server; the file was not sent"
    static let attach = "Attach a picture, a sound file, a video or a spreadsheet"
    static let record = "Record a voice message"
    static let stop = "Stop and attach"
    static let remove = "Do not send this"
    static let notPossible = "This is not possible here"

    /// The endings of the spreadsheets the assistant reads.
    static let tables = ["xlsx", "xlsm", "ods", "xls", "csv", "tsv"]

    /// What kind a file is by its name and type: table for a spreadsheet, else picture, voice or video.
    static func kind(of type: String, name: String = "") -> String {
        if isTable(name) { return "table" }
        return type.hasPrefix("image/") ? "picture" : type.hasPrefix("audio/") ? "voice" : "video"
    }

    /// "Plan.XLSX" is a spreadsheet, "plan.txt" is not.
    static func isTable(_ name: String) -> Bool {
        tables.contains((name as NSString).pathExtension.lowercased())
    }

    /// "1:05" for a length in seconds; empty for none.
    static func length(_ seconds: Int) -> String {
        seconds > 0 ? "\(seconds / 60):" + String(format: "%02d", seconds % 60) : ""
    }

    /// The words on its chip.
    struct Chip: Equatable, Sendable {
        /// "Sending the picture…" and the like while it is prepared.
        var busy = ""
        /// "Voice message", the video's name, or for a picture its name.
        var title = ""
        /// "0:42 · 3 pictures for the assistant"
        var detail = ""
        /// What was heard, in quotes; or why nothing was.
        var heard = ""
        var heardIsQuiet = false
    }

    /// `voiceReady`: the app turns sound into text here.
    func chip(voiceReady: Bool) -> Chip {
        guard let f = file else {
            return Chip(busy: kind == "picture" ? "Sending the picture…" : kind == "voice" ? "Turning the recording into text…"
                            : kind == "table" ? "Reading the spreadsheet…" : "Preparing the video…")
        }
        return Self.words(f, voiceReady: voiceReady)
    }

    /// The words about a file that was sent or is ready to be sent.
    static func words(_ f: Attached, voiceReady: Bool) -> Chip {
        var c = Chip()
        if f.kind == "picture" {
            c.title = f.name
            return c
        }
        if f.kind == "table" {
            c.title = f.name.isEmpty ? "Spreadsheet" : f.name
            return c
        }
        c.title = f.kind == "voice" ? "Voice message" : f.name.isEmpty ? "Video" : f.name
        c.detail = length(f.seconds) + (f.kind == "video" ? " · \(f.stills) \(f.stills == 1 ? "picture" : "pictures") for the assistant" : "")
        if !f.text.isEmpty {
            c.heard = "“" + f.text + "”"
        } else if f.kind == "video" {
            c.heard = voiceReady ? "No words were heard in it." : "Its sound is not turned into text on this machine yet."
            c.heardIsQuiet = true
        }
        return c
    }
}

/// One skill in the box "Skills" beside the assistant's chat.
struct SkillRow: Equatable, Identifiable, Sendable {
    var id: String
    var name: String
    var about: String
    /// work starts at once; text asks for words; file asks for a record.
    var needs: String
    /// The kinds of file it takes, and what the box for words asks for.
    var takes = ""
    var asks = ""

    static let title = "Skills"
    // the words of the box for text
    static let textNote = "The answer comes in the chat below. What you write here goes to the assistant's provider."
    static let ask = "Ask"
    static let writeFirst = "Write or paste the text first"
    // the words of the meeting record
    static let chooseRecord = "Choose the record"
    static let noFile = "No file chosen"
    static let pastePlaceholder = "…or paste the text of the record here"
    static let whoLabel = "Your name in the record"
    static let whoNote = " · so that it knows which tasks are yours; may stay empty"
    static let whoPlaceholder = "As the record names you"
    static let recordNote = "A text transcript, as most meeting tools export it (.vtt, .srt, .txt). Sound and video are not read. The record is kept on this machine with what you gave the assistant to know; remove it on the System page. What the assistant reads goes to its provider."
    static let readIt = "Read it"
    static let chooseOrPaste = "Choose the record or paste its text"

    /// The skills the phone can start: on work, on words, and the meeting record.
    static func of(_ s: Snapshot) -> [SkillRow] {
        s.setup.skills.filter { $0.needs == "work" || $0.needs == "text" || ($0.needs == "file" && $0.id == "meeting") }
            .map { SkillRow(id: $0.id, name: $0.name, about: $0.about, needs: $0.needs, takes: $0.takes, asks: $0.asks) }
    }

    /// What is asked: for work the skill's name, for words "NAME:\n\nTEXT"; nil when words are needed and none were given.
    func action(text: String = "") -> Action? {
        var said = name
        if needs == "text" {
            let words = text.trimmingCharacters(in: .whitespacesAndNewlines)
            if words.isEmpty { return nil }
            said = "\(name):\n\n\(words)"
        }
        var a = Action(type: "ask", text: said, scope: "general", page: "Assistant")
        a.skill = id
        return a
    }

    /// The question after a meeting record was given: it names the folder it is kept in.
    func record(name file: String, folder: String, me: String) -> Action {
        let who = me.trimmingCharacters(in: .whitespacesAndNewlines)
        var a = Action(type: "ask", text: "Read the meeting record “\(file)”. It is in the folder “\(folder)” of what I gave you to know."
                       + (who.isEmpty ? "" : " In the record I am “\(who)”."), scope: "general", page: "Assistant")
        a.skill = id
        return a
    }

    /// The name a pasted record is kept under: "meeting-2026-12-05.txt".
    static func pastedName(_ now: Date) -> String {
        let f = DateFormatter()
        f.calendar = Calendar(identifier: .gregorian)
        f.locale = Locale(identifier: "en_US_POSIX")
        f.timeZone = TimeZone(identifier: "UTC")
        f.dateFormat = "yyyy-MM-dd"
        return "meeting-\(f.string(from: now)).txt"
    }
}

/// The question asked from another page: a button "Ask" and a sheet with the general conversation.
struct AskPanel: Equatable, Sendable {
    /// The page's name sent along: only the name, never what is on the page.
    var pageName: String
    /// "Ask the assistant", or the choice of what to talk about.
    var title = "Ask the assistant"
    /// "general", and "app" when the app knows where its own code is.
    var scopes: [String] = ["general"]

    static let button = "Ask"
    static let buttonTitle = "Ask the assistant"
    static let choiceLabel = "What to talk about"
    static let last = 8
    static let pageNames = ["home": "Home", "pulls": "My pull requests", "projects": "Projects", "errors": "Errors", "team": "Team", "system": "System"]

    /// nil where the panel is not offered: on the Assistant's own page, a task, or without the assistant.
    init?(_ s: Snapshot, page: String) {
        guard let name = Self.pageNames[page], s.can("assistant") else { return nil }
        pageName = name
        if s.isOwn, s.can("app") {
            scopes = ["general", "app"]
            title = Self.choiceLabel
        }
    }

    /// The word of each choice.
    static func name(_ scope: String) -> String { scope == "app" ? "Change this app" : "Ask about work" }

    func placeholder(_ scope: String) -> String {
        scope == "app" ? "What should be different in this app?" : "Ask about your work or about this app"
    }

    func action(scope: String, text: String) -> Action {
        Action(type: "ask", text: text, scope: scopes.contains(scope) ? scope : "general", page: pageName)
    }
}
