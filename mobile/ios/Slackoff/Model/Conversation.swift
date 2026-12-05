// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A conversation with the assistant as the server gives it at
// `api/conversation` (and, for a task, inside `api/task`), and the same
// conversation as the words a page shows.

import Foundation

struct Conversation: Decodable, Equatable, Sendable {
    var name = ""
    var state = "" // idle, working, done
    var turns: [Said] = []
    /// Work handed to background agents that has not reported yet; the conversation stays free meanwhile.
    var background: [Agent] = []

    struct Said: Decodable, Equatable, Sendable {
        var role = "" // owner, assistant, event
        var text = ""
        var time = ""
        var steps: [String] = []
        /// What an answer cost, where the agent says so.
        var tokens = 0
        /// What the owner sent with the message.
        var files: [Attached] = []

        private struct Step: Decodable {
            var text = ""

            init(from decoder: Decoder) throws {
                text = try decoder.container(keyedBy: Field.self).read("text", or: "")
            }
        }

        init(role: String, text: String, time: String) {
            (self.role, self.text, self.time) = (role, text, time)
        }

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            role = c.read("role", or: "")
            text = c.read("text", or: "")
            time = c.read("time", or: "")
            steps = c.read("steps", or: [Step]()).map(\.text)
            tokens = c.read("tokens", or: 0)
            files = c.read("files", or: [])
        }
    }

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        guard c.contains(Field("turns")) || c.contains(Field("state")) else { throw ServerError.notSlackoff }
        name = c.read("name", or: "")
        state = c.read("state", or: "")
        turns = c.read("turns", or: [])
        background = c.read("background", or: [])
    }

    var working: Bool { state == "working" }
    /// Something is still being done for it: the page asks again soon.
    var busy: Bool { working || !background.isEmpty }
}

/// A picture, a voice message or a video the owner sends with a message.
struct Attached: Decodable, Equatable, Identifiable, Sendable {
    var id = ""
    var kind = "" // picture, voice, video
    var name = ""
    var seconds = 0
    /// What is said in a recording.
    var text = ""
    /// How many pictures were taken out of a video for the assistant.
    var stills = 0

    init(id: String, kind: String, name: String = "", seconds: Int = 0, text: String = "", stills: Int = 0) {
        (self.id, self.kind, self.name, self.seconds, self.text, self.stills) = (id, kind, name, seconds, text, stills)
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        id = c.read("id", or: "")
        kind = c.read("kind", or: "")
        name = c.read("name", or: "")
        seconds = c.read("seconds", or: 0)
        text = c.read("text", or: "")
        stills = c.read("stills", or: 0)
    }
}

/// What `api/task` says about one task beyond the snapshot: the ticket as the tracker has it, and the conversation.
struct TaskExtras: Decodable, Equatable, Sendable {
    var conversation = Conversation()
    /// Nil for a task whose ticket could not be read.
    var ticket: Ticket?

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        guard c.contains(Field("conversation")) else { throw ServerError.notSlackoff }
        conversation = c.read("conversation", or: Conversation())
        ticket = c.read("ticket", or: nil)
    }
}

/// A ticket as its tracker has it.
struct Ticket: Decodable, Equatable, Sendable {
    var reporter = ""
    var created = ""
    var description = ""
    var comments: [Comment] = []
    /// What the assistant made of it in a few lines; nil when it made nothing.
    var short: Short?

    struct Comment: Decodable, Equatable, Sendable {
        var who = ""
        var time = ""
        var text = ""

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            who = c.read("who", or: "")
            time = c.read("time", or: "")
            text = c.read("text", or: "")
        }
    }

    struct Short: Decodable, Equatable, Sendable {
        var what = ""
        var needed: [String] = []

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: Field.self)
            what = c.read("what", or: "")
            needed = c.read("needed", or: [])
        }
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        reporter = c.read("reporter", or: "")
        created = c.read("created", or: "")
        description = c.read("description", or: "")
        comments = c.read("comments", or: [])
        short = c.read("short", or: nil)
    }
}

/// A task's ticket, as far as the phone has read it.
enum TicketRead: Equatable, Sendable {
    /// Asked for and answered; nil when the server has no ticket to give.
    case read(Ticket?)
    case failed
}

/// A message the owner sent that the server has not read back yet.
struct Pending: Equatable, Sendable {
    var scope: String
    var text: String
    var at: Date

    /// After this long a message that was never read back is not shown as on its way any more.
    static let keptFor: TimeInterval = 15 * 60

