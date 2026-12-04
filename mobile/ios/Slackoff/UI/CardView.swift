// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// One card of Home: a mark for where it comes from, what it is in words,
// then the thing itself.

import SwiftUI

struct CardView: View {
    var card: HomeCard
    @State private var opened: Set<String> = []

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
            let open = opened.contains(summary)
            Button {
                if open { opened.remove(summary) } else { opened.insert(summary) }
            } label: {
                HStack(spacing: 6) {
                    Image(systemName: "chevron.right").font(.caption2.weight(.semibold))
                        .rotationEffect(.degrees(open ? 90 : 0)).accessibilityHidden(true)
                    Text(summary).font(Type.body)
                }
                .frame(minHeight: 32)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .foregroundStyle(Palette.ink)
            .accessibilityValue(open ? "open" : "closed")
            if open { Text(detail).font(Type.body).foregroundStyle(Palette.soft) }
        }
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
