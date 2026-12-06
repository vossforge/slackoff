// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What the snapshot says about the owner's own setup: the skills, the
// trackers and sources of errors the app can read, what the owner gave the
// assistant to know, what it learned, and the scenarios clicked through in
// the app. Read as tolerantly as the rest of the snapshot.

import Foundation

/// What the assistant does on request by rules of its own.
struct Skill: Decodable, Equatable, Sendable {
    var id = ""
    var name = ""
    var about = ""
    /// The kinds of file it takes, as a file chooser's list.
    var takes = ""
    /// What it works on: work (what the app shows), text (the owner's words) or file.
    var needs = ""
    /// What the box for the owner's words asks for.
    var asks = ""
    /// It drafts something; it sends nothing.
    var writes = false

    init(id: String = "", name: String = "", about: String = "", takes: String = "", needs: String = "", asks: String = "") {
        (self.id, self.name, self.about, self.takes, self.needs, self.asks) = (id, name, about, takes, needs, asks)
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        name = c.read("name", or: "")
        about = c.read("about", or: "")
        takes = c.read("takes", or: "")
        needs = c.read("needs", or: "")
        asks = c.read("asks", or: "")
        writes = c.read("writes", or: false)
    }
}

/// One step of how a connector is added: words, and the command to type when there is one.
struct HelpStep: Decodable, Equatable, Sendable {
    var text = ""
    var command = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        text = c.read("text", or: "")
        command = c.read("command", or: "")
    }
}

/// Which state of the tracker is which stage of a task.
struct StageRule: Codable, Equatable, Sendable {
    var state = ""
    var stage = 1

    init(state: String, stage: Int) {
        (self.state, self.stage) = (state, stage)
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        state = c.read("state", or: "")
        stage = c.read("stage", or: 1)
    }
}

/// A tracker tasks can be read from.
struct TrackerKind: Decodable, Equatable, Sendable {
    var id = ""
    var name = ""
    /// The usual rules of which state is which stage.
    var stages: [StageRule] = []
    var help: [HelpStep] = []

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        name = c.read("name", or: "")
        stages = c.read("stages", or: [])
        help = c.read("help", or: [])
    }
}

/// A kind of source of errors.
struct AlertKind: Decodable, Equatable, Sendable {
    var id = ""
    var name = ""
    /// What its place is called, and an example of one.
    var place = ""
    var placeHint = ""
    /// It takes a filter of its own.
    var filter = false
    var help: [HelpStep] = []

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        name = c.read("name", or: "")
        place = c.read("place", or: "")
        placeHint = c.read("placeHint", or: "")
        filter = c.read("filter", or: false)
        help = c.read("help", or: [])
    }
}

/// One place errors are read from. Sent back whole when the list changes; what is empty is left out.
struct AlertSource: Codable, Equatable, Sendable {
    var id = ""
    var kind = ""
    var place = ""
    var filter = ""
    var connector = ""
    var about = ""

    init(id: String = "", kind: String, place: String = "", filter: String = "", connector: String = "", about: String = "") {
        (self.id, self.kind, self.place, self.filter, self.connector, self.about) = (id, kind, place, filter, connector, about)
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        kind = c.read("kind", or: "")
        place = c.read("place", or: "")
        filter = c.read("filter", or: "")
        connector = c.read("connector", or: "")
        about = c.read("about", or: "")
    }

    func encode(to encoder: Encoder) throws {
        var c = encoder.container(keyedBy: Field.self)
        for (key, value) in [("id", id), ("kind", kind), ("place", place), ("filter", filter), ("connector", connector), ("about", about)] where !value.isEmpty {
            try c.encode(value, forKey: Field(key))
        }
    }
}

