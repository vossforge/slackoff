// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Small pieces several pages share: a row of buttons that wraps, a box to
// write in, a state in a pill, and the question asked before something
// leaves the phone for good.

import SwiftUI

/// Lays its children out in rows, starting a new row when one is full.
struct Flow: Layout {
    var spacing: CGFloat = 8

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let rows = arrange(proposal.width ?? .infinity, subviews)
        return CGSize(width: rows.map(\.width).max() ?? 0, height: rows.last.map { $0.y + $0.height } ?? 0)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        for row in arrange(bounds.width, subviews) {
            var x = bounds.minX
            for i in row.items {
                let size = subviews[i].sizeThatFits(ProposedViewSize(width: bounds.width, height: nil))
                subviews[i].place(at: CGPoint(x: x, y: bounds.minY + row.y + (row.height - size.height) / 2), proposal: ProposedViewSize(size))
                x += size.width + spacing
            }
        }
    }

    private struct Row {
        var items: [Int] = []
        var width: CGFloat = 0
        var height: CGFloat = 0
        var y: CGFloat = 0
    }

    private func arrange(_ width: CGFloat, _ subviews: Subviews) -> [Row] {
        var rows = [Row()]
        for i in subviews.indices {
            let size = subviews[i].sizeThatFits(ProposedViewSize(width: width, height: nil))
            // a hair of slack: the parent rounds the width it measured to whole pixels before placing,
            // and a row that fit then must still fit
            if !rows[rows.count - 1].items.isEmpty, rows[rows.count - 1].width + spacing + size.width > width + 0.5 {
                let last = rows[rows.count - 1]
                rows.append(Row(y: last.y + last.height + spacing))
            }
            var row = rows[rows.count - 1]
            row.width += (row.items.isEmpty ? 0 : spacing) + size.width
            row.height = max(row.height, size.height)
            row.items.append(i)
            rows[rows.count - 1] = row
        }
        return rows
    }
}

/// A box for the owner's own words, growing with them.
struct InputBox: View {
    var placeholder: String
    @Binding var text: String

    var body: some View {
        TextField(placeholder, text: $text, axis: .vertical)
            .lineLimit(2...8)
            .font(.system(.body))
            .padding(.horizontal, 12).padding(.vertical, 11)
            .fieldFrame()
    }
}

extension String {
    /// What was typed, without the empty space around it.
    var trimmed: String { trimmingCharacters(in: .whitespacesAndNewlines) }
}

/// A state in one or two words, outlined: "Open", "Approved", "Local".
struct Pill: View {
    var text: String

    var body: some View {
        Text(text)
            .font(.system(.caption, weight: .semibold))
            .padding(.horizontal, 8).padding(.vertical, 2)
            .foregroundStyle(colour)
            .overlay(Capsule().stroke(colour, style: StrokeStyle(lineWidth: 1, dash: text == "Local" ? [3, 2] : [])))
    }

    private var colour: Color {
        switch text {
        case "Open", "Approved": Palette.good
        default: Palette.soft
        }
    }
}

/// Somebody's words, set apart by a line on the left.
struct Quote: View {
    var text: String

    var body: some View {
        Text(text).font(Type.body)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.leading, 12).padding(.vertical, 2)
            .overlay(alignment: .leading) { Rectangle().fill(Palette.lineStrong).frame(width: 2) }
    }
}

/// A question that waits for the owner's yes, with what happens on it.
struct Asked: Identifiable {
    let id = UUID()
    var confirm: Confirm
    /// Does it; says whether it worked.
    var run: () async -> Bool
    /// Does it with the reason the question asked for, when it asks for one.
    var runWhy: ((String) async -> Bool)? = nil
}

/// The question, on a sheet from the bottom: what will happen, in whose name, and the two ways out.
struct ConfirmSheet: View {
    var asked: Asked
    @Environment(\.dismiss) private var dismiss
    @State private var busy = false
    @State private var pick = ""
    @State private var other = ""
    @State private var words = ""

