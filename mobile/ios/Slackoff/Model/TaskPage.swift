// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A task's page and the list of all tasks, as words. The same sentences as
// in the browser client, in the order a narrow screen shows them.

import Foundation

/// The list of tasks, project by project.
struct TasksPage: Equatable, Sendable {
    var sections: [TasksSection] = []
}

struct TasksSection: Equatable, Identifiable, Sendable {
    var title: String
    var rows: [TaskRow]
    var id: String { title }
}

struct TaskRow: Equatable, Identifiable, Sendable {
    var key: String
    var title: String
    var turn: Turn
    /// What stands after the turn's word.
    var text: String
    var id: String { key }
}

extension TasksPage {
    init(_ s: Snapshot, now: Date) {
        guard s.can("tasks") else { return }
        let open = s.tasks.filter { !$0.closed }
        func rows(_ tasks: [WorkTask]) -> [TaskRow] {
            tasks.map { t -> TaskRow in
                let view = s.derived.tasks[t.key] ?? TurnView()
                return TaskRow(key: t.key, title: t.title, turn: Turn(view.turn), text: Turn.line(view, now: now))
            }
            .enumerated().sorted { a, b in // tasks of one state keep their order
                let (x, y) = (Turn.order.firstIndex(of: a.element.turn.kind) ?? 0, Turn.order.firstIndex(of: b.element.turn.kind) ?? 0)
                return x == y ? a.offset < b.offset : x < y
            }
            .map(\.element)
        }
        sections = s.projects.map { p in TasksSection(title: p.name, rows: rows(open.filter { $0.project == p.id })) }
        let loose = open.filter { t in !s.projects.contains { $0.id == t.project } }
        if !loose.isEmpty { sections.append(TasksSection(title: "Project", rows: rows(loose))) }
        sections.removeAll { $0.rows.isEmpty }
    }
}

struct TaskPage: Equatable, Sendable {
    var key = ""
    /// "Checkout rewrite, take 3 › LAN-232"
    var crumb = ""
    var title = ""
    var turn = Turn("idle")
    /// What there is to do, each in a sentence; or the one line about whose turn it is.
    var lines: [String] = []
    var problem: String?
    /// Said in place of everything else about a task that was closed before it began.
    var closedNote: String?
    /// The one thing the page expects the owner to do, with a sentence beside it.
    var button: CardButton?
    var buttonNote = ""
    var stages: [String] = []
    var stage = 0
    /// "4 Dec": when the stage reached was reached, if that is known.
    var stageSince = ""
    var draftsNote: String?
    var ticketTitle = "Ticket"
    var summary = ""
    /// Nil for a task that was not started: it has no code to speak of.
    var code: [CodeRow]?
    var everythingMerged = false
    var openItems: [String] = []
    var blocked = false
    var plan = ""
    var planOpen = false
    var decisions: [String] = []
    /// What the assistant does right now, and the last things it did, newest first.
    var doing: String?
    var did: [String] = []
    var tests: String?
    var testsFailed = false
    var notes: [String] = []
}

/// A pull request of the task.
struct CodeRow: Equatable, Identifiable, Sendable {
    var id: String
    var title: String
    /// "Draft", "In review", "Local"; empty when the state says nothing.
    var badge: String
    var name: String
    var turn: Turn
    var text: String
    var reviewers: String
}

extension TaskPage {
    /// Nil when the task is not there any more.
    init?(_ s: Snapshot, key: String, now: Date, zone: TimeZone = .current) {
        guard let t = s.tasks.first(where: { $0.key == key }) else { return nil }
        let view = s.derived.tasks[key] ?? TurnView()
        let project = s.projects.first { $0.id == t.project }?.name ?? "Project"
        self.key = key
        crumb = "\(project) › \(key)" + (t.parentTitle.isEmpty || t.parentTitle == project ? "" : " · " + t.parentTitle)
        title = t.title
        ticketTitle = t.link.isEmpty ? "The task" : "Ticket" // written in the app: there is no tracker to open
        summary = t.summary

        guard t.started else {
            turn = Turn("not_started")
            if t.closed {
                closedNote = "You closed this task before it was started."
            } else {
                button = CardButton(label: "Start with a plan", primary: true, does: .send(Action(type: "task.start", task: key)))
                buttonNote = "The assistant begins with a plan. You see the plan before any code is written."
            }
            return
        }

        turn = Turn(view.turn)
        lines = view.actions.isEmpty ? [view.text + (view.since.isEmpty ? "" : " · " + Words.span(view.since, now: now))] : view.actions
        if !view.problem.isEmpty, view.problem != view.text, !view.actions.contains(view.problem) { problem = view.problem }

        if t.stage == 0, !view.running {
            if t.plan.isEmpty { // a first try that got no plan: asking again is one button
                button = CardButton(label: "Ask for the plan again", primary: true, does: .send(Action(type: "task.start", task: key)))
            } else { // the owner's yes to the plan: no code is written before it
                button = CardButton(label: "Build this plan", primary: true, does: .send(Action(type: "task.build", task: key)))
                buttonNote = "No code is written before you agree."
            }
        }

        stages = s.stages
        stage = min(max(t.stage, 0), max(s.stages.count - 1, 0))
        stageSince = t.stageDates.indices.contains(stage) ? Words.day(t.stageDates[stage], zone: zone) : ""
        let pulls = s.pullRequests.filter { $0.task == key }
        if t.stage == 1, pulls.contains(where: { $0.state == "draft" && $0.number > 0 }) {
            draftsNote = "Still at “Assistant works” because some pull requests are drafts on the code host."
        }

        code = pulls.map { p in
            let v = s.derived.prs[p.id] ?? TurnView()
            return CodeRow(id: p.id, title: p.title, badge: p.number == 0 ? "Local" : Names.states[p.state] ?? "", name: Names.pullRequest(p),
                           turn: Turn(v.turn), text: Turn.line(v, now: now), reviewers: s.reviewers(p))
        }
        everythingMerged = !pulls.isEmpty && pulls.allSatisfy { $0.state == "merged" }

        let blockers = t.openItems.filter { $0.kind == "blocker" }
        openItems = blockers.map { "Blocker: " + $0.text } + t.openItems.filter { $0.kind != "blocker" }.map { "Question: " + $0.text }
        blocked = !blockers.isEmpty
        plan = t.plan
        planOpen = t.stage == 0
        decisions = t.decisions

        if let activity = t.now, view.running { doing = "Now: \(activity.text) · \(Words.span(activity.since, now: now))" }
        did = t.steps.suffix(6).reversed().map { step in
            let state = step.state == "working" && !view.running ? "unfinished" : step.state
            return "\(step.text) · \(state) · \(Words.ago(step.time, now: now))"
        }
        tests = Names.tests[t.tests]
        testsFailed = t.tests == "failed"
        notes = t.notes
    }
}
