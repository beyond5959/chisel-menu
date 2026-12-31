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

enum AppIdentity {
    static let namespace = "net.three2four1"
    static let bundleID = namespace + ".chisel-menu"
}

struct Profile: Codable, Identifiable, Equatable {
    static let defaultRemotePort = "9000"
    static func newTunnel() -> Self { Profile(port:defaultRemotePort) }

    var id: String
    var name: String
    var server: String
    var rules: [ForwardRule]
    var user: String
    var fingerprint: String
    var login: Bool
    var options = ClientOptions()
    var http = HTTPOptions()

    init(id: String = UUID().uuidString.lowercased(), name: String = "", server: String = "",
         local: String = "", target: String = "127.0.0.1", port: String = "",
         user: String = "", fingerprint: String = "", login: Bool = true) {
        self.id = id
        self.name = name
        self.server = server
        self.rules = [ForwardRule(id:UUID(uuidString:id) ?? UUID(),local:local,target:target,port:port)]
        self.user = user
        self.fingerprint = fingerprint
        self.login = login
    }

    var customPorts: Set<UUID> { Set(rules.filter(\.hasCustomLocalPort).map(\.id)) }

    func resolvedPorts(customLocal: Set<UUID>) -> Profile {
        var result = self
        for i in rules.indices {
            let rule = rules[i]
            if !rule.kind.stdio && !rule.kind.socks && !customLocal.contains(rule.id) {
                result.rules[i].local = rule.port.clean
            }
        }
        return result
    }

    var validID: Bool { UUID(uuidString:id)?.uuidString.lowercased() == id }
    var label: String { AppIdentity.namespace + ".chisel.tunnel." + id }
    var foreground: Bool { rules.contains { $0.kind.stdio } }
    var listeners: [Listener] { rules.filter { !$0.reverse }.flatMap(\.listeners) }
    var summary: String {
        if rules.count == 1, let r = rules.first { return (r.reverse ? "R:" : "") + r.address + " · " + r.kind.title }
        return L("rule.count",String(rules.count))
    }
    func needsPassword(from old: Profile) -> Bool {
        old.user != user.clean || old.server != server.clean || old.fingerprint != fingerprint.clean ||
            old.options.skipVerify != options.skipVerify || old.options.ca != options.ca ||
            old.options.sni != options.sni || old.options.hostname != options.hostname
    }
    func requiresReconnect(from old: Profile, password: String) -> Bool {
        arguments != old.arguments || options.environment != old.options.environment || user != old.user || !password.isEmpty
    }
    var arguments: [String] {
        var a = ["client"] + options.arguments
        if !fingerprint.isEmpty { a += ["--fingerprint",fingerprint] }
        if !http.proxy.isEmpty { a += ["--proxy",http.proxy] }
        for header in http.lines { a += ["--header",header] }
        // Chisel converts HTTP(S) to WS(S) internally and prepends http://
        // to anything that doesn't start with "http", including ws:// URLs.
        let url = server.hasPrefix("ws") ? "http" + server.dropFirst(2) : server
        a.append(url + (http.query.isEmpty ? "" : "?" + http.query))
        return a + rules.map(\.mapping)
    }

