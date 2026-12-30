import Foundation
import Darwin

@main struct Loopback {
    static func main() throws {
        umask(0o077)
        let args = CommandLine.arguments
        let store=Store(executable: URL(fileURLWithPath:args[1]))
        guard let token=readLine() else { throw Problem("missing fixture") }
        var t=Profile(name:"Loopback \(UUID().uuidString.prefix(6))",server:args[2],local:args[3],port:args[4],login:false)
        var setup=ServerSetup(t)
        setup.listen=args[5]
        setup.bind="127.0.0.1"
        let imported = try setup.parse(token)
        let secret = imported.password
        t.user = imported.user
        t.fingerprint = imported.fingerprint
        let id = t.id
        func check(_ expected:Profile) throws {
            for _ in 0..<50 {
                let state = store.snapshot(expected)
                if state.state == .connected {
                    let test = try run("/usr/bin/curl",["--noproxy","*","--max-time","3","-fsS","http://\(expected.rules[0].address)/health"])
                    if test.code == 0 && test.body == "loopback-ok" {
                        print("Forwarded",expected.rules[0].address,state.state.rawValue,state.latency ?? "")
                        return
                    }
                }
                Thread.sleep(forTimeInterval:0.12)
            }
            let snapshot = store.snapshot(expected)
            throw Problem("status \(snapshot.state.rawValue) \(snapshot.note.prefix(100))")
        }
        defer {
            if let item = try? store.profile(id) { try? store.delete(item) }
        }
        try store.save(t,password:secret,connect:true,editing:nil)
        try check(t)
        let original = t
        let pid = try store.job(t).body.captures(#"(?m)^\s*pid = (\d+)$"#)?.first
        t.name += " updated"
        try store.save(t,password:"",connect:false,editing:original)
        let renamed = t
        t.login = true
        try store.save(t,password:"",connect:false,editing:renamed)
        let after = try store.job(t).body.captures(#"(?m)^\s*pid = (\d+)$"#)?.first
        guard pid != nil && pid == after && store.exists(store.plist(t)) else {
            throw Problem("name/login edit disrupted an existing connection")
        }
        try check(t)
        let previous = t
        t.rules[0].local=args[6]
        try store.save(t,password:"",connect:false,editing:previous)
        guard portFree(previous.rules[0].local), store.exists(store.plist(t)) else {throw Problem("port or job not updated")}
        try check(t)
        try store.stop(t)
        guard store.snapshot(t).state == .stopped, portFree(t.rules[0].local) else {throw Problem("couldn't stop")}
        try store.start(t)
        try check(t)
        try store.restart(t)
        try check(t)
        try store.delete(t)
        guard !store.exists(store.folder(t)), !store.exists(store.plist(t)), portFree(t.rules[0].local) else {throw Problem("cleanup failed")}
        print("PASS: installer credential import, authenticated TCP, fingerprint, live edit, autostart, start/stop/restart, delete")
    }
}
