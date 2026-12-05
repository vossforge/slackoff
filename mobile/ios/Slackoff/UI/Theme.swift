// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The look, taken from the browser client's stylesheet: a calm page, serif
// headings, quiet greys, one clay accent. What is filled with colour takes
// the clay; red is only for what is wrong.

import SwiftUI
import UIKit

enum Palette {
    static let paper = Color(light: 0xffffff, dark: 0x262624)
    static let surface = Color(light: 0xffffff, dark: 0x30302e)
    static let raised = Color(light: 0xf2f2ef, dark: 0x3a3936)
    static let ink = Color(light: 0x141413, dark: 0xf5f4ee)
    static let soft = Color(light: 0x6b6a66, dark: 0xa9a69c)
    static let line = Color(light: 0xe9e8e4, dark: 0x3b3a37)
    static let lineStrong = Color(light: 0xd8d6d0, dark: 0x4d4b46)
    static let accent = Color(light: 0xb5512c, dark: 0xe58f70)
    static let accentSoft = Color(light: 0xfbeee8, dark: 0x43302a)
    static let clay = Color(light: 0xd97757, dark: 0xd97757)
    static let warn = Color(light: 0xa8322a, dark: 0xf0a08f)
    static let good = Color(light: 0x2f7d4f, dark: 0x7fc79a)
    /// Behind a line of code that was added, and one that was removed.
    static let added = Color(light: 0xe6ffec, dark: 0x1f3a2a)
    static let removed = Color(light: 0xffebe9, dark: 0x46262a)
    /// The mark of what waits for the owner: seen, and not an alarm.
    static let waiting = Color(light: 0xd9a400, dark: 0xd9a400)
    static let warnSoft = Color(light: 0xfbe9e5, dark: 0x452a26)
}

extension Color {
    init(light: UInt32, dark: UInt32) {
        self.init(uiColor: UIColor { $0.userInterfaceStyle == .dark ? UIColor(rgb: dark) : UIColor(rgb: light) })
    }
}

private extension UIColor {
    convenience init(rgb: UInt32) {
        self.init(red: CGFloat(rgb >> 16 & 0xff) / 255, green: CGFloat(rgb >> 8 & 0xff) / 255, blue: CGFloat(rgb & 0xff) / 255, alpha: 1)
    }
}

/// The type: sizes follow the phone's text size setting.
enum Type {
    static let heading = Font.system(.title, design: .serif, weight: .medium)
    static let section = Font.system(.subheadline, weight: .semibold)
    static let body = Font.system(.callout)
    static let title = Font.system(.callout, weight: .semibold)
    static let small = Font.system(.footnote)
    static let what = Font.system(.footnote, weight: .semibold)
}

/// A filled button: the one thing the screen expects the owner to do.
struct PrimaryButton: ButtonStyle {
    @Environment(\.isEnabled) private var enabled

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.system(.subheadline, weight: .medium))
            .frame(minHeight: 44)
            .padding(.horizontal, 16)
            .background(Palette.clay, in: RoundedRectangle(cornerRadius: 8))
            .foregroundStyle(.white)
            .opacity(!enabled ? 0.5 : configuration.isPressed ? 0.85 : 1)
    }
}

/// An outlined button: something else the owner may do.
struct PlainButton: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.system(.subheadline, weight: .medium))
            .frame(minHeight: 44)
            .padding(.horizontal, 14)
            .background(configuration.isPressed ? Palette.raised : Palette.surface, in: RoundedRectangle(cornerRadius: 8))
            .overlay(RoundedRectangle(cornerRadius: 8).stroke(Palette.lineStrong))
            .foregroundStyle(Palette.ink)
    }
}

/// The name as a logo: "Slack" leans back in a serif, "OFF" stands in round clay capitals.
struct Brand: View {
    var name = "Slackoff"

    var body: some View {
        let off = name.lowercased().hasSuffix("off") ? 3 : 0
        (Text(name.dropLast(off)).font(.system(size: 23, weight: .bold, design: .serif)).italic()
            + Text(name.suffix(off).uppercased()).font(.system(size: 19, weight: .heavy, design: .rounded)).foregroundStyle(Palette.clay))
            .accessibilityLabel(name)
    }
}

/// One radius for cards, rows, groups, banners and the boxes to write in.
enum Radius {
    static let card: CGFloat = 12
}

/// A list with nothing in it: one quiet line, no block of space around it.
struct EmptyLine: View {
    var text: String

    init(_ text: String) { self.text = text }

    var body: some View {
        Text(text).font(Type.small).foregroundStyle(Palette.soft).frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// The frame of a box to write in: a quiet line, and the brand's colour with a faint ring while it is being written in.
struct FieldFrame: ViewModifier {
    @FocusState private var focused: Bool

    func body(content: Content) -> some View {
        content
            .focused($focused)
            .background(Palette.surface, in: RoundedRectangle(cornerRadius: Radius.card))
            .overlay(RoundedRectangle(cornerRadius: Radius.card).stroke(focused ? Palette.accent : Palette.lineStrong))
            .overlay(RoundedRectangle(cornerRadius: Radius.card + 2).stroke(Palette.clay.opacity(focused ? 0.25 : 0), lineWidth: 3).padding(-2))
    }
}

extension View {
    func fieldFrame() -> some View { modifier(FieldFrame()) }
}

/// A sentence on a tinted plate; red when it says that something is wrong.
struct Banner: View {
    var text: String
    var wrong = true

    var body: some View {
        Text(text)
            .font(Type.body)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 16).padding(.vertical, 12)
            .background(wrong ? Palette.warnSoft : Palette.raised, in: RoundedRectangle(cornerRadius: Radius.card))
            .overlay(RoundedRectangle(cornerRadius: Radius.card).stroke(wrong ? Palette.warn.opacity(0.3) : .clear))
    }
}