/// What the owner gave the assistant to know: archives of their own notes, kept on the server's machine.
struct Knowledge: Decodable, Equatable, Sendable {
    var archives: [Archive] = []
    var summary = ""
    var summaryAt = ""
    /// The files changed since the summary was written.
    var stale = false
    var reading = false
    /// The most one upload may hold, in bytes.
    var maxUpload = 0
    /// The test data: a file is not uploaded, only its name and size are told.
    var pretend = false
    var problem = ""
    /// A folder of notes on the server's machine, only ever read; nil when none is connected.
    var folder: Folder?
    /// The folder is being read again now.
    var syncing = false
    /// The folders the owner marked as main: read in full and looked in first.
    var main: [String] = []

    struct Archive: Decodable, Equatable, Sendable {
        var id = ""
        var name = ""
        var files = 0
        var bytes = 0
        var skipped = 0
        var added = ""
        /// The path of the folder this is a copy of; empty for an upload.
        var folder = ""

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            id = c.read("id", or: "")
            name = c.read("name", or: "")
            files = c.read("files", or: 0)
            bytes = c.read("bytes", or: 0)
            skipped = c.read("skipped", or: 0)
            added = c.read("added", or: "")
            folder = c.read("folder", or: "")
        }
    }

    struct Folder: Decodable, Equatable, Sendable {
        var path = ""
        var readAt = ""
        /// Minutes between readings.
        var every = 0
        var problem = ""

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            path = c.read("path", or: "")
            readAt = c.read("readAt", or: "")
            every = c.read("every", or: 0)
            problem = c.read("problem", or: "")
        }
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        archives = c.read("archives", or: [])
        summary = c.read("summary", or: "")
        summaryAt = c.read("summaryAt", or: "")
        stale = c.read("stale", or: false)
        reading = c.read("reading", or: false)
        maxUpload = c.read("maxUpload", or: 0)
        pretend = c.read("pretend", or: false)
        problem = c.read("problem", or: "")
        folder = c.read("folder", or: nil)
        syncing = c.read("syncing", or: false)
        main = c.read("main", or: [])
    }
}

/// What the assistant wrote down after studying the owner's repositories and reviews.
struct Learned: Decodable, Equatable, Sendable {
    var voice: Note?
    /// How the owner writes in the team chat; there once the chat was read.
    var chat: Note?
    var repos: [Note] = []
    /// What the study is doing now; empty when it is not running.
    var studying = ""

    struct Note: Decodable, Equatable, Sendable {
        var id = ""
        var name = ""
        var text = ""
        var at = ""
        /// The owner wrote it themselves.
        var edited = false
        var problem = ""
        var missing = ""

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            id = c.read("id", or: "")
            name = c.read("name", or: "")
            text = c.read("text", or: "")
            at = c.read("at", or: "")
            edited = c.read("edited", or: false)
            problem = c.read("problem", or: "")
            missing = c.read("missing", or: "")
        }
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        voice = c.read("voice", or: nil)
        chat = c.read("chat", or: nil)
        repos = c.read("repos", or: [])
        studying = c.read("studying", or: "")
    }

    /// The notes in the web's order: each repository, then how the owner writes, then how in the chat.
    var notes: [Note] { repos + [voice, chat].compactMap { $0 } }
}

/// A way through the app the assistant clicks, and how it went each time.
struct Scenario: Decodable, Equatable, Sendable {
    var id = ""
    var title = ""
    var target = ""
    var reason = ""
    var steps: [String] = []
    var expected: [String] = []
    var runs: [Run] = []

    struct Run: Decodable, Equatable, Sendable {
        var status = ""
        var started = ""
        var error = ""
        var steps: [Step] = []

        struct Step: Decodable, Equatable, Sendable {
            var text = ""
            var ok = false

            init(from decoder: Decoder) throws {
                let c = try decoder.container(keyedBy: Field.self)
                text = c.read("text", or: "")
                ok = c.read("ok", or: false)
            }
        }

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            status = c.read("status", or: "")
            started = c.read("started", or: "")
            error = c.read("error", or: "")
            steps = c.read("steps", or: [])
        }
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        title = c.read("title", or: "")
        target = c.read("target", or: "")
        reason = c.read("reason", or: "")
        steps = c.read("steps", or: [])
        expected = c.read("expected", or: [])
        runs = c.read("runs", or: [])
    }
}
