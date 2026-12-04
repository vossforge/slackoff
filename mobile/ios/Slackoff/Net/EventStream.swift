// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The server's stream of events, read line by line: "event:" names what
// follows, "data:" carries it, an empty line ends it. Lines that start with
// a colon only say that the server is still there.

import Foundation

struct ServerEvent: Equatable, Sendable {
    var name: String
    var data: String
}

struct EventStreamParser: Sendable {
    private var name = ""
    private var data: [String] = []
    private var line: [UInt8] = []

    /// Takes the next bytes of the stream and gives back the events they complete.
    mutating func take(_ bytes: some Sequence<UInt8>) -> [ServerEvent] {
        var events: [ServerEvent] = []
        for byte in bytes {
            if byte != 0x0A { line.append(byte); continue }
            if line.last == 0x0D { line.removeLast() }
            if let event = take(line: String(decoding: line, as: UTF8.self)) { events.append(event) }
            line.removeAll(keepingCapacity: true)
        }
        return events
    }

    /// One line of the stream; an empty one completes an event.
    private mutating func take(line: String) -> ServerEvent? {
        if line.isEmpty {
            defer { name = ""; data = [] }
            return data.isEmpty ? nil : ServerEvent(name: name.isEmpty ? "message" : name, data: data.joined(separator: "\n"))
        }
        if line.hasPrefix(":") { return nil }
        let colon = line.firstIndex(of: ":")
        let field = colon.map { String(line[..<$0]) } ?? line
        var value = colon.map { String(line[line.index(after: $0)...]) } ?? ""
        if value.hasPrefix(" ") { value.removeFirst() }
        switch field {
        case "event": name = value
        case "data": data.append(value)
        default: break // "retry" and "id" mean nothing here: the app reconnects by its own clock
        }
        return nil
    }
}