    func conflict(in others: [Profile]) -> (Listener,Profile)? {
        for other in others where other.id != id {
            for socket in listeners where other.listeners.contains(where:socket.overlaps) { return (socket,other) }
        }
        return nil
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

    static func validFingerprint(_ value: String) -> Bool {
        guard let data = Data(base64Encoded:value), data.count == 32 else { return false }
        return data.base64EncodedString() == value
    }

    func checked(others: [Profile], password: String, saved: Profile?) throws -> Profile {
        var t = self
        t.name = name.clean
        t.server = server.clean
        t.user = user.clean
        t.fingerprint = fingerprint.clean
        guard t.validID else { throw Problem(L("error.id")) }
        guard (1...56).contains(t.name.count), t.name.rangeOfCharacter(from:.controlCharacters) == nil else {
            throw Problem(L("error.name"))
        }
        guard let u = URLComponents(string:t.server), let scheme = u.scheme,
              ["https","http","ws","wss"].contains(scheme), let host = u.host,
              Host.valid(Host.unbracket(host)), u.user == nil, u.password == nil,
              u.fragment == nil, u.query == nil, u.port.map({ (1...65535).contains($0) }) ?? true,
              t.server.range(of:#"[\s\\]|:(/|$)(?!/)"#,options:.regularExpression) == nil,
              t.server.rangeOfCharacter(from:.controlCharacters) == nil, u.url != nil else {
            throw Problem(L("error.url"))
        }
        t.options = try options.checked(tls:scheme == "https" || scheme == "wss")
        t.http = try http.checked()
        t.rules = try ForwardRule.checked(rules)
        if foreground { t.login = false }
        if let (socket,other) = t.conflict(in:others) {
            throw Problem(L("ports.conflict",socket.description,other.name))
        }
        if others.contains(where: { $0.id != id && $0.name.caseInsensitiveCompare(t.name) == .orderedSame }) {
            throw Problem(L("error.duplicateName"))
        }
        if !t.fingerprint.isEmpty {
            guard Self.validFingerprint(t.fingerprint) ||
                    t.fingerprint.range(of:#"^(?:[a-f0-9]{2}:){15}[a-f0-9]{2}$"#,options:.regularExpression) != nil else {
                throw Problem(L("error.pin"))
            }
        } else if (scheme == "http" || scheme == "ws") && !t.options.allowUnpinned {
            throw Problem(L("error.pinRequired"))
        }
        guard !t.user.contains(":"), t.user.rangeOfCharacter(from:.whitespacesAndNewlines) == nil,
              t.user.rangeOfCharacter(from:.controlCharacters) == nil, password.rangeOfCharacter(from:.controlCharacters) == nil else {
            throw Problem(L("error.credentials"))
        }
        if t.user.isEmpty && !password.isEmpty { throw Problem(L("error.user")) }
        if !t.user.isEmpty && password.isEmpty {
            guard let old = saved, !t.needsPassword(from:old) else { throw Problem(L("error.password")) }
        }
        return t
    }
}

// Use a separate disk representation so in-memory profiles remain ordinary
// Codable values. Old records have no rules key and retain their UUID and job.
private struct ProfileRecord: Codable {
    var profile: Profile
    let hasHTTP: Bool
    enum Keys: String, CodingKey { case rules, hasHTTP, id, name, server, local, target, port, user, fingerprint, login }

    init(_ p: Profile) {
        profile = p
        hasHTTP = p.http != HTTPOptions()
        profile.http = HTTPOptions()
    }

    func encode(to encoder: Encoder) throws {
        try profile.encode(to:encoder)
        var c = encoder.container(keyedBy:Keys.self)
        try c.encode(hasHTTP,forKey:.hasHTTP)
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy:Keys.self)
        if c.contains(.rules) {
            profile = try Profile(from:decoder)
            hasHTTP = try c.decode(Bool.self,forKey:.hasHTTP)
        } else {
            func get(_ key: Keys) throws -> String { try c.decode(String.self,forKey:key) }
            profile = try Profile(id:get(.id),name:get(.name),server:get(.server),local:get(.local),
                                  target:get(.target),port:get(.port),user:get(.user),fingerprint:get(.fingerprint),
                                  login:c.decode(Bool.self,forKey:.login))
            hasHTTP = false
        }
    }
}

enum TunnelState: String {
    case connected, retrying, stopped, error, foreground

