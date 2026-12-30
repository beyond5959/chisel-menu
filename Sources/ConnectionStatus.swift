import Foundation

extension Snapshot {
    // lsof -F emits a separate record for each file. A listener must
    // match both the protocol and endpoint of the same file descriptor.
    private struct Socket {
        var proto = ""
        var name = ""
        var state = ""

        func matches(_ listener: Listener) -> Bool {
            guard proto.lowercased() == listener.transport.rawValue,
                  listener.transport == .udp || state == "LISTEN",
                  !name.contains("->"), let split = name.lastIndex(of:":"),
                  name[name.index(after:split)...] == listener.port else { return false }
            let host = Host.unbracket(String(name[..<split]))
            if host == "*" { return ["0.0.0.0","::"].contains(Host.canonical(listener.host)) }
            // lsof -n supplies a numeric address even if the rule specified DNS.
            if listener.host.rangeOfCharacter(from:.letters) != nil && !listener.host.contains(":") { return true }
            return Host.canonical(host) == Host.canonical(listener.host)
        }
    }

    static func running(_ profile: Profile, sockets: String, log: String) -> Self {
        var files = [Socket]()
        for line in sockets.split(separator:"\n") {
            if line.first == "f" { files.append(Socket()) }
            guard let i = files.indices.last else { continue }
            switch line.first {
            case "P": files[i].proto = String(line.dropFirst())
            case "n": files[i].name = String(line.dropFirst())
            case "T" where line.hasPrefix("TST="): files[i].state = String(line.dropFirst(4))
            default: break
            }
        }
        let lines = log.split(separator:"\n").reversed()
        let last = lines.first { line in
            ["Connected (Latency","Retrying in","Connection error","Disconnected","Connecting to","Give up"]
                .contains { line.contains($0) }
        }
        let latency = last.flatMap { String($0).captures(#"Connected \(Latency ([^\)]+)\)"#)?.first }
        let established = files.contains { $0.proto == "TCP" && $0.state == "ESTABLISHED" && $0.name.contains("->") }
        if established && (last == nil || latency != nil) {
            if let missing = profile.listeners.first(where:{ s in !files.contains(where:{ $0.matches(s) }) }) {
                return Snapshot(state:.error,note:L("state.listener",missing.description),loaded:true)
            }
            var short = latency
            if let latency, latency.hasSuffix("ms"), let ms = Double(latency.dropLast(2)) {
                short = String(format:"%.0f ms",max(ms,1))
            }
            return Snapshot(state:.connected,latency:short,loaded:true)
        }
        let issue = lines.first { $0.lowercased().contains("error") || $0.contains("failed") }
        return Snapshot(state:.retrying,note:issue.map{String($0.suffix(160))} ?? L("state.opening"),loaded:true)
    }
}

extension Profile {
    func displayLog(_ raw: String) -> String {
        // A log can span edits. Match credentials and queries in previous
        // connection URLs too, without replacing common header values in prose.
        var log = raw.replacingOccurrences(
            of:#"(?i)\b((?:https?|wss?|socks5?h?)://)[^/\s@]+@"#,
            with:"$1•••@",options:.regularExpression)
        log = log.replacingOccurrences(
            of:#"(?i)\b((?:https?|wss?)://[^?\s]+)\?\S+"#,
            with:"$1?•••",options:.regularExpression)
        for header in http.lines {
            guard let colon = header.firstIndex(of:":") else { continue }
            log = log.replacingOccurrences(of:header,with:String(header[...colon]) + " •••",options:.caseInsensitive)
        }
        return log
    }
}
