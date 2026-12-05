// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Time in words, the way the browser client says it: "5 min", "3 days ago".

import Foundation

enum Words {
    private static let units: [(name: String, seconds: Double)] = [("day", 86400), ("hour", 3600), ("min", 60)]

    /// The moment a server time names, or nil when it names none.
    static func date(_ text: String) -> Date? {
        guard let moment = Moment(text) else { return nil }
        return Date(timeIntervalSince1970: Double(moment.milliseconds) / 1000)
    }

    /// "5 min", "3 days": the distance between a time and now.
    static func span(_ text: String, now: Date) -> String {
        guard let then = date(text) else { return "a moment" }
        let seconds = abs(now.timeIntervalSince(then))
        for unit in units where seconds >= unit.seconds {
            let n = Int(seconds / unit.seconds)
            return "\(n) \(unit.name == "min" || n == 1 ? unit.name : unit.name + "s")"
        }
        return "a moment"
    }

    /// "5 min ago", "in 2 days", "just now"; nothing for no time at all.
    static func ago(_ text: String, now: Date) -> String {
        guard let then = date(text) else { return "" }
        let s = span(text, now: now)
        if s == "a moment" { return "just now" } // also when the server's clock is a few seconds ahead of the phone
        return then > now ? "in " + s : s + " ago"
    }

    static func plural(_ n: Int, _ one: String, _ many: String) -> String {
        n == 1 ? one : many
    }

    /// "4 Dec": the day a server time falls on, where the phone is.
    static func day(_ text: String, zone: TimeZone = .current) -> String {
        written(text, "d MMM", zone, "en_GB") // the app speaks one language; the day is written in it
    }

    /// "14:05": the time of day a server time falls on, where the phone is.
    static func clock(_ text: String, zone: TimeZone = .current) -> String {
        written(text, "HH:mm", zone, "en_US_POSIX") // whatever the phone is set to, so that the pattern is kept
    }

    /// "Today", "Yesterday", or the date.
    static func dayName(_ text: String, now: Date, zone: TimeZone = .current) -> String {
        guard let then = date(text) else { return "" }
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = zone
        let days = calendar.dateComponents([.day], from: calendar.startOfDay(for: then), to: calendar.startOfDay(for: now)).day ?? 0
        return days == 0 ? "Today" : days == 1 ? "Yesterday" : day(text, zone: zone)
    }

    /// "184k", "1.2M": a count of tokens, short.
    static func tokens(_ n: Int) -> String {
        n >= 1_000_000 ? String(format: "%.1fM", Double(n) / 1_000_000) : n >= 1000 ? "\(Int((Double(n) / 1000).rounded()))k" : String(n)
    }

    private static func written(_ text: String, _ pattern: String, _ zone: TimeZone, _ locale: String) -> String {
        guard let then = date(text) else { return "" }
        let format = DateFormatter()
        format.locale = Locale(identifier: locale)
        format.timeZone = zone
        format.dateFormat = pattern
        return format.string(from: then)
    }
}

/// A server time as milliseconds and what is left of it in nanoseconds:
/// two snapshots can be less than a millisecond apart.
struct Moment: Equatable, Comparable, Sendable {
    let milliseconds: Int64
    let rest: Int

    init?(_ text: String) {
        // 2026-12-04T18:57:47.763537Z: the fraction is cut out and counted by hand, the rest is a plain time
        var plain = text, digits = ""
        if let dot = text.firstIndex(of: ".") {
            let after = text[text.index(after: dot)...]
            digits = String(after.prefix(while: \.isNumber))
            guard !digits.isEmpty else { return nil }
            plain = String(text[..<dot]) + after.dropFirst(digits.count)
        }
        guard let whole = try? Date(plain, strategy: .iso8601) else { return nil }
        let nine = (digits + "000000000").prefix(9)
        milliseconds = Int64((whole.timeIntervalSince1970 * 1000).rounded()) + (Int64(nine.prefix(3)) ?? 0)
        rest = Int(nine.dropFirst(3)) ?? 0
    }

    static func < (a: Moment, b: Moment) -> Bool {
        (a.milliseconds, a.rest) < (b.milliseconds, b.rest)
    }
}
