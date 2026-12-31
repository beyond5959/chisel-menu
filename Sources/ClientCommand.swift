import Foundation

// Parse one client invocation as data. Never invoke a shell or expand variables.
struct ClientCommand {
    let profile: Profile
    let password: String
    static let mask = "•••"

    private static func words(_ input: String) throws -> [String] {
        let invalid = Problem(L("command.syntax"))
        guard input.utf8.count <= 65536, !input.contains(mask) else { throw invalid }
        let text = input.replacingOccurrences(of:"\r\n",with:"\n").clean
        var result = [String](), word = "", started = false
        var quote: Character?, escape = false
        for ch in text {
            if escape {
                escape = false
                if ch == "\n" { continue }
                if quote == "\"" && !"\\\"$\u{60}".contains(ch) { word.append("\\") }
            } else if ch == "\\", quote != "'" {
                escape = true
                continue
            } else if ch == quote {
                quote = nil
                continue
            } else if quote == nil && (ch == "'" || ch == "\"") {
                quote = ch
                started = true
                continue
            } else if quote == nil && (ch == " " || ch == "\t") {
                if started { result.append(word); word = ""; started = false }
                continue
            } else if (quote == nil && "|&;<>()".contains(ch)) ||
                        (quote != "'" && "$\u{60}".contains(ch)) {
                throw invalid
            }
            guard !ch.isNewline, !ch.unicodeScalars.contains(where:CharacterSet.controlCharacters.contains)
            else { throw invalid }
            word.append(ch)
            started = true
        }
        guard !escape, quote == nil else { throw invalid }
        if started { result.append(word) }
        return result
    }

    static func parse(_ input: String, into draft: Profile, others: [Profile] = []) throws -> Self {
        var args = try words(input)[...]
        let invalid = Problem(L("command.syntax"))
        let unsupported = Problem(L("command.option"))
        var p = Profile(id:draft.id,name:draft.name,login:draft.login)
        // Leave omitted flags to the native client, including its retry defaults.
        p.options.keepAlive = ""
        p.options.maxRetryInterval = ""
        var auth: String?
        if args.first == "env" { args.removeFirst() }
        while let arg = args.first, let i = arg.firstIndex(of:"=") {
            let key = String(arg[..<i]), value = String(arg[arg.index(after:i)...])
            if key == "AUTH" { auth = value }
            else if ClientVariable.allCases.contains(where:{ $0.key == key }) { p.options.environment[key] = value }
            else { throw unsupported }
            args.removeFirst()
        }
        guard let program = args.popFirst(), program == "chisel" || program.hasSuffix("/chisel"),
              args.popFirst() == "client" else { throw invalid }
        var headers = [String]()
        while let flag = args.first, flag.hasPrefix("-") {
            args.removeFirst()
            if flag == "--" { break }
            let parts = flag.split(separator:"=",maxSplits:1,omittingEmptySubsequences:false)
            func boolean() throws -> Bool {
                if parts.count == 1 || parts[1] == "true" { return true }
                guard parts[1] == "false" else { throw unsupported }
                return false
            }
            func value() throws -> String {
                let v = parts.count == 2 ? String(parts[1]) : args.popFirst()
                guard let v, !v.isEmpty else { throw invalid }
                return v
            }
            switch parts[0] {
            case "--auth": auth = try value()
            case "--fingerprint": p.fingerprint = try value()
            case "--proxy": p.http.proxy = try value()
            case "--header": headers.append(try value())
            case "--keepalive": p.options.keepAlive = try value()
            case "--max-retry-count": p.options.maxRetryCount = try value()
            case "--min-retry-interval": p.options.minRetryInterval = try value()
            case "--max-retry-interval": p.options.maxRetryInterval = try value()
            case "--hostname": p.options.hostname = try value()
            case "--sni": p.options.sni = try value()
            case "--tls-ca": p.options.ca = try value()
            case "--tls-cert": p.options.cert = try value()
            case "--tls-key": p.options.key = try value()
            case "--tls-skip-verify": p.options.skipVerify = try boolean()
            case "--pid": p.options.pid = try boolean()
            case "-v", "--verbose": p.options.verbose = try boolean()
            default: throw unsupported
            }
        }
        var password = ""
        if let auth, !auth.isEmpty {
            guard let colon = auth.firstIndex(of:":"), colon != auth.startIndex else { throw Problem(L("command.auth")) }
            p.user = String(auth[..<colon])
            password = String(auth[auth.index(after:colon)...])
            guard !password.isEmpty, p.user == p.user.clean else { throw Problem(L("command.auth")) }
        }
        guard let address = args.popFirst(), !address.isEmpty, !args.isEmpty,
              !address.contains("#"), !address.hasPrefix("-") else { throw invalid }
        let url = address.split(separator:"?",maxSplits:1,omittingEmptySubsequences:false)
        p.server = (url[0].contains("://") ? "" : "http://") + url[0]
        p.http.query = url.count == 2 ? String(url[1]) : ""
        p.http.headers = headers.joined(separator:"\n")
        p.rules = try args.enumerated().map { index, token in
            guard !token.hasPrefix("-") else { throw unsupported }
            return try parseRule(token,index:index+1)
        }
        if p.name.clean.isEmpty {
            let host = URLComponents(string:p.server)?.host ?? "Chisel"
            let base = String(host.prefix(48))
            p.name = base
            var n = 1
            while others.contains(where: { $0.id != p.id && $0.name.caseInsensitiveCompare(p.name) == .orderedSame }) {
                n += 1
                p.name = "\(base) \(n)"
            }
        }
        return Self(profile:try p.commandProfile(password:password),password:password)
    }

