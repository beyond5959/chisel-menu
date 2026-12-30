import Foundation
import Darwin

struct Problem: LocalizedError {
    let message: String
    init(_ message: String) { self.message = message }
    var errorDescription: String? { message }
}

extension String {
    var clean: String { trimmingCharacters(in: .whitespacesAndNewlines) }
    func captures(_ pattern: String) -> [String]? {
        guard let regex = try? NSRegularExpression(pattern: pattern),
              let m = regex.firstMatch(in: self, range: NSRange(startIndex..., in: self)) else { return nil }
        return (1..<m.numberOfRanges).map { i in
            Range(m.range(at: i), in: self).map { String(self[$0]) } ?? ""
        }
    }
}

struct Profile: Codable, Identifiable, Equatable {
    static let defaultRemotePort = "9000"
    static func newTunnel() -> Self { Profile(port:defaultRemotePort) }

    var id = UUID().uuidString.lowercased()
    var name = ""
    var server = ""
    var local = ""
    var target = "127.0.0.1"
    var port = ""
    var user = ""
    var fingerprint = ""
    var login = true

    var validID: Bool { UUID(uuidString:id)?.uuidString.lowercased() == id }

    func requiresReconnect(from old: Profile, password: String) -> Bool {
        arguments != old.arguments || user != old.user || !password.isEmpty
    }
    var label: String { "net.myones.chisel.tunnel.\(id)" }
    var address: String { "127.0.0.1:\(local)" }
    var destination: String { "\(target):\(port)" }
    var gateway: String { URLComponents(string: server)?.host ?? server }
    var mapping: String { "\(address):\(destination)" }

    // The editor links the ports by default. Saved profiles still contain both concrete ports.
    var hasCustomLocalPort: Bool { !local.clean.isEmpty && local.clean != port.clean }

    func resolvedPorts(customLocal: Bool) -> Profile {
        var result = self
        result.port = port.clean
        result.local = customLocal ? local.clean : result.port
        return result
    }

    func localConflict(in others: [Profile]) -> Profile? {
        others.first { $0.id != id && $0.local == local }
    }

    var arguments: [String] {
        var a = ["client", "--keepalive", "25s", "--max-retry-interval", "25s"]
        if !fingerprint.isEmpty { a += ["--fingerprint",fingerprint] }
        return a + [server, mapping]
    }

    static func portNumber(_ value: String) -> Int? {
        guard let n = Int(value), String(n) == value, (1...65535).contains(n) else { return nil }
        return n
    }

