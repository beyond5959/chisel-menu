import Foundation
import CryptoKit

struct ServerSetup: Equatable {
    enum Deployment: String, CaseIterable {
        case systemd, docker, compose

        var title: String {
            switch self {
            case .systemd: return L("setup.native")
            case .docker: return "Docker"
            case .compose: return "Docker Compose"
            }
        }

        var requirements: String {
            switch self {
            case .systemd: return L("setup.requires")
            case .docker: return L("setup.requiresDocker")
            case .compose: return L("setup.requiresCompose")
            }
        }
    }

    // Chisel checks a forward destination, the token "socks", or a
    // reverse listener. The client-side half never leaves the Mac at setup.
    struct Grant: Encodable, Hashable {
        let mode: String
        let address: String

        init(_ rule: ForwardRule) {
            switch rule.kind {
            case .tcp, .stdio: mode = "tcp"
            case .udp: mode = "udp"
            case .socks, .stdioSocks: mode = "socks"
            case .udpsocks: mode = "udpsocks"
            }
            address = rule.reverse ? "R:" + rule.address : (rule.kind.socks ? "socks" : rule.destination)
        }
        var line: String { mode + " " + address }
    }

    static let version = "1.13.1"
    var deployment: Deployment = .systemd
    var rules: [ForwardRule]
    var bind = ""
    var listen = "8080"

    init(_ draft: Profile) {
        rules = draft.resolvedPorts(customLocal:draft.customPorts).rules
    }

    struct Receipt {
        let message: String
        let scope: String
    }

    var needsReverse: Bool { rules.contains(where:\.reverse) }
    var needsSocks: Bool { rules.contains { !$0.reverse && $0.kind.socks } }
    var needsLowPorts: Bool {
        rules.contains { $0.reverse && (Profile.portNumber($0.local.clean) ?? 1024) < 1024 }
    }
    var singleTarget: Bool { rules.count == 1 && !rules[0].reverse && !rules[0].kind.socks }

    // Equivalent orderings and repeated forward destinations share one scope.
    // The mode is significant for import even when Chisel's ACL is identical.
    var grants: [Grant] {
        Set(rules.map { Grant($0.normalized) }).sorted { $0.line < $1.line }
    }

    var scope: String {
        let data = Data(grants.map(\.line).joined(separator:"\n").utf8)
        return Data(SHA256.hash(data:data)).base64EncodedString()
    }

    static func isPrivateIP(_ value: String) -> Bool {
        if value == "127.0.0.1" { return true }
        let octets = value.components(separatedBy: ".").compactMap { UInt8($0) }
        guard octets.count == 4, octets.map({String($0)}).joined(separator: ".") == value else { return false }
        return octets[0] == 10 || (octets[0] == 172 && (16...31).contains(octets[1]))
            || (octets[0] == 192 && octets[1] == 168)
    }

    var issue: String? {
        let checked: [ForwardRule]
        do { checked = try ForwardRule.checked(rules) }
        catch { return error.localizedDescription }
        guard bind.clean.isEmpty || Self.isPrivateIP(bind.clean) else {
            return L("error.listenAddress")
        }
        guard let n = Profile.portNumber(listen.clean), n >= 1024 else {
            return L("error.listenPort")
        }
        let gateway = Listener(host:bind.clean,port:listen.clean,transport:.tcp)
        for rule in checked {
            if rule.reverse {
                if rule.listeners.contains(where:gateway.overlaps) { return L("error.samePort") }
            } else if !rule.kind.socks {
                if ["socks","stdio"].contains(rule.target.clean.lowercased()) { return L("rule.targetError") }
                if rule.kind != .udp && !bind.clean.isEmpty && rule.port.clean == listen.clean &&
                    (bind.clean == rule.target.clean || (bind.clean == "127.0.0.1" && rule.target.clean == "localhost")) {
                    return L("error.samePort")
                }
            }
        }
        return nil
    }