    /// The reason as it will be sent; empty while the question asks for one and has none.
    private var reason: String { asked.confirm.why?.reason(pick: pick, other: other, words: words) ?? "" }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                Text(asked.confirm.title).font(Type.heading).accessibilityAddTraits(.isHeader)
                ForEach(asked.confirm.lines, id: \.self) { Text($0).font(Type.body) }
                if !asked.confirm.quote.isEmpty { Quote(text: asked.confirm.quote) }
                if !asked.confirm.warning.isEmpty { Text(asked.confirm.warning).font(Type.body).foregroundStyle(Palette.warn) }
                if let why = asked.confirm.why { whyAsked(why) }
                Flow {
                    Button(busy ? "One moment…" : asked.confirm.yes) {
                        busy = true
                        let why = reason
                        Task {
                            var done = false
                            if asked.confirm.why != nil, let runWhy = asked.runWhy {
                                done = await runWhy(why)
                            } else {
                                done = await asked.run()
                            }
                            busy = false
                            if done { dismiss() }
                        }
                    }
                    .buttonStyle(PrimaryButton())
                    .disabled(asked.confirm.why != nil && reason.isEmpty)
                    Button("Cancel") { dismiss() }.buttonStyle(PlainButton())
                }
                .disabled(busy)
                .padding(.top, 4)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(20)
        }
        .background(Palette.paper)
        .presentationDetents([.medium, .large])
    }

    /// The question for the reason: quick picks, the other pull request when one replaced it, the owner's words, and where it goes.
    private func whyAsked(_ why: Why) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(why.question).font(Type.title)
            Flow {
                ForEach(why.picks, id: \.self) { label in
                    let on = pick == label
                    Button { pick = on ? "" : label } label: {
                        Text(label).font(Type.small)
                            .padding(.horizontal, 12).frame(minHeight: 36)
                            .background(on ? Palette.accentSoft : .clear, in: Capsule())
                            .overlay(Capsule().stroke(on ? Palette.accent : Palette.lineStrong))
                            .contentShape(Capsule())
                    }
                    .buttonStyle(.plain)
                    .foregroundStyle(on ? Palette.accent : Palette.ink)
                    .accessibilityAddTraits(on ? .isSelected : [])
                }
            }
            if pick == why.replaced {
                TextField(why.otherHint, text: $other)
                    .font(.system(.body))
                    .textInputAutocapitalization(.never).autocorrectionDisabled()
                    .padding(.horizontal, 12).padding(.vertical, 11)
                    .fieldFrame()
                    .accessibilityLabel("The other pull request")
            }
            InputBox(placeholder: why.wordsHint, text: $words)
                .accessibilityLabel(why.question)
            Text(why.note).font(Type.small).foregroundStyle(Palette.soft)
        }
    }
}

/// A row of a list that leads somewhere: a quiet card.
struct RowCard<Content: View>: View {
    @ViewBuilder var content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 4) { content }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(16)
            .background(Palette.surface, in: RoundedRectangle(cornerRadius: Radius.card))
            .overlay(RoundedRectangle(cornerRadius: Radius.card).stroke(Palette.line))
    }
}

/// A tinted box that holds what belongs together: a sentence and the button for it.
/// A small dot that breathes quietly while something runs elsewhere.
struct BreathingDot: View {
    @State private var dim = false

    var body: some View {
        Circle().fill(Palette.clay).frame(width: 8, height: 8)
            .opacity(dim ? 0.35 : 1)
            .animation(.easeInOut(duration: 0.8).repeatForever(autoreverses: true), value: dim)
            .onAppear { dim = true }
            .accessibilityLabel("running")
    }
}

/// The assistant's last report on the tests of a pull request: what passed, or what fails and where.
struct TestReportView: View {
    var report: Testing.Report

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(report.head).font(Type.small).foregroundStyle(Palette.soft)
            if report.problem {
                Text(report.text).font(Type.body).foregroundStyle(Palette.warn)
            } else {
                Text(report.text.marked).font(Type.body)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(12)
        .background(report.problem ? Palette.warnSoft : Palette.surface, in: RoundedRectangle(cornerRadius: Radius.card))
        .overlay(RoundedRectangle(cornerRadius: Radius.card).stroke(Palette.line))
    }
}

struct Plate<Content: View>: View {
    var colour = Palette.raised
    @ViewBuilder var content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 6) { content }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(16)
            .background(colour, in: RoundedRectangle(cornerRadius: Radius.card))
    }
}