    static func hostOK(_ value: String) -> Bool {
        guard !value.isEmpty, value.utf8.count <= 253 else { return false }
        return value.split(separator: ".", omittingEmptySubsequences: false).allSatisfy { part in
            !part.isEmpty && part.count <= 63 && !part.hasPrefix("-") && !part.hasSuffix("-")
                && part.range(of: #"[^A-Za-z0-9-]"#,options: .regularExpression) == nil
        }
    }

    static func targetOK(_ value: String) -> Bool {
        hostOK(value) && !["socks","stdio"].contains(value.lowercased())
    }

    static func validFingerprint(_ value: String) -> Bool {
        guard let data = Data(base64Encoded:value), data.count == 32 else { return false }
        return data.base64EncodedString() == value
    }

    func checked(others: [Profile], password: String, saved: Profile?) throws -> Profile {
        var t = self
        t.name = name.clean
        t.server = server.clean
        t.local = local.clean
        t.port = port.clean
        t.target = target.clean
        t.user = user.clean
        t.fingerprint = fingerprint.clean
        guard t.validID else { throw Problem(L("error.id")) }
        guard (1...56).contains(t.name.count), t.name.rangeOfCharacter(from: .controlCharacters) == nil else {
            throw Problem(L("error.name"))
        }
        guard let u = URLComponents(string: t.server), let scheme = u.scheme,
              ["https","http","ws","wss"].contains(scheme), let host = u.host, Self.hostOK(host),
              u.user == nil, u.password == nil, u.fragment == nil, u.query == nil,
              u.port.map({ (1...65535).contains($0) }) ?? true,
              t.server.range(of: #"[\s\\]|:(/|$)(?!/)"#, options: .regularExpression) == nil,
              u.url != nil else {
            throw Problem(L("error.url"))
        }
        guard Self.portNumber(t.port) != nil else {
            throw Problem(L("error.remotePort"))
        }
        guard Self.portNumber(t.local) != nil else {
            throw Problem(L("error.localPort"))
        }
        guard Self.targetOK(t.target) else {
            throw Problem(L("error.savedAddress"))
        }
        if let other = t.localConflict(in:others) {
            throw Problem(L("ports.conflict", t.local, other.name))
        }
        if others.contains(where: { $0.id != id && $0.name.caseInsensitiveCompare(t.name) == .orderedSame }) {
            throw Problem(L("error.duplicateName"))
        }
        if !t.fingerprint.isEmpty {
            guard Self.validFingerprint(t.fingerprint) else {
                throw Problem(L("error.pin"))
            }
        } else if scheme == "http" || scheme == "ws" {
            throw Problem(L("error.pinRequired"))
        }
        guard !t.user.contains(":"), t.user.rangeOfCharacter(from: .whitespacesAndNewlines) == nil,
              t.user.rangeOfCharacter(from: .controlCharacters) == nil, password.rangeOfCharacter(from: .controlCharacters) == nil else {
            throw Problem(L("error.credentials"))
        }
        if t.user.isEmpty && !password.isEmpty { throw Problem(L("error.user")) }
        if !t.user.isEmpty && password.isEmpty {
            guard let old = saved, old.user == t.user, old.server == t.server, old.fingerprint == t.fingerprint else {
                throw Problem(L("error.password"))
            }
        }
        return t
    }
}

enum TunnelState: String {
    case connected, retrying, stopped, error

    func displayName(in language: AppLanguage = .selected()) -> String {
        switch self {
        case .connected: return language.text("state.connected")
        case .retrying: return language.text("state.connecting")
        case .stopped: return language.text("state.stopped")
        case .error: return language.text("state.error")
        }
    }
}
struct Snapshot: Equatable {
    var state: TunnelState = .stopped
    var latency: String?
    var note = ""
    var loaded = false
}

struct Output {
    var code: Int32
    var body: String
}

func run(_ program: String, _ args: [String]) throws -> Output {
    let p = Process(), pipe = Pipe()
    p.executableURL = URL(fileURLWithPath: program)
    p.arguments = args
    p.standardInput = FileHandle.nullDevice
    p.standardOutput = pipe
    p.standardError = pipe
    try p.run()
    let data = pipe.fileHandleForReading.readDataToEndOfFile()
    p.waitUntilExit()
    return Output(code: p.terminationStatus, body: String(decoding: data, as: UTF8.self))
}

func portFree(_ value: String) -> Bool {
    guard let port = UInt16(value) else { return false }
    let fd = socket(AF_INET, SOCK_STREAM, 0)
    guard fd >= 0 else { return false }
    defer { close(fd) }
    var one: Int32 = 1
    setsockopt(fd, SOL_SOCKET, SO_REUSEADDR, &one, socklen_t(MemoryLayout<Int32>.size))
    var addr = sockaddr_in()
    addr.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
    addr.sin_family = sa_family_t(AF_INET)
    addr.sin_addr.s_addr = inet_addr("127.0.0.1")
    addr.sin_port = port.bigEndian
    return withUnsafePointer(to: &addr) {
        $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
            Darwin.bind(fd, $0, socklen_t(MemoryLayout<sockaddr_in>.size)) == 0
        }
    }
}

func readTail(_ url: URL, limit: UInt64 = 65536) -> String {
    guard let f = try? FileHandle(forReadingFrom: url) else { return "" }
    defer { try? f.close() }
    guard let size = try? f.seekToEnd() else { return "" }
    try? f.seek(toOffset: size > limit ? size-limit : 0)
    let text = String(decoding: (try? f.read(upToCount: Int(limit))) ?? Data(), as: UTF8.self)
    return size > limit ? String(text.drop(while: { $0 != "\n" }).dropFirst()) : text
}

struct Store {
    let home: URL
    let executable: URL
    let files = FileManager.default
    let domain = "gui/\(getuid())"
    let appID = "net.myones.chisel-menu"
    var agents: URL { home.appendingPathComponent("Library/LaunchAgents") }
    var root: URL { home.appendingPathComponent("Library/Application Support/ChiselMenu/Tunnels") }
    var appLogin: URL { agents.appendingPathComponent(appID+".plist") }
    var chisel: String { home.appendingPathComponent(".local/bin/chisel").path }
    init(home: URL = FileManager.default.homeDirectoryForCurrentUser,
         executable: URL = Bundle.main.executableURL!) {
        self.home = home
        self.executable = executable
    }
    func folder(_ t: Profile) -> URL { root.appendingPathComponent(t.id) }
    func logURL(_ t: Profile) -> URL { folder(t).appendingPathComponent("client.log") }
    func plist(_ t: Profile) -> URL {
        (t.login ? agents : folder(t)).appendingPathComponent(t.label + ".plist")
    }
    func metadata(_ t: Profile) -> URL { folder(t).appendingPathComponent("profile.json") }
    func authFile(_ t: Profile) -> URL { folder(t).appendingPathComponent("client.auth") }
    func exists(_ u: URL) -> Bool { files.fileExists(atPath: u.path) }