    static let script: String? = {
        guard let url = Bundle.main.url(forResource:"setup-server", withExtension:"py") else { return nil }
        return try? String(contentsOf:url, encoding:.utf8)
    }()

    func command(script: String? = Self.script, language: AppLanguage = .selected()) throws -> String {
        if let issue { throw Problem(issue) }
        let marker = "messages = {}  # Localized by Chisel Menu"
        let plan = "GRANTS = []  # Server permissions"
        let backend = deployment == .systemd ? "setup-systemd" : "setup-docker"
        let insertion = "# Selected deployment backend"
        guard let script, script.contains(marker), script.contains(insertion), script.contains(plan),
              let url = Bundle.main.url(forResource:backend, withExtension:"py"),
              let installer = try? String(contentsOf:url, encoding:.utf8) else {
            throw Problem(L("error.missingScript"))
        }
        // All fields are validated ASCII strings. Keep the plan in the quoted
        // heredoc as JSON, avoiding shell expansion and single-line size limits.
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.prettyPrinted,.sortedKeys,.withoutEscapingSlashes]
        let permissions = try encoder.encode(grants)
        let common = ["detect", "address", "conflict", "listener", "existing", "sensitive", "platform", "terminal", "port", "remote", "failed"]
        let keys = common + (deployment == .systemd
            ? ["download", "checksum", "startup", "systemd", "verify", "started"]
            : ["docker", "compose", "composeFile", "image", "containerVerify", "containerStarted", "cleanup"])
        let locale = language.resolved()
        let messages = Dictionary(uniqueKeysWithValues:keys.map { ($0,locale.text("installer." + $0)) })
        let data = try JSONSerialization.data(withJSONObject:messages,options:[.sortedKeys,.prettyPrinted,.withoutEscapingSlashes])
        let body = script.clean
            .replacingOccurrences(of:plan,with:"GRANTS = " + String(decoding:permissions,as:UTF8.self))
            .replacingOccurrences(of:marker, with:"messages = " + String(decoding:data,as:UTF8.self))
            .replacingOccurrences(of:insertion, with:"DEPLOYMENT = \"\(deployment.rawValue)\"\n" + installer.clean)
        // Only allow-listed tokens can reach the command line. A quoted delimiter disables shell expansion.
        let ip = bind.clean.isEmpty ? "auto" : bind.clean
        return """
        sudo /usr/bin/python3 -I - \(ip) \(listen.clean) <<'CHISEL_MENU'
        \(body)
        CHISEL_MENU
        """
    }

    struct Credentials: Decodable {
        let host: String
        let port: Int
        let target: String?
        let scope: String?
        let user: String
        let password: String
        let fingerprint: String
    }

    func parse(_ text: String) throws -> Credentials {
        if let issue { throw Problem(issue) }
        let prefix = "CHISEL1:"
        let line = text.clean
        guard line.hasPrefix(prefix), line.utf8.count < 2048,
              let bytes = Data(base64Encoded:String(line.dropFirst(prefix.count))),
              let c = try? JSONDecoder().decode(Credentials.self, from:bytes),
              Self.isPrivateIP(c.host),
              c.user == "chisel-menu",
              c.password.utf8.count == 43,
              c.password.range(of:#"[^A-Za-z0-9_-]"#, options:.regularExpression) == nil,
              Profile.validFingerprint(c.fingerprint) else {
            throw Problem(L("error.result"))
        }
        let matches: Bool
        if let received = c.scope {
            matches = c.target == nil && received == scope
        } else {
            // Pre-multi-rule installers only authorized one forward TCP service.
            matches = singleTarget && rules[0].kind == .tcp && c.target == grants.first?.address
        }
        guard matches, c.port == Int(listen.clean),
              bind.clean.isEmpty || bind.clean == c.host else {
            throw Problem(L("error.mismatch"))
        }
        return c
    }
}