    /// The conversation has it: an owner's turn with the same words, said no earlier than a minute before it was sent.
    func seen(in conversation: Conversation?) -> Bool {
        conversation?.turns.contains { turn in
            turn.role == "owner" && turn.text == text && (Words.date(turn.time).map { $0 >= at.addingTimeInterval(-60) } ?? false)
        } ?? false
    }
}

/// One thing a conversation shows.
enum ChatLine: Equatable, Sendable {
    /// "Today", "Yesterday" or the date, whenever the day changes.
    case day(String)
    /// The owner's message; what was quoted from a page is set apart from the owner's own words.
    case mine(quote: String, text: String, note: String, files: [Attached] = [])
    /// Something that happened, said in one line.
    case event(String)
    /// The assistant's answer, with what it did to get there. In short answers `text` is the first paragraph
    /// and `rest` the others, under "The rest of the answer".
    case answer(took: String, steps: [String], text: String, rest: String = "", note: String)
}

/// A conversation as a page shows it.
struct ChatPage: Equatable, Sendable {
    var lines: [ChatLine] = []
    var background: [Running] = []
    /// The assistant is answering right now.
    var working = false
    /// Nothing was said yet and nothing is on its way.
    var empty: Bool { lines.isEmpty }
    /// The newest thing on the page, so that the page follows it.
    var count: Int { lines.count + background.count + (working ? 1 : 0) }

    struct Running: Equatable, Identifiable, Sendable {
        var id: String
        var about: String
        var text: String
    }

    init() {}

    /// The last turns of a conversation, with the owner's messages that are still on their way after them.
    /// The fold that holds what a short answer leaves out.
    static let restOfAnswer = "The rest of the answer"
    /// How the line began that said a chat was made shorter.
    static let grownLong = "This chat had grown long"

    /// `full` is false when the owner chose short answers: only the first paragraph is shown at once.
    init(_ c: Conversation?, pending: [Pending] = [], now: Date, zone: TimeZone = .current, last: Int = 30, full: Bool = true) {
        var shownDay = ""
        // that a chat was made shorter is no longer said in it; the line older chats kept is left out
        for turn in (c?.turns ?? []).filter({ !($0.role == "event" && $0.text.hasPrefix(Self.grownLong)) }).suffix(last) {
            let day = Words.dayName(turn.time, now: now, zone: zone)
            if !day.isEmpty, day != shownDay {
                shownDay = day
                lines.append(.day(day))
            }
            let clock = Words.clock(turn.time, zone: zone)
            switch turn.role {
            case "owner":
                let (quote, text) = Self.ownWords(turn.text)
                lines.append(.mine(quote: quote, text: text, note: clock, files: turn.files))
            case "event":
                lines.append(.event(turn.text + " · " + clock))
            default:
                let n = turn.steps.count
                let tokens = turn.tokens == 0 ? "" : " · " + (turn.tokens >= 1000 ? String(format: "%.1fk", Double(turn.tokens) / 1000) : String(turn.tokens)) + " tokens"
                let (first, rest) = full ? (turn.text, "") : Self.firstParagraph(turn.text)
                lines.append(.answer(took: n == 0 ? "" : n == 1 ? "Took 1 step" : "Took \(n) steps", steps: turn.steps, text: first, rest: rest, note: clock + tokens))
            }
        }
        for message in pending where !message.seen(in: c) && now.timeIntervalSince(message.at) <= Pending.keptFor {
            let (quote, text) = Self.ownWords(message.text)
            lines.append(.mine(quote: quote, text: text, note: "sending…"))
        }
        background = (c?.background ?? []).map { Running(id: $0.id, about: $0.about, text: $0.text) }
        working = c?.working ?? false
    }

    /// The first paragraph of an answer, and the rest.
    static func firstParagraph(_ text: String) -> (String, String) {
        guard let r = text.range(of: "\n\n") else { return (text, "") }
        return (String(text[..<r.lowerBound]), String(text[r.upperBound...]))
    }

    /// The lines that start with "> " at the top of a message are what the owner quoted; the rest are the owner's words.
    static func ownWords(_ text: String) -> (quote: String, text: String) {
        var lines = text.components(separatedBy: "\n"), quote: [String] = []
        while let first = lines.first, first.hasPrefix("> ") {
            quote.append(String(first.dropFirst(2)))
            lines.removeFirst()
        }
        return (quote.joined(separator: "\n"), lines.joined(separator: "\n").trimmingCharacters(in: .whitespacesAndNewlines))
    }
}