    func credential(_ t: Profile) throws -> (user:String, value:String) {
        let url = authFile(t)
        let info = try files.attributesOfItem(atPath:url.path)
        guard info[.type] as? FileAttributeType == .typeRegular,
              let mode = info[.posixPermissions] as? NSNumber, mode.intValue & 0o077 == 0,
              (info[.ownerAccountID] as? NSNumber)?.uint32Value == getuid() else {
            throw Problem(L("error.authPermissions"))
        }
        var value = try String(contentsOf:url,encoding:.utf8)
        if value.last == "\n" { value.removeLast() }
        guard let colon = value.firstIndex(of:":"), colon != value.startIndex, value.index(after:colon) != value.endIndex,
              value.rangeOfCharacter(from:.controlCharacters) == nil else { throw Problem(L("error.authFormat")) }
        return (String(value[..<colon]),value)
    }

    func load() -> ([Profile], [String]) {
        var items:[Profile] = [], warnings:[String] = []
        do {
            let dirs = exists(root) ? try files.contentsOfDirectory(at: root, includingPropertiesForKeys: nil, options:.skipsHiddenFiles) : []
            for dir in dirs where UUID(uuidString: dir.lastPathComponent) != nil {
                do {
                    let t = try profile(dir.lastPathComponent)
                    items.append(t)
                } catch { warnings.append("\(dir.lastPathComponent.prefix(8)) · \(error.localizedDescription)") }
            }
        } catch { warnings.append(error.localizedDescription) }
        return (items.sorted { $0.name.localizedStandardCompare($1.name) == .orderedAscending },warnings)
    }
    func profile(_ id: String) throws -> Profile {
        let ref = Profile(id:id)
        guard ref.validID else { throw Problem(L("error.directory")) }
        let dir = folder(ref)
        guard try dir.resourceValues(forKeys:[.isSymbolicLinkKey]).isSymbolicLink != true else { throw Problem(L("error.symlink")) }
        let t = try JSONDecoder().decode(Profile.self, from: Data(contentsOf: dir.appendingPathComponent("profile.json")))
        guard t.id == id else { throw Problem(L("error.profile")) }
        return try t.checked(others: [], password: "", saved: t)
    }
}

extension Store {
    func launch(_ args: [String]) throws -> Output {
        // An isolated store must never control a job in the real user's launchd domain.
        if home.standardizedFileURL.path != files.homeDirectoryForCurrentUser.standardizedFileURL.path {
            if args.first == "print" { return Output(code:113,body:"") }
            throw Problem(L("error.sandbox"))
        }
        return try run("/bin/launchctl", args)
    }
    func isLoaded(_ t: Profile) throws -> Bool {
        let result = try job(t)
        if result.code == 0 { return true }
        if result.code == 113 || result.body.contains("Could not find service") { return false }
        throw Problem(L("error.process"))
    }
    func requireLaunch(_ args: [String]) throws {
        let r = try launch(args)
        if r.code != 0 { throw Problem(L("error.launchctl", args[0], String(r.body.clean.prefix(300)))) }
    }