    func displayName(in language: AppLanguage = .selected()) -> String {
        switch self {
        case .foreground: return language.text("state.foreground")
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
    Listener(host:"127.0.0.1",port:value,transport:.tcp).available()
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
    let appID = AppIdentity.bundleID
    var agents: URL { home.appendingPathComponent("Library/LaunchAgents") }
    var root: URL { home.appendingPathComponent("Library/Application Support/ChiselMenu/Tunnels") }
    private var loginArguments: [String] {
        let app = executable.deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
        return ["/usr/bin/open","-gj",app.path]
    }
    var appLogin: URL { agent(in:agents,label:appID,arguments:loginArguments) }
    var chisel: String { home.appendingPathComponent(".local/bin/chisel").path }
    init(home: URL = FileManager.default.homeDirectoryForCurrentUser,
         executable: URL = Bundle.main.executableURL!) {
        self.home = home
        self.executable = executable
    }
    func folder(_ t: Profile) -> URL { root.appendingPathComponent(t.id) }
    func logURL(_ t: Profile) -> URL { folder(t).appendingPathComponent("client.log") }
    // Installed jobs keep their launchd label while connected. Recognize an
    // older namespace only for this exact application and worker invocation.
    private func agent(in directory: URL, label: String, arguments: [String]) -> URL {
        let current = directory.appendingPathComponent(label + ".plist")
        guard !exists(current), let names = try? files.contentsOfDirectory(atPath:directory.path) else { return current }
        let suffix = label.dropFirst(AppIdentity.namespace.count) + ".plist"
        for name in names where name.hasPrefix("net.") && name.hasSuffix(suffix) {
            let url = directory.appendingPathComponent(name)
            guard (try? checkPrivate(url)) != nil, let data = try? Data(contentsOf:url),
                  let job = try? PropertyListSerialization.propertyList(from:data,format:nil) as? [String:Any],
                  job["Label"] as? String == url.deletingPathExtension().lastPathComponent,
                  job["ProgramArguments"] as? [String] == arguments else { continue }
            return url
        }
        return current
    }
    func plist(_ t: Profile) -> URL {
        agent(in:t.login ? agents : folder(t),label:t.label,arguments:[executable.path,"--worker",t.id])
    }
    func service(_ t: Profile) -> String {
        domain + "/" + plist(t).deletingPathExtension().lastPathComponent
    }
    func metadata(_ t: Profile) -> URL { folder(t).appendingPathComponent("profile.json") }
    func authFile(_ t: Profile) -> URL { folder(t).appendingPathComponent("client.auth") }
    func httpFile(_ t: Profile) -> URL { folder(t).appendingPathComponent("client.http") }
    func pidFile(_ t: Profile) -> URL { folder(t).appendingPathComponent("chisel.pid") }
    func exists(_ u: URL) -> Bool { files.fileExists(atPath: u.path) }

    private func checkPrivate(_ url: URL) throws {
        let info = try files.attributesOfItem(atPath:url.path)
        guard info[.type] as? FileAttributeType == .typeRegular,
              let mode = info[.posixPermissions] as? NSNumber, mode.intValue & 0o077 == 0,
              (info[.ownerAccountID] as? NSNumber)?.uint32Value == getuid() else {
            throw Problem(L("error.authPermissions"))
        }
    }
    func credential(_ t: Profile) throws -> (user:String, value:String) {
        let url = authFile(t)
        try checkPrivate(url)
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
        let record = try JSONDecoder().decode(ProfileRecord.self,from:Data(contentsOf:metadata(ref)))
        var t = record.profile
        guard t.id == id else { throw Problem(L("error.profile")) }
        if record.hasHTTP {
            try checkPrivate(httpFile(t))
            t.http = try JSONDecoder().decode(HTTPOptions.self,from:Data(contentsOf:httpFile(t)))
        }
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

    func job(_ t: Profile) throws -> Output { try launch(["print",service(t)]) }
    func snapshot(_ t: Profile) -> Snapshot {
        if t.foreground { return Snapshot(state:.foreground,note:L("rule.foreground")) }
        do {
            let job = try job(t)
            if job.code != 0 {
                if job.code == 113 || job.body.contains("Could not find service") { return Snapshot() }
                return Snapshot(state:.error,note:L("state.unreadable"))
            }
            guard let pid = job.body.captures(#"(?m)^\s*pid = (\d+)$"#)?.first else {
                if t.options.limited && job.body.contains("last exit code") {
                    return Snapshot(state:.error,note:L("state.exited"))
                }
                return Snapshot(state:.retrying,note:L("state.waiting"),loaded:true)
            }
            let sockets = try run("/usr/sbin/lsof", ["-nP","-a","-p",pid,"-i","-FfpPnT"]).body
            var status = Snapshot.running(t,sockets:sockets,log:readTail(logURL(t),limit:16384))
            status.note = t.displayLog(status.note)
            return status
        } catch { return Snapshot(state:.error,note:error.localizedDescription) }
    }

    func start(_ t: Profile) throws {
        guard !t.foreground else { throw Problem(L("rule.foreground")) }
        try checkExecutable(t)
        if try isLoaded(t) {
            if t.options.limited { try requireLaunch(["kickstart",service(t)]) }
            return
        }
        if let busy = t.listeners.first(where:{ !$0.available() }) { throw Problem(L("error.occupied",busy.description)) }
        guard exists(plist(t)) else { throw Problem(L("error.launchFile")) }
        try requireLaunch(["bootstrap",domain,plist(t).path])
    }
    func checkExecutable(_ t: Profile) throws {
        guard files.isExecutableFile(atPath:chisel) else { throw Problem(L("error.missing",chisel)) }
        for path in [t.options.ca,t.options.cert,t.options.key] where !path.isEmpty {
            var dir: ObjCBool = false
            guard files.fileExists(atPath:path,isDirectory:&dir), !dir.boolValue, files.isReadableFile(atPath:path) else {
                throw Problem(L("error.missing",path))
            }
        }
    }
    enum ClientSignal: String { case retry = "SIGHUP", stats = "SIGUSR2" }
    func signal(_ t: Profile, _ signal: ClientSignal) throws {
        try requireLaunch(["kill",signal.rawValue,service(t)])
    }
    func foregroundCommand(_ t: Profile) -> String {
        let quoted = executable.path.replacingOccurrences(of:"'",with:"'\\''")
        return "'\(quoted)' --tunnel \(t.id) run"
    }
    func stop(_ t: Profile) throws {
        guard try isLoaded(t) else { return }
        try requireLaunch(["bootout",service(t)])
        for _ in 0..<35 {
            if try !isLoaded(t) { return }
            Thread.sleep(forTimeInterval:0.08)
        }
        throw Problem(L("error.timeout"))
    }
    func restart(_ t: Profile) throws {
        try stop(t)
        for _ in 0..<30 {
            if t.listeners.allSatisfy({ $0.available() }) { break }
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
    func jobData(_ t: Profile, label: String? = nil) throws -> Data {
        try plistData(["Label":label ?? t.label, "ProgramArguments":[executable.path,"--worker",t.id],
                       "RunAtLoad":true, "KeepAlive": !t.options.limited, "ProcessType":"Background",
                       "ThrottleInterval":12,"Umask":0o077,
                       "StandardOutPath":logURL(t).path,"StandardErrorPath":logURL(t).path])
    }
    func setAppLogin(_ on: Bool) throws {
        let previous = appLogin
        guard on else { try removeIfPresent(previous); return }
        try mkdir(agents)
        let current = agents.appendingPathComponent(appID + ".plist")
        try write(plistData(["Label":appID, "ProgramArguments":loginArguments,
                             "RunAtLoad":true,"LimitLoadToSessionType":"Aqua"]), to:current)
        if previous != current { try removeIfPresent(previous) }
    }

    // All edits run on the serial controller queue. Preserve the old files until the job loads.
    func save(_ draft: Profile, password: String, connect: Bool, editing: Profile?) throws {
        guard editing == nil || editing?.id == draft.id else { throw Problem(L("error.profile")) }
        let items = load().0
        let old = items.first { $0.id == draft.id }
        guard old == editing else { throw Problem(L("error.reopen")) }
        let t = try draft.checked(others:items,password:password,saved:old)
        let dir = folder(t), auth = authFile(t), json = metadata(t)
        let loaded = try old.map { try isLoaded($0) } ?? false
        let wasLive = loaded && (old.map { !$0.options.limited || snapshot($0).loaded } ?? false)
        let reconnect = old.map { t.requiresReconnect(from:$0,password:password) } ?? false
        let replaceJob = loaded && reconnect
        if connect && t.foreground { throw Problem(L("rule.foreground")) }
        if let busy = t.listeners.first(where: { socket in
            !(wasLive && old?.listeners.contains(where:socket.overlaps) == true) && !socket.available()
        }) { throw Problem(L("error.busy",busy.description)) }
        if old == nil && (exists(dir) || exists(plist(t))) { throw Problem(L("error.exists")) }
        if !t.user.isEmpty && password.isEmpty {
            guard try credential(t).user == t.user else { throw Problem(L("error.reenter")) }
        }
        if old == t && password.isEmpty { return }
        if let old, !reconnect && old.login == t.login && old.http == t.http {
            try write(JSONEncoder().encode(ProfileRecord(t)),to:json)
            return
        }
        // A login-only edit moves the plist without replacing the running job.
        // New and re-created jobs use the current namespace.
        let previous = old.map(plist)
        let keepLabel = loaded && !replaceJob
        let label = keepLabel ? (previous?.deletingPathExtension().lastPathComponent ?? t.label) : t.label
        let destination = (t.login ? agents : dir).appendingPathComponent(label + ".plist")
        let paths = Set([auth,json,httpFile(t),destination,previous ?? destination])
        var before:[URL:Data] = [:]
        for url in paths where exists(url) { before[url] = try Data(contentsOf:url) }
        let jobFile = try jobData(t,label:label)
        let record = ProfileRecord(t)
        let config = try JSONEncoder().encode(record)
        try mkdir(agents)
        if replaceJob, let old { try stop(old) }
        do {
            try mkdir(dir)
            if !exists(logURL(t)) { try write(Data(),to:logURL(t)) }
            if t.user.isEmpty { try removeIfPresent(auth) }
            else if !password.isEmpty { try write(Data("\(t.user):\(password)".utf8),to:auth) }
            if record.hasHTTP { try write(JSONEncoder().encode(t.http),to:httpFile(t)) }
            else { try removeIfPresent(httpFile(t)) }
            try write(config,to:json)
            if let previous, previous != destination { try removeIfPresent(previous) }
            if t.foreground { try removeIfPresent(destination) }
            else { try write(jobFile,to:destination) }
            if !t.foreground && ((replaceJob && wasLive) || (connect && !wasLive)) {
                for _ in 0..<20 {
                    if t.listeners.allSatisfy({ $0.available() }) { break }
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
                if replaceJob && wasLive, let old { try start(old) }
            } catch { throw Problem(L("error.rollback", original.localizedDescription, error.localizedDescription)) }
            throw original
        }
    }
    func delete(_ t: Profile) throws {
        guard try profile(t.id) == t else { throw Problem(L("error.changed")) }
        try stop(t)
        try removeIfPresent(plist(t))
        for file in [authFile(t), httpFile(t), pidFile(t), logURL(t), metadata(t)] { try removeIfPresent(file) }
        // Never delete unrelated files placed in a tunnel directory.
        if try files.contentsOfDirectory(atPath:folder(t).path).isEmpty { try files.removeItem(at:folder(t)) }
    }
    func worker(_ id: String, foreground: Bool = false) throws {
        let t = try profile(id)
        guard foreground || !t.foreground else { throw Problem(L("rule.foreground")) }
        try checkExecutable(t)
        if t.options.pid {
            guard chdir(folder(t).path) == 0 else { throw Problem(L("error.directory")) }
            if exists(pidFile(t)) { try checkPrivate(pidFile(t)) }
        }
        for variable in ClientVariable.allCases {
            if let value = t.options.environment[variable.key] { setenv(variable.key,value,1) }
        }
        unsetenv("AUTH")
        if !t.user.isEmpty {
            let auth = try credential(t)
            guard auth.user == t.user else { throw Problem(L("error.authMismatch")) }
            setenv("AUTH",auth.value,1)
        }
        let args: [UnsafeMutablePointer<CChar>?] = ([chisel]+t.arguments).map { strdup($0) } + [nil]
        defer { for arg in args { free(arg) } }
        args.withUnsafeBufferPointer { ptr in _ = execv(chisel,ptr.baseAddress!) }
        throw Problem(L("error.start", chisel))
    }

    func control(_ id: String, action: String) throws -> Int32 {
        let t = try profile(id)
        switch action {
        case "run": try worker(id,foreground:true)
        case "stats": try signal(t,.stats)
        case "retry": try signal(t,.retry)
        case "start": try start(t)
        case "stop": try stop(t)
        case "restart": try restart(t)
        case "status":
            let s = snapshot(t)
            print("\(t.name) · \(s.state.displayName()) · \(t.summary)")
            return s.state == .connected ? 0 : 1
        default: throw Problem(L("cli.help"))
        }
        return 0
    }
}