extension View {
    /// The bar at the bottom edge of a page, for what is done to all of it: part of the screen, not over it.
    func bottomBar() -> some View {
        frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 16).padding(.vertical, 10)
            .background(Palette.surface)
            .overlay(alignment: .top) { Palette.line.frame(height: 1) }
    }
}

extension String {
    /// The little of Markdown a description or an answer uses, shown as it is meant; anything it cannot read stays as written.
    var marked: AttributedString {
        (try? AttributedString(markdown: self, options: .init(interpretedSyntax: .inlineOnlyPreservingWhitespace))) ?? AttributedString(self)
    }
}

/// A text written in Markdown, piece under piece.
struct MarkdownText: View {
    var text: String

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            ForEach(Array(MarkdownBlock.parse(text).enumerated()), id: \.offset) { _, block in
                switch block {
                case .heading(let level, let text):
                    Text(text.marked).font(level == 1 ? Type.heading : level == 2 ? .system(.title3, design: .serif, weight: .medium) : Type.title)
                        .accessibilityAddTraits(.isHeader).padding(.top, level == 1 ? 0 : 4)
                case .item(let mark, let text):
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        Text(mark).font(Type.body).foregroundStyle(Palette.soft).frame(minWidth: 16, alignment: .trailing)
                        Text(text.marked).font(Type.body).frame(maxWidth: .infinity, alignment: .leading)
                    }
                case .code(let code):
                    ScrollView(.horizontal) { Text(code).font(.system(.footnote, design: .monospaced)).padding(10) }
                        .background(Palette.raised, in: RoundedRectangle(cornerRadius: 8))
                case .text(let text):
                    Text(text.marked).font(Type.body).frame(maxWidth: .infinity, alignment: .leading)
                }
            }
        }
        .textSelection(.enabled)
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// A choice between a few views of one page: the chosen one stands out of a quiet strip, underlined in clay.
/// Where the choices are many, they stand in one row across the page that scrolls sideways.
struct Segments: View {
    var label: String
    var options: [(id: String, label: String)]
    @Binding var chosen: String
    var scrolls = false

    var body: some View {
        Group {
            if scrolls {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 2) { buttons }.padding(2)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
            } else {
                Flow(spacing: 2) { buttons }.padding(2)
            }
        }
        .background(Palette.raised, in: RoundedRectangle(cornerRadius: 9))
        .animation(.easeOut(duration: 0.15), value: chosen) // the mark moves with the choice
        .accessibilityElement(children: .contain)
        .accessibilityLabel(label)
    }

    private var buttons: some View {
        ForEach(options, id: \.id) { option in
            Button { chosen = option.id } label: {
                Text(option.label).font(.system(.subheadline, weight: chosen == option.id ? .semibold : .regular))
                    .lineLimit(1).fixedSize()
                    .padding(.horizontal, 12).frame(minHeight: 44)
                    .background(chosen == option.id ? Palette.surface : .clear)
                    .overlay(alignment: .bottom) { (chosen == option.id ? Palette.clay : .clear).frame(height: 2) }
                    .clipShape(RoundedRectangle(cornerRadius: 7))
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .foregroundStyle(chosen == option.id ? Palette.ink : Palette.soft)
            .accessibilityAddTraits(chosen == option.id ? .isSelected : [])
        }
    }
}

/// The name of a part of a page.
struct SectionTitle: View {
    var text: String

    init(_ text: String) { self.text = text }

    var body: some View {
        Text(text).font(Type.section).accessibilityAddTraits(.isHeader).padding(.top, 8) // 16 above a heading, with the 8 between
    }
}

/// A page that lies on top of another one: it scrolls, and the way back stands on a bar of its own.
struct SubPage<Content: View>: View {
    var title: String
    @ViewBuilder var content: Content

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 8) { content } // 8 between cards and under a heading
                .padding(.horizontal, 16).padding(.top, 10).padding(.bottom, 32)
                .frame(maxWidth: 720, alignment: .leading)
                .frame(maxWidth: .infinity)
        }
        .scrollDismissesKeyboard(.interactively)
        .background(Palette.paper)
        .navigationTitle(title)
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackground(Palette.paper, for: .navigationBar)
        .toolbarBackground(.visible, for: .navigationBar) // a bar, so that the way back does not float over the page
    }
}
