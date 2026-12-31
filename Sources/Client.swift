import Foundation
import Darwin

// One Chisel process owns all of a connection's rules. Direction changes which
// peer listens, never the order of the two endpoints in Chisel's syntax.
struct ForwardRule: Codable, Equatable, Identifiable {
    enum Kind: String, Codable, CaseIterable {
        case tcp, udp, socks, udpsocks, stdio, stdioSocks
        var title: String {
            switch self {
            case .tcp: return "TCP"
            case .udp: return "UDP"
            case .socks: return "SOCKS5"
            case .udpsocks: return "SOCKS5 · TCP + UDP"
            case .stdio: return "stdio → TCP"
            case .stdioSocks: return "stdio → SOCKS5"
            }
        }
        var stdio: Bool { self == .stdio || self == .stdioSocks }
        var socks: Bool { self == .socks || self == .udpsocks || self == .stdioSocks }
    }

    var id = UUID()
    var kind: Kind = .tcp
    var reverse = false
    var bind = "127.0.0.1"
    var local = ""
    var target = "127.0.0.1"
    var port = ""

    var hasCustomLocalPort: Bool { !local.clean.isEmpty && local.clean != port.clean }
    var address: String { kind.stdio ? "stdio" : "\(Host.formatted(bind)):\(local)" }
    var destination: String {
        if kind.socks { return kind == .udpsocks ? "udpsocks" : "socks" }
        return "\(Host.formatted(target)):\(port)"
    }
    var mapping: String {
        (reverse ? "R:" : "") + address + ":" + destination + (kind == .udp ? "/udp" : "")
    }
    var summary: String { (reverse ? "R:" : "") + address + " → " + destination + (kind == .udp ? "/udp" : "") }
    var listeners: [Listener] {
        if kind.stdio { return [] }
        let protocols: [Listener.Transport] = kind == .udpsocks ? [.tcp,.udp] : [kind == .udp ? .udp : .tcp]
        return protocols.map { Listener(host:bind, port:local, transport:$0) }
    }

    static func checked(_ rules: [Self]) throws -> [Self] {
        guard !rules.isEmpty, Set(rules.map(\.id)).count == rules.count else { throw Problem(L("rule.required")) }
        guard rules.filter({$0.kind.stdio}).count <= 1 else { throw Problem(L("rule.stdioLimit")) }

        var result = rules
        var local = [Listener](), remote = [Listener]()
        for (index,rule) in rules.enumerated() {
            do {
                let r = try rule.checked()
                result[index] = r
                for socket in r.listeners {
                    if (r.reverse ? remote : local).contains(where:socket.overlaps) {
                        throw Problem(L("rule.duplicate",socket.description))
                    }
                    if r.reverse { remote.append(socket) } else { local.append(socket) }
                }
            } catch { throw Problem(L("rule.problem",String(index+1),error.localizedDescription)) }
        }
        return result
    }

    var normalized: Self {
        var r = self
        r.local = local.clean
        r.port = port.clean
        r.target = Host.unbracket(target.clean)
        r.bind = Host.unbracket(bind.clean)
        return r
    }

    func checked() throws -> Self {
        let r = normalized
        if kind.stdio {
            guard !reverse else { throw Problem(L("rule.stdioLimit")) }
        } else {
            guard Profile.portNumber(r.local) != nil else { throw Problem(L("rule.listenPortError")) }
            guard Host.valid(r.bind), !["stdio","R"].contains(r.bind) else { throw Problem(L("rule.bindError")) }
        }
        if !kind.socks {
            guard Profile.portNumber(r.port) != nil else { throw Problem(L("rule.targetPortError")) }
            guard Host.valid(r.target) else { throw Problem(L("rule.targetError")) }
        }
        return r
    }
}

enum Host {
    static func unbracket(_ host: String) -> String {
        if host.hasPrefix("["), host.hasSuffix("]"), host.contains(":") {
            return String(host.dropFirst().dropLast())
        }
        return host
    }
    static func formatted(_ host: String) -> String {
        host.contains(":") ? "[\(unbracket(host))]" : host
    }
    static func valid(_ host: String) -> Bool {
        if host.contains(":") {
            var v6 = in6_addr()
            return !host.utf8.contains(0) && inet_pton(AF_INET6,host,&v6) == 1
        }
        // Chisel parses an all-numeric token in the port range as a port.
        if let n = Int(host), (1...65535).contains(n) { return false }
        return Profile.hostOK(host)
    }
    static func canonical(_ host: String) -> String {
        var v6 = in6_addr()
        if inet_pton(AF_INET6,host,&v6) == 1 {
            var buf = [CChar](repeating:0,count:Int(INET6_ADDRSTRLEN))
            inet_ntop(AF_INET6,&v6,&buf,socklen_t(buf.count))
            return String(cString:buf)
        }
        return host.lowercased()
    }
}

