// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Asking the assistant for a document about a project or a task. The words
// come from DocumentAsk; this draws them on a sheet.

import SwiftUI

struct DocumentSheet: View {
    @Environment(Store.self) private var store
    @Environment(\.dismiss) private var dismiss
    var ask: DocumentAsk
    @State private var kind = DocumentAsk.kinds[0].id
    @State private var text = ""
    @State private var picker = Picker()
    @State private var picking = false
    @State private var busy = false

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                Text(ask.title).font(Type.heading).accessibilityAddTraits(.isHeader)
                Text(DocumentAsk.kindLabel).font(Type.small).foregroundStyle(Palette.soft)
                ChoiceMenu(label: DocumentAsk.kindLabel, choices: DocumentAsk.kinds.map { .init(value: $0.id, name: $0.name) }, chosen: kind) { kind = $0 }
                InputBox(placeholder: DocumentAsk.placeholder(kind), text: Binding { text } set: { text = String($0.prefix(2000)) })
                    .accessibilityLabel(DocumentAsk.textLabel)
                Text(DocumentAsk.note).font(Type.small).foregroundStyle(Palette.soft)
                HStack(spacing: 8) {
                    Button(busy ? "One moment…" : DocumentAsk.yes) {
                        guard let action = ask.action(kind: kind, text: text, model: picker.model, effort: picker.effort) else { return }
                        busy = true
                        Task {
                            if await store.act(action, done: DocumentAsk.done) { dismiss() }
                            busy = false
                        }
                    }
                    .buttonStyle(PrimaryButton())
                    .disabled(busy || ask.action(kind: kind, text: text) == nil)
                    PickerButton(picker: $picker, open: $picking)
                    Button(DocumentAsk.cancel) { dismiss() }.buttonStyle(PlainButton())
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(20)
        }
        .background(Palette.paper)
        .presentationDetents([.medium, .large])
    }
}
