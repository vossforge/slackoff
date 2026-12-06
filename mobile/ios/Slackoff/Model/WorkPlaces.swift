// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

import Foundation

/// Where a piece of the assistant's work shows, as the server names it: a kind, what it is about, and a short name.
struct AgentPlace: Decodable, Equatable, Sendable {
    var kind = ""
    var id = ""
    var project = ""
    var name = ""

    init(kind: String, id: String = "", project: String = "", name: String = "") {
        self.kind = kind
        self.id = id
        self.project = project
        self.name = name
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Field.self)
        kind = c.read("kind", or: "")
        id = c.read("id", or: "")
        project = c.read("project", or: "")
        name = c.read("name", or: "")
    }
}

/// A place the assistant works in now: the tab it is under, the page on that tab (nil for the tab itself), and its name.
struct WorkPlace: Equatable, Hashable, Sendable {
    var tab: String
    var to: Place?
    var name: String

    /// Where the line about the assistant leads: one place for each agent, in the order they started, each place once.
    static func of(_ agents: [Agent]) -> [WorkPlace] {
        var out: [WorkPlace] = []
        for a in agents {
            guard let p = a.place.flatMap(WorkPlace.init) else { continue }
            if !out.contains(where: { $0.tab == p.tab && $0.to == p.to }) { out.append(p) }
        }
        return out
    }

    init(tab: String, to: Place?, name: String) {
        self.tab = tab
        self.to = to
        self.name = name
    }

    /// The page for a place the server names; nil for one this app does not know.
    init?(_ p: AgentPlace) {
        let name = p.name.isEmpty ? p.id : p.name
        switch p.kind {
        case "task": self.init(tab: "home", to: .chat(task: p.id), name: name)
        case "changes": self.init(tab: "pulls", to: .changes(p.id), name: name)
        case "review": self.init(tab: "pulls", to: .review(p.id), name: name)
        case "prs": self.init(tab: "pulls", to: nil, name: name)
        case "colleagues": self.init(tab: "home", to: nil, name: name)
        case "errors": self.init(tab: "home", to: .errors, name: name)
        case "projects": self.init(tab: "projects", to: nil, name: name)
        case "project": self.init(tab: "projects", to: .project(p.id), name: name)
        case "note": self.init(tab: "projects", to: .note(project: p.project, note: p.id), name: name)
        case "assistant", "knowledge", "learned": self.init(tab: "assistant", to: nil, name: name)
        case "app": self.init(tab: "system", to: .appChat, name: name)
        default: return nil
        }
    }
}