struct Listener: Equatable {
    enum Transport: String { case tcp, udp }
    let host: String
    let port: String
    let transport: Transport
    var description: String { "\(Host.formatted(host)):\(port)/\(transport.rawValue)" }

    func overlaps(_ other: Self) -> Bool {
        guard port == other.port && transport == other.transport else { return false }
        let a = Host.canonical(host), b = Host.canonical(other.host)
        if a == b || ["::","0.0.0.0"].contains(a) || ["::","0.0.0.0"].contains(b) { return true }
        return (a == "localhost" && ["127.0.0.1","::1"].contains(b))
            || (b == "localhost" && ["127.0.0.1","::1"].contains(a))
    }

    // Probe only Mac listeners. Never bind a reverse rule on this machine.
    func available() -> Bool {
        let type = transport == .tcp ? SOCK_STREAM : SOCK_DGRAM
        var hints = addrinfo()
        hints.ai_socktype = type
        hints.ai_flags = AI_NUMERICSERV
        var result: UnsafeMutablePointer<addrinfo>?
        guard getaddrinfo(host,port,&hints,&result) == 0, let first = result else { return false }
        defer { freeaddrinfo(first) }
        var entry = result
        while let info = entry?.pointee {
            entry = info.ai_next
            let fd = socket(info.ai_family,type,0)
            guard fd >= 0 else { continue }
            defer { close(fd) }
            if transport == .tcp {
                var one: Int32 = 1
                setsockopt(fd,SOL_SOCKET,SO_REUSEADDR,&one,socklen_t(MemoryLayout<Int32>.size))
            }
            if Darwin.bind(fd,info.ai_addr,info.ai_addrlen) == 0 &&
                (transport == .udp || listen(fd,1) == 0) { return true }
        }
        return false
    }
}

// Proxy URLs and request headers can contain credentials. The store keeps them
// out of profile.json and LaunchAgents. Command previews redact them by default.
struct HTTPOptions: Codable, Equatable {
    var proxy = ""
    var headers = ""
    var query = ""
    var lines: [String] { headers.components(separatedBy:"\n").map(\.clean).filter { !$0.isEmpty } }
    func checked() throws -> Self {
        var h = self
        h.proxy = proxy.clean
        h.query = query.clean
        if !h.proxy.isEmpty {
            guard let url = URLComponents(string:h.proxy), let scheme = url.scheme,
                  ["http","https","socks","socks5","socks5h"].contains(scheme),
                  let host = url.host, Host.valid(Host.unbracket(host)),
                  url.port.map({ (1...65535).contains($0) }) ?? true,
                  url.fragment == nil, url.query == nil, ["","/"].contains(url.path),
                  h.proxy.rangeOfCharacter(from:.whitespacesAndNewlines) == nil,
                  h.proxy.rangeOfCharacter(from:.controlCharacters) == nil, url.url != nil else {
                throw Problem(L("options.proxyError"))
            }
        }
        guard !h.query.contains("#"), h.query.rangeOfCharacter(from:.controlCharacters) == nil,
              h.query.rangeOfCharacter(from:.whitespacesAndNewlines) == nil else { throw Problem(L("error.url")) }
        for line in lines {
            guard let colon = line.firstIndex(of:":"), colon != line.startIndex,
                  line[..<colon].range(of:#"[^A-Za-z0-9!#$%&'*+.^_`|~-]"#,options:.regularExpression) == nil,
                  line.rangeOfCharacter(from:.controlCharacters) == nil else { throw Problem(L("options.headerError")) }
        }
        h.headers = lines.joined(separator:"\n")
        return h
    }
}

struct ClientOptions: Codable, Equatable {
    var keepAlive = "25s"
    var maxRetryCount = ""
    var minRetryInterval = ""
    var maxRetryInterval = "25s"
    var hostname = ""
    var sni = ""
    var ca = ""
    var cert = ""
    var key = ""
    var skipVerify = false
    var pid = false
    var verbose = false
    var allowUnpinned = false
    var environment = [String:String]()
    var limited: Bool { (Int(maxRetryCount) ?? -1) >= 0 }

    var arguments: [String] {
        var args = [String]()
        for (flag,value) in [("--keepalive",keepAlive),("--max-retry-count",maxRetryCount),
                             ("--min-retry-interval",minRetryInterval),("--max-retry-interval",maxRetryInterval),
                             ("--hostname",hostname),("--sni",sni),("--tls-ca",ca),
                             ("--tls-cert",cert),("--tls-key",key)] where !value.isEmpty {
            args += [flag,value]
        }
        if skipVerify { args.append("--tls-skip-verify") }
        if pid { args.append("--pid") }
        if verbose { args.append("-v") }
        return args
    }

