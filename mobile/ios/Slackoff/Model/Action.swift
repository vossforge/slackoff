// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What the owner can do from a page: a button in words, and what pressing
// it means. Nothing is sent before the owner presses.

import Foundation

/// One thing the owner did, as the server takes it at `api/action`. Only what is set travels.
struct Action: Encodable, Equatable, Sendable {
    var type: String
    var id: String?
    var task: String?
    var answer: String?
    var days: Int?
    var text: String?
    var pr: String?
    var file: String?
    var line: Int?
    var side: String?
    var mode: String?
    /// The conversation a question belongs to, and the page it was asked from.
    var scope: String?
    var page: String?
    /// A comment of a review that is not posted yet.
    var draft: String?
    /// What a review says as a whole: approve, changes or comment.
    var verdict: String?
    var includeDrafts: Bool?
    /// What a reminder is about.
    var about: String?
    /// The settings that change; the others stay as they are.
    var settings: Change?
    /// The owner's mark on an error: on_it, checked, fine, or empty to take it off.
    var mark: String?
    /// Who answers and how hard it thinks; nil is the usual.
    var model: String?
    var effort: String?
    /// The files sent with a message, by the ids the server gave them.
    var attachments: [String]?
    /// The skill a question is asked with.
    var skill: String?
    /// A token for a code host: it travels once, in the body, and is not kept on the phone.
    var secret: String?
    /// Where a code host with an address of its own lives.
    var address: String?
    /// The size of a file, where only its name and size are told.
    var bytes: Int?

    struct Change: Encodable, Equatable, Sendable {
        var favourites: [String]?
        var theme: String?
        var trackerSync: Bool?
        var overnight: Bool?
        var cleanup: Bool?
        var answerStyle: String?
        var tracker: String?
        var errorsFrom: String?
        /// The tracker in the owner's words, when it is another one, and its connector's name.
        var trackerAbout: String?
        var trackerConnector: String?
        /// Minutes between readings of the tracker; -1 only on refresh.
        var trackerEvery: Int?
        /// The owner's own rules for one tracker; without rules, the usual ones are back.
        var trackerStages: StagesPatch?
        /// Every source of errors, as the list now stands.
        var alertSources: [AlertSource]?
        /// When the night's work runs, as "HH:MM".
        var quietFrom: String?
        var quietTo: String?
        /// The order of the tasks, as the owner put them.
        var taskOrder: [String]?
        /// The team lead's view: on or off, the logins it is narrowed to (none is everybody), and after how many days something is stuck.
        var teamOn: Bool?
        var teamPeople: [String]?
        var teamStuckDays: Int?
    }

    /// Which state is which stage, for one tracker.
    struct StagesPatch: Encodable, Equatable, Sendable {
        var kind: String
        var rules: [StageRule]?
    }
}

/// A page the app can open from another one.
enum Place: Hashable, Sendable {
    case task(String)
    /// The changes of a pull request; with a thread, the page opens at that comment.
    case changes(String, thread: String? = nil)
    /// A colleague's pull request the owner was asked to review.
    case review(String)
    /// The conversation with the assistant about one task.
    case chat(task: String)
    case project(String)
    /// Every project, starred or not.
    case allProjects
    /// Something written down about a project.
    case note(project: String, note: String)
    /// The errors of the week.
    case errors
    /// The conversation about changing the app itself.
    case appChat
    /// What the app reads with the owner's own data, and how often.
    case settings
    /// The code of a pull request beyond its changes: one file, every file, or where a name is used.
    case code(String, view: CodeView)
}

/// What pressing a button means.
enum Deed: Equatable, Sendable {
    /// Goes to the server at once.
    case send(Action)
    /// Opens a box for an answer in the owner's own words to this question.
    case ownAnswer(question: String)
    /// Puts a text where the owner can paste it from.
    case copy(String)
}

struct CardButton: Equatable, Identifiable, Sendable {
    var label: String
    /// The one the page expects: it is filled.
    var primary = false
    var does: Deed
    /// Asked before it is done, when it leaves the phone for good.
    var confirm: Confirm?
    /// Said when the server took it.
    var done: String?
    /// It starts the assistant: the choice of who does it is joined to the button, as one control.
    var picks = false
    var id: String { label }
}

extension CardButton {
    /// Something that can be done to a pull request as a whole, as a button on a card.
    init(_ offer: Offer) {
        self.init(label: offer.label, primary: offer.primary, does: .send(offer.action), confirm: offer.confirm, done: offer.done, picks: offer.picks)
    }
}

/// The way from a card into the thing it is about, named in words.
struct Lead: Equatable, Sendable {
    var label: String
    var to: Place
}