    // Read remotes from the target port back to the listener. A bare port
    // binds all interfaces for TCP/UDP, but SOCKS defaults to loopback.
    private static func parseRule(_ input: String, index: Int) throws -> ForwardRule {
        let invalid = Problem(L("command.rule",String(index)))
        var text = input[...], r = ForwardRule()
        if text.hasPrefix("R:") { r.reverse = true; text = text.dropFirst(2) }
        if text.hasPrefix("stdio:") { r.kind = .stdio; text = text.dropFirst(6) }
        var fields = [String](), part = "", bracket = false
        for c in text {
            if c == ":" && !bracket {
                guard !part.isEmpty else { throw invalid }
                fields.append(part); part = ""
            } else {
                if c == "[" { guard part.isEmpty else { throw invalid }; bracket = true }
                if c == "]" { guard bracket && part.contains(":") else { throw invalid }; bracket = false }
                part.append(c)
            }
        }
        guard !part.isEmpty && !bracket else { throw invalid }
        if part == "socks" || part == "udpsocks" {
            guard !(r.kind.stdio && part == "udpsocks") else { throw invalid }
            r.kind = r.kind.stdio ? .stdioSocks : (part == "socks" ? .socks : .udpsocks)
            r.local = "1080"
        } else {
            if part.hasSuffix("/udp") {
                guard !r.kind.stdio else { throw invalid }
                r.kind = .udp; part.removeLast(4)
            } else if part.hasSuffix("/tcp") { part.removeLast(4) }
            guard Profile.portNumber(part) != nil else { throw invalid }
            r.port = part; r.local = part; r.bind = "0.0.0.0"
        }
        var hasTarget = r.kind.socks, hasPort = false, hasBind = false
        for var field in fields.reversed() {
            if field.hasSuffix("/tcp") || field.hasSuffix("/udp") {
                guard field.hasSuffix("/udp") == (r.kind == .udp) else { throw invalid }
                field.removeLast(4)
            }
            if Profile.portNumber(field) != nil {
                guard !hasPort && !hasBind && !r.kind.stdio else { throw invalid }
                r.local = field
                hasPort = true
            } else if !hasTarget {
                r.target = Host.unbracket(field)
                hasTarget = true
            } else {
                guard !hasBind && !r.kind.stdio else { throw invalid }
                r.bind = Host.unbracket(field)
                hasBind = true
            }
        }
        if r.kind.stdio {
            guard !r.reverse else { throw invalid }
            r.local = ""
        }
        return r
    }

    private static func quote(_ s: String) -> String {
        if !s.isEmpty && s.utf8.allSatisfy({ "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_./:@%+,=-".utf8.contains($0) }) {
            return s
        }
        return "'" + s.replacingOccurrences(of:"'",with:"'\\''") + "'"
    }

    // Use the same argument builder as the worker. Redact structured fields
    // before shell quoting. Masked rendering never reads a saved password.
    static func render(_ profile: Profile, password: String? = nil) -> String {
        var p = profile
        if password == nil {
            if !p.http.query.isEmpty { p.http.query = mask }
            if let last = p.http.proxy.lastIndex(of:"@") {
                let scheme = p.http.proxy.prefix(while:{ $0 != ":" })
                p.http.proxy = "\(scheme)://\(mask)" + p.http.proxy[last...]
            }
            p.http.headers = p.http.lines.map { String($0.prefix(while:{ $0 != ":" })) + ": " + mask }.joined(separator:"\n")
            if !p.options.key.isEmpty { p.options.key = mask }
        }
        var env = p.options.environment.sorted { $0.key < $1.key }.map { $0.key + "=" + quote($0.value) }
        if !p.user.isEmpty {
            env.append("AUTH=" + quote(password.map { p.user + ":" + $0 } ?? mask + ":" + mask))
        }
        return (env + ["chisel"] + p.arguments.map(quote)).joined(separator:" ")
    }
}

extension HTTPOptions {
    var hasPrivateValues: Bool { proxy.contains("@") || !query.isEmpty || !headers.isEmpty }
}

extension Profile {
    var hasCommandSecrets: Bool { !user.isEmpty || http.hasPrivateValues || !options.key.isEmpty }

    // A command has no display name. A missing HTTP pin may be filled in
    // after import. Do not grant an exception to the editor's save policy.
    func commandProfile(password: String) throws -> Self {
        var value = self
        if name.clean.isEmpty { value.name = "Chisel" }
        value.options.allowUnpinned = true
        value = try value.checked(others:[],password:password,saved:self)
        value.options.allowUnpinned = options.allowUnpinned
        return value
    }
}

extension Store {
    // Never borrow a saved secret for a different connection, even if another
    // editor changed the profile after this one opened.
    func revealedCommand(_ profile: Profile, password: String, original: Profile?) throws -> String {
        var secret = password
        if !profile.user.isEmpty && secret.isEmpty {
            guard let original, original.id == profile.id, !profile.needsPassword(from:original),
                  try self.profile(profile.id) == original else { throw Problem(L("error.reenter")) }
            let auth = try credential(profile)
            guard auth.user == profile.user else { throw Problem(L("error.reenter")) }
            secret = String(auth.value.dropFirst(auth.user.count+1))
        }
        return ClientCommand.render(profile,password:secret)
    }
}