    // Go time.ParseDuration accepts sequences such as 1m30s and 250.5ms.
    static func duration(_ value: String) -> Double? {
        guard !value.isEmpty else { return nil }
        if value == "0" { return 0 }
        var rest = value[...], total = 0.0
        let units: [(String, Double)] = [("ns",1e-9),("us",1e-6),("µs",1e-6),("μs",1e-6),
                                          ("ms",1e-3),("s",1),("m",60),("h",3600)]
        while !rest.isEmpty {
            let number = rest.prefix { $0.isASCII && ($0.isNumber || $0 == ".") }
            guard let amount = Double(number) else { return nil }
            rest = rest.dropFirst(number.count)
            guard let (unit,factor) = units.first(where:{ rest.hasPrefix($0.0) }) else { return nil }
            total += amount * factor
            rest = rest.dropFirst(unit.count)
        }
        return total < Double(Int64.max)/1e9 ? total : nil
    }

    func checked(tls: Bool) throws -> Self {
        var o = self
        for path in [\Self.keepAlive, \.maxRetryCount, \.minRetryInterval, \.maxRetryInterval,
                     \.hostname, \.sni, \.ca, \.cert, \.key] {
            o[keyPath:path] = self[keyPath:path].clean
            guard o[keyPath:path].rangeOfCharacter(from:.controlCharacters) == nil else { throw Problem(L("options.invalid")) }
        }
        o.environment = [:]
        for (key,rawValue) in environment where !rawValue.clean.isEmpty {
            guard let variable = ClientVariable.allCases.first(where:{ $0.key == key }),
                  variable.valid(rawValue.clean) else { throw Problem(L("options.envError",key)) }
            o.environment[key] = rawValue.clean
        }
        for d in [o.keepAlive,o.minRetryInterval,o.maxRetryInterval] where !d.isEmpty {
            guard Self.duration(d) != nil else { throw Problem(L("options.durationError")) }
        }
        if !o.maxRetryCount.isEmpty {
            guard let n = Int(o.maxRetryCount), n >= -1, String(n) == o.maxRetryCount else {
                throw Problem(L("options.retryError"))
            }
        }
        if !o.hostname.isEmpty {
            guard let u = URLComponents(string:"https://" + o.hostname), let host = u.host,
                  Host.valid(Host.unbracket(host)), u.user == nil, u.password == nil, u.path.isEmpty,
                  u.query == nil, u.fragment == nil, u.port.map({ (1...65535).contains($0) }) ?? true else {
                throw Problem(L("options.hostError"))
            }
        }
        guard o.sni.isEmpty || Host.valid(Host.unbracket(o.sni)) else { throw Problem(L("options.hostError")) }
        if !tls && (o.skipVerify || !o.ca.isEmpty || !o.cert.isEmpty || !o.key.isEmpty || !o.sni.isEmpty) {
            throw Problem(L("options.tlsError"))
        }
        guard o.cert.isEmpty == o.key.isEmpty else { throw Problem(L("options.pairError")) }
        if o.skipVerify && !o.ca.isEmpty { throw Problem(L("options.caError")) }
        for path in [\Self.ca, \.cert, \.key] where !o[keyPath:path].isEmpty {
            let file = (o[keyPath:path] as NSString).expandingTildeInPath
            guard file.hasPrefix("/") else { throw Problem(L("options.pathError")) }
            o[keyPath:path] = file
        }
        return o
    }
}

// Only client-side knobs documented by Chisel. Never forward arbitrary keys
// from a profile into the launch environment.
enum ClientVariable: String, CaseIterable {
    case wsTimeout = "WS_TIMEOUT", sshTimeout = "SSH_TIMEOUT", sshWait = "SSH_WAIT"
    case pingTimeout = "PING_TIMEOUT", dialTimeout = "DIAL_TIMEOUT", udpDeadline = "UDP_DEADLINE"
    case wsReadLimit = "WS_READ_LIMIT", wsBuffer = "WS_BUFF_SIZE"
    case udpSize = "UDP_MAX_SIZE", udpConnections = "UDP_MAX_CONNS"

    var key: String { "CHISEL_" + rawValue }
    var hint: String {
        switch self {
        case .wsTimeout: return "45s"
        case .sshTimeout, .dialTimeout: return "30s"
        case .sshWait: return "35s"
        case .pingTimeout: return L("options.keepalive")
        case .udpDeadline: return "15s"
        case .wsReadLimit: return "524288"
        case .wsBuffer: return L("options.default")
        case .udpSize: return "9012"
        case .udpConnections: return "100"
        }
    }
    func valid(_ value: String) -> Bool {
        switch self {
        case .wsReadLimit, .wsBuffer, .udpSize, .udpConnections:
            guard let n = Int32(value), String(n) == value else { return false }
            return n >= 0 || self == .wsReadLimit
        default: return ClientOptions.duration(value) != nil
        }
    }
}
