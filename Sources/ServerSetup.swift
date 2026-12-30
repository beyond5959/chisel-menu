import Foundation

struct ServerSetup: Equatable {
    var target: String
    var port: String
    var bind = ""
    var listen = "8080"

    init(_ draft: Profile) {
        target = draft.target.clean
        port = draft.port.clean.isEmpty ? Profile.defaultRemotePort : draft.port.clean
    }

    static func isPrivateIP(_ value: String) -> Bool {
        if value == "127.0.0.1" { return true }
        let octets = value.components(separatedBy: ".").compactMap { UInt8($0) }
        guard octets.count == 4, octets.map({String($0)}).joined(separator: ".") == value else { return false }
        return octets[0] == 10 || (octets[0] == 172 && (16...31).contains(octets[1]))
            || (octets[0] == 192 && octets[1] == 168)
    }

    var issue: String? {
        guard Profile.targetOK(target.clean) else {
            return L("error.savedAddress")
        }
        guard Profile.portNumber(port.clean) != nil else {
            return L("error.remotePort")
        }
        guard bind.clean.isEmpty || Self.isPrivateIP(bind.clean) else {
            return L("error.listenAddress")
        }
        guard let n = Profile.portNumber(listen.clean), n >= 1024 else {
            return L("error.listenPort")
        }
        if port.clean == listen.clean && !bind.clean.isEmpty && bind.clean == target.clean {
            return L("error.samePort")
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
        guard let script, script.contains(marker) else { throw Problem(L("error.missingScript")) }
        // Only static translations enter the script. JSON quotes keep text separate from Python code.
        let keys = ["detect", "address", "download", "checksum", "startup", "verify", "conflict",
                    "existing", "started", "sensitive", "platform", "terminal", "systemd", "port", "remote", "failed"]
        let locale = language.resolved()
        let messages = Dictionary(uniqueKeysWithValues:keys.map { ($0,locale.text("installer." + $0)) })
        let data = try JSONSerialization.data(withJSONObject:messages,options:[.sortedKeys,.prettyPrinted,.withoutEscapingSlashes])
        let body = script.clean.replacingOccurrences(of:marker,with:"messages = " + String(decoding:data,as:UTF8.self))
        // Only allow-listed tokens can reach the command line. A quoted delimiter disables shell expansion.
        let ip = bind.clean.isEmpty ? "auto" : bind.clean
        return """
        sudo /usr/bin/python3 -I - \(ip) \(listen.clean) \(target.clean) \(port.clean) <<'CHISEL_MENU'
        \(body)
        CHISEL_MENU
        """
    }

    struct Credentials: Decodable {
        let host: String
        let port: Int
        let target: String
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
        guard c.target == "\(target.clean):\(port.clean)", c.port == Int(listen.clean),
              bind.clean.isEmpty || bind.clean == c.host else {
            throw Problem(L("error.mismatch"))
        }
        return c
    }
}
