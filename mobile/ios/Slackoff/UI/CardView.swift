// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// One card of Home: a mark for where it comes from, what it is in words,
// then the thing itself.

import SwiftUI
import UIKit

struct CardView: View {
    @Environment(Store.self) private var store
    var card: HomeCard
    @State private var answering = false
    @State private var answer = ""
    @State private var busy = false

    var body: some View {
        HStack(alignment: .top, spacing: 10) {
            SourceMark(source: card.source)
            VStack(alignment: .leading, spacing: 4) {
                Text(card.what).font(Type.what).foregroundStyle(card.wrong ? Palette.warn : Palette.ink)
                if !card.facts.isEmpty {
                    Text(card.facts.joined(separator: " · ")).font(Type.small).foregroundStyle(Palette.soft)
                }
                ForEach(Array(card.pieces.enumerated()), id: \.offset) { _, piece in
                    self.piece(piece)
                }
                if !card.buttons.isEmpty {
                    ViewThatFits(in: .horizontal) {
                        HStack(spacing: 8) { buttons }
                        VStack(alignment: .leading, spacing: 8) { buttons }
                    }
                    .padding(.top, 6)
                    .disabled(busy)
                }
                if answering, let question = card.buttons.compactMap(\.question).first { ownAnswer(question) }
                if let lead = card.leads {
                    NavigationLink(value: lead.to) {
                        HStack(spacing: 6) {
                            Text(lead.label)
                            Image(systemName: "arrow.right").font(.caption.weight(.semibold)).accessibilityHidden(true)
                        }
                        .font(.system(.subheadline, weight: .medium))
                        .frame(minHeight: 36)
                        .contentShape(Rectangle())
                    }
                    .foregroundStyle(Palette.accent)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .padding(.horizontal, 14).padding(.vertical, 12)
        .background(Palette.surface, in: RoundedRectangle(cornerRadius: 14))
        .overlay(RoundedRectangle(cornerRadius: 14).stroke(Palette.line))
        .shadow(color: .black.opacity(0.04), radius: 8, y: 4)
        .accessibilityElement(children: .contain)
    }

    @ViewBuilder
    private func piece(_ piece: CardPiece) -> some View {
        switch piece {
        case .title(let text):
            Text(text).font(Type.title).padding(.top, 2)
        case .text(let text):
            Text(text).font(Type.body)
        case .muted(let text):
            Text(text).font(Type.body).foregroundStyle(Palette.soft)
        case .warning(let text):
            Text(text).font(Type.body).foregroundStyle(Palette.warn)
        case .quote(let text):
            Text(text).font(Type.body)
                .padding(.leading, 12).padding(.vertical, 2)
                .overlay(alignment: .leading) { Rectangle().fill(Palette.lineStrong).frame(width: 2) }
                .padding(.vertical, 2)
        case .said(let who, let text):
            (Text(who).fontWeight(.semibold).foregroundStyle(Palette.ink) + Text(": " + text))
                .font(Type.body).foregroundStyle(Palette.soft).lineLimit(1)
        case .more(let summary, let detail):
            Fold(summary) { Text(detail).font(Type.body).foregroundStyle(Palette.soft) }
        }
    }

    @ViewBuilder
    private var buttons: some View {
        ForEach(card.buttons) { button in
            if button.primary {
                Button(button.label) { press(button.does) }.buttonStyle(PrimaryButton())
            } else {
                Button(button.label) { press(button.does) }.buttonStyle(PlainButton())
            }
        }
    }

    /// The box for an answer in the owner's own words, and the way to be asked later.
    private func ownAnswer(_ question: String) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            TextField("Your answer", text: $answer, axis: .vertical)
                .font(.system(.body))
                .padding(.horizontal, 12).padding(.vertical, 11)
                .background(Palette.surface, in: RoundedRectangle(cornerRadius: 10))
                .overlay(RoundedRectangle(cornerRadius: 10).stroke(Palette.lineStrong))
            HStack(spacing: 8) {
                Button("Send") { press(.send(Action(type: "question.answer", id: question, answer: answer.trimmingCharacters(in: .whitespacesAndNewlines)))) }
                    .buttonStyle(PrimaryButton())
                    .disabled(answer.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                Button("Ask me tomorrow") { press(.send(Action(type: "question.snooze", id: question, days: 1))) }.buttonStyle(PlainButton())
            }
            .disabled(busy)
        }
        .padding(.top, 4)
    }

    private func press(_ deed: Deed) {
        switch deed {
        case .send(let action):
            guard !busy else { return }
            busy = true
            Task {
                await store.act(action)
                busy = false
            }
        case .ownAnswer:
            answering.toggle()
        case .copy(let text):
            UIPasteboard.general.string = text
            store.say("Copied")
        }
    }
}

private extension CardButton {
    /// The question this button opens the answer box for, if that is what it does.
    var question: String? {
        if case .ownAnswer(let id) = does { id } else { nil }
    }
}

/// A small mark saying where a card came from.
private struct SourceMark: View {
    var source: CardSource

    var body: some View {
        Image(systemName: symbol)
            .font(.system(size: 12, weight: .semibold))
            .frame(width: 24, height: 24)
            .foregroundStyle(source == .assistant ? Palette.accent : Palette.ink)
            .background(source == .assistant ? Palette.accentSoft : Palette.raised, in: RoundedRectangle(cornerRadius: 7))
            .accessibilityLabel(source.label)
    }

    private var symbol: String {
        switch source {
        case .assistant: "sparkles"
        case .codeHost: "arrow.triangle.branch"
        case .chat: "bubble.left"
        }
    }
}