    func job(_ t: Profile) throws -> Output { try launch(["print",domain+"/"+t.label]) }
    func snapshot(_ t: Profile) -> Snapshot {
        do {
            let job = try job(t)
            if job.code != 0 {
                if job.code == 113 || job.body.contains("Could not find service") { return Snapshot() }
                return Snapshot(state:.error,note:L("state.unreadable"))
            }
            guard let pid = job.body.captures(#"(?m)^\s*pid = (\d+)$"#)?.first else {
                return Snapshot(state:.retrying,note:L("state.waiting"),loaded:true)
            }
            let sockets = try run("/usr/sbin/lsof", ["-nP","-a","-p",pid,"-iTCP","-FpnT"]).body
            let log = readTail(logURL(t),limit:8192)
            let lines = log.split(separator:"\n").reversed()
            let last = lines.first { $0.contains("Connected (Latency") || $0.contains("Retrying in") || $0.contains("Connection error") || $0.contains("Disconnected") || $0.contains("Connecting to") }
            let latency = last.flatMap { String($0).captures(#"Connected \(Latency ([^\)]+)\)"#)?.first }
            let isBound = sockets.contains("n\(t.address)\nTST=LISTEN")
            let isUpstream = sockets.components(separatedBy:"\n").contains { $0.hasPrefix("n") && !$0.hasPrefix("n\(t.address)->") && $0.contains("->") }
            if isBound && isUpstream && sockets.contains("TST=ESTABLISHED") && (last == nil || latency != nil) {
                var short: String?
                if let latency {
                    if latency.hasSuffix("ms"), let value = Double(latency.dropLast(2)) { short = String(format:"%.0f ms",max(value,1)) }
                    else { short = latency }
                }
                return Snapshot(state:.connected,latency:short,loaded:true)
            }
            let issue = lines.first { $0.lowercased().contains("error") || $0.contains("failed") }
            return Snapshot(state:.retrying,note: issue.map{String($0.suffix(160))} ?? L("state.opening"), loaded:true)
        } catch { return Snapshot(state:.error,note:error.localizedDescription) }
    }

    func start(_ t: Profile) throws {
        guard files.isExecutableFile(atPath:chisel) else { throw Problem(L("error.missing", chisel)) }
        if try isLoaded(t) { return }
        guard portFree(t.local) else { throw Problem(L("error.occupied", t.local)) }
        guard exists(plist(t)) else { throw Problem(L("error.launchFile")) }
        try requireLaunch(["bootstrap",domain,plist(t).path])
    }
    func stop(_ t: Profile) throws {
        guard try isLoaded(t) else { return }
        try requireLaunch(["bootout",domain+"/"+t.label])
        for _ in 0..<35 {
            if try !isLoaded(t) { return }
            Thread.sleep(forTimeInterval:0.08)
        }
        throw Problem(L("error.timeout"))
    }
    func restart(_ t: Profile) throws {
        try stop(t)
        for _ in 0..<30 {
            if portFree(t.local) { break }
            Thread.sleep(forTimeInterval:0.08)
        }
        try start(t)
    }

    func write(_ data: Data, to url: URL) throws {
        try data.write(to:url,options:.atomic)
        try files.setAttributes([.posixPermissions:0o600],ofItemAtPath:url.path)
    }
    func mkdir(_ url: URL) throws {
        try files.createDirectory(at:url,withIntermediateDirectories:true,attributes:[.posixPermissions:0o700])
    }
    func removeIfPresent(_ u: URL) throws {
        if exists(u) { try files.removeItem(at:u) }
    }
    func plistData(_ object: [String:Any]) throws -> Data {
        try PropertyListSerialization.data(fromPropertyList:object,format:.xml,options:0)
    }
    func jobData(_ t: Profile) throws -> Data {
        try plistData(["Label":t.label, "ProgramArguments":[executable.path,"--worker",t.id],
                       "RunAtLoad":true, "KeepAlive":true, "ProcessType":"Background",
                       "ThrottleInterval":12,"Umask":0o077,
                       "StandardOutPath":logURL(t).path,"StandardErrorPath":logURL(t).path])
    }
    func setAppLogin(_ on: Bool) throws {
        guard on else { try removeIfPresent(appLogin); return }
        try mkdir(agents)
        let path = executable.deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent().path
        try write(plistData(["Label":appID, "ProgramArguments":["/usr/bin/open","-gj",path],
                             "RunAtLoad":true,"LimitLoadToSessionType":"Aqua"]), to:appLogin)
    }

    // All edits run on the serial controller queue. Preserve the old files until the job loads.
    func save(_ draft: Profile, password: String, connect: Bool, editing: Profile?) throws {
        guard editing == nil || editing?.id == draft.id else { throw Problem(L("error.profile")) }
        let items = load().0
        let old = items.first { $0.id == draft.id }
        guard old == editing else { throw Problem(L("error.reopen")) }
        let t = try draft.checked(others:items,password:password,saved:old)
        let dir = folder(t), auth = authFile(t), json = metadata(t)
        let wasLive = try old.map { try isLoaded($0) } ?? false
        let reconnect = old.map { t.requiresReconnect(from:$0,password:password) } ?? false
        let restartJob = wasLive && reconnect
        if !(wasLive && old?.local == t.local) && !portFree(t.local) {
            throw Problem(L("error.busy", t.local))
        }
        if old == nil && (exists(dir) || exists(plist(t))) { throw Problem(L("error.exists")) }
        if !t.user.isEmpty && password.isEmpty {
            guard try credential(t).user == t.user else { throw Problem(L("error.reenter")) }
        }
        if old == t && password.isEmpty { return }
        if let old, !reconnect && old.login == t.login {
            try write(JSONEncoder().encode(t),to:json)
            return
        }
        let paths = Set([auth,json,plist(t),old.map(plist) ?? plist(t)])
        var before:[URL:Data] = [:]
        for url in paths where exists(url) { before[url] = try Data(contentsOf:url) }
        let jobFile = try jobData(t)
        let config = try JSONEncoder().encode(t)
        try mkdir(agents)
        if restartJob, let old { try stop(old) }
        do {
            try mkdir(dir)
            if !exists(logURL(t)) { try write(Data(),to:logURL(t)) }
            if t.user.isEmpty { try removeIfPresent(auth) }
            else if !password.isEmpty { try write(Data("\(t.user):\(password)".utf8),to:auth) }
            try write(config,to:json)
            if let old, plist(old) != plist(t) { try removeIfPresent(plist(old)) }
            try write(jobFile,to:plist(t))
            if restartJob || (connect && !wasLive) {
                for _ in 0..<20 {
                    if portFree(t.local) { break }
                    Thread.sleep(forTimeInterval:0.08)
                }
                try start(t)
            }
        } catch let original {
            do {
                for url in paths {
                    if let data = before[url] { try write(data,to:url) }
                    else { try removeIfPresent(url) }
                }
                if old == nil { try removeIfPresent(dir) }
                if restartJob, let old { try start(old) }
            } catch { throw Problem(L("error.rollback", original.localizedDescription, error.localizedDescription)) }
            throw original
        }
    }
    func delete(_ t: Profile) throws {
        guard try profile(t.id) == t else { throw Problem(L("error.changed")) }
        try stop(t)
        try removeIfPresent(plist(t))
        for file in [authFile(t), logURL(t), metadata(t)] { try removeIfPresent(file) }
        // Never delete unrelated files placed in a tunnel directory.
        if try files.contentsOfDirectory(atPath:folder(t).path).isEmpty { try files.removeItem(at:folder(t)) }
    }
    func worker(_ id: String) throws {
        let t = try profile(id)
        unsetenv("AUTH")
        if !t.user.isEmpty {
            let auth = try credential(t)
            guard auth.user == t.user else { throw Problem(L("error.authMismatch")) }
            setenv("AUTH",auth.value,1)
        }
        let args: [UnsafeMutablePointer<CChar>?] = ([chisel]+t.arguments).map { strdup($0) } + [nil]
        args.withUnsafeBufferPointer { ptr in _ = execv(chisel,ptr.baseAddress!) }
        throw Problem(L("error.start", chisel))
    }

    func control(_ id: String, action: String) throws -> Int32 {
        let t = try profile(id)
        switch action {
        case "run": try worker(id)
        case "start": try start(t)
        case "stop": try stop(t)
        case "restart": try restart(t)
        case "status":
            let s = snapshot(t)
            print("\(t.name) · \(s.state.displayName()) · \(t.address)")
            return s.state == .connected ? 0 : 1
        default: throw Problem(L("cli.help"))
        }
        return 0
    }
}
