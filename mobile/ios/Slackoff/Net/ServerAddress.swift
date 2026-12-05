// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The address the owner types, and the two rules that keep it safe.
//
// 1. Plain http only goes to an address of a private network or of the phone
//    itself: there the owner's own network (a VPN, an SSH tunnel) does the
//    encrypting. Any other address has to be https.
// 2. The server answers only to its own name, 127.0.0.1. It is reached
//    through a port the owner forwarded on their computer, so over plain http
//    the app calls it by that name whatever address was typed.

import Foundation

struct ServerAddress: Equatable, Sendable {
    /// Where requests go, ending in a slash.
    let base: URL
    /// The name the server is called by, when it is not the one in the address.
    let hostHeader: String?

    static let defaultPort = 7878

    enum Problem: Error, Equatable {
        case empty
        case notAnAddress
        case plainHTTPToPublic

        var words: String {
            switch self {
            case .empty: "Type the address first."
            case .notAnAddress: "This is not an address the app can use. It looks like 100.64.0.5:7878."
            case .plainHTTPToPublic: "Plain http is only for an address in your own private network. For any other address use https."
            }
        }
    }

    /// The address as the owner reads it: without the scheme when it is plain http.
    var shown: String {
        let text = base.absoluteString.hasSuffix("/") ? String(base.absoluteString.dropLast()) : base.absoluteString
        return text.hasPrefix("http://") ? String(text.dropFirst("http://".count)) : text
    }

    static func parse(_ typed: String) -> Result<ServerAddress, Problem> {
        let text = typed.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty else { return .failure(.empty) }
        guard var parts = URLComponents(string: text.contains("://") ? text : "http://" + text),
              let scheme = parts.scheme?.lowercased(), scheme == "http" || scheme == "https",
              let host = parts.host?.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased(), !host.isEmpty,
              parts.user == nil, parts.password == nil // a sign-in never travels in an address
        else { return .failure(.notAnAddress) }

        let kind = Host(host)
        if scheme == "http" {
            guard kind != .elsewhere else { return .failure(.plainHTTPToPublic) }
            parts.port = parts.port ?? defaultPort
        }
        parts.scheme = scheme
        if !host.contains(":") { parts.host = host } // a name is the same name in any letter case
        parts.query = nil
        parts.fragment = nil
        if !parts.path.hasSuffix("/") { parts.path += "/" }
        guard let base = parts.url else { return .failure(.notAnAddress) }

        let renamed = scheme == "http" && kind != .thisDevice
        return .success(ServerAddress(base: base, hostHeader: renamed ? "127.0.0.1:\(parts.port ?? defaultPort)" : nil))
    }

    /// Where a host name or address points, as far as its text says.
    enum Host: Equatable {
        case thisDevice
        case privateNetwork
        case elsewhere

        init(_ host: String) {
            if host == "localhost" || host.hasSuffix(".localhost") { self = .thisDevice; return }
            if let v4 = Self.ipv4(host) { self = Self.kind(v4: v4); return }
            if host.contains(":") { self = Self.kind(v6: host); return }
            // a name without a dot, or one announced on the local network, never leaves it
            self = !host.contains(".") || host.hasSuffix(".local") ? .privateNetwork : .elsewhere
        }

        private static func ipv4(_ host: String) -> [Int]? {
            let parts = host.split(separator: ".", omittingEmptySubsequences: false)
            guard parts.count == 4 else { return nil }
            let numbers = parts.compactMap { $0.count <= 3 && $0.allSatisfy(\.isASCII) && $0.allSatisfy(\.isNumber) ? Int($0) : nil }.filter { $0 <= 255 }
            return numbers.count == 4 ? numbers : nil
        }

        private static func kind(v4 a: [Int]) -> Host {
            switch (a[0], a[1]) {
            case (127, _): .thisDevice
            case (10, _), (192, 168), (169, 254): .privateNetwork
            case (172, 16...31): .privateNetwork
            case (100, 64...127): .privateNetwork // the shared range private networks hand out
            default: .elsewhere
            }
        }

        private static func kind(v6 host: String) -> Host {
            var address = in6_addr()
            let plain = host.split(separator: "%").first.map(String.init) ?? host // without the interface name
            guard inet_pton(AF_INET6, plain, &address) == 1 else { return .elsewhere }
            let bytes = withUnsafeBytes(of: address) { Array($0) }
            if bytes.dropLast().allSatisfy({ $0 == 0 }) && bytes.last == 1 { return .thisDevice }
            if bytes[0] & 0xfe == 0xfc { return .privateNetwork } // unique local
            if bytes[0] == 0xfe && bytes[1] & 0xc0 == 0x80 { return .privateNetwork } // link-local
            return .elsewhere
        }
    }
}
