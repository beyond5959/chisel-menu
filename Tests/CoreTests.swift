import Foundation
import Darwin
@main struct Tests {
    static func main() async throws {
        umask(0o077)
        let temp = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        let store = Store(home:temp)
        try store.mkdir(temp)
        defer { try? FileManager.default.removeItem(at:temp) }
        var t = Profile(name:"Development",server:"https://example.org:6443",local:"48918",port:"9000",user:"demo")
        for _ in 0..<8 where !portFree(t.local) { t.local=String(Int.random(in:46000...54000)) }
        guard portFree(t.local) else { throw Problem("Unable to bind loopback socket") }
        func mustFail(_ body: () throws -> Void) {
            do { try body(); fatalError("unexpected success") } catch {}
        }
        var draft = Profile.newTunnel()
        precondition(draft.name.isEmpty && draft.server.isEmpty && draft.port == "9000")
        draft.name = "TCP Demo"
        draft.server = "https://tunnel.example.com"
        draft.port = " " + draft.port + " "
        precondition(!draft.hasCustomLocalPort)
        let linked = try draft.resolvedPorts(customLocal:false).checked(others:[],password:"",saved:nil)
        precondition(linked.mapping == "127.0.0.1:9000:127.0.0.1:9000")
        precondition(linked.localConflict(in:[linked]) == nil && !linked.hasCustomLocalPort)
        let assigned = Profile(name:"Other", local:"9000")
        precondition(linked.localConflict(in:[assigned]) == assigned)
        mustFail { _ = try linked.checked(others:[assigned],password:"",saved:nil) }
        mustFail { _ = try draft.resolvedPorts(customLocal:true).checked(others:[],password:"",saved:nil) }
        draft.local = "19000"
        let custom = try draft.resolvedPorts(customLocal:true).checked(others:[assigned],password:"",saved:nil)
        precondition(custom.hasCustomLocalPort && custom.mapping == "127.0.0.1:19000:127.0.0.1:9000")
        precondition(!custom.resolvedPorts(customLocal:custom.hasCustomLocalPort).requiresReconnect(from:custom,password:""))
        precondition(custom.resolvedPorts(customLocal:false).requiresReconnect(from:custom,password:""))
        draft.port = "9100"
        precondition(draft.resolvedPorts(customLocal:false).local == "9100")
        precondition(draft.resolvedPorts(customLocal:true).local == "19000")
        var edited = linked
        edited.port = "9200"
        precondition(edited.resolvedPorts(customLocal:linked.hasCustomLocalPort).local == "9200")
        draft.target = "service.example"
        precondition(draft.resolvedPorts(customLocal:true).destination == "service.example:9100")
        var single = Profile(name:"Single",server:"https://gateway.example:6443",port:t.local)
        single = single.resolvedPorts(customLocal:false)
        try store.save(single,password:"",connect:false,editing:nil)
        let loaded = try store.profile(single.id)
        precondition(loaded == single && loaded.local == loaded.port && !loaded.hasCustomLocalPort)
        try store.delete(loaded)
        print("PASS: linked and custom ports, conflicts, editing, saved destination, save and reload")
        let another = Profile(name:"Conflict",local:t.local)
        mustFail { _ = try t.checked(others:[another],password:"example",saved:nil) }
        mustFail { _ = try t.checked(others:[],password:"",saved:nil) }
        for bad in ["socks://abc","https://usr:pass@abc","https://abc:70000","http://abc","https://abc?a=123","https://x x"] {
            var copy=t; copy.server=bad
            mustFail { _ = try copy.checked(others:[],password:"x",saved:nil) }
        }
        for bad in ["0","0123","65536","-1","22:80","65536","abc"] { precondition(Profile.portNumber(bad)==nil) }
        var bad=t; bad.target="example.org;echo hi"
        mustFail { _ = try bad.checked(others:[],password:"x",saved:nil) }
        let fake = "fixture-@a!_^%2tt"
        try store.save(t,password:fake,connect:false,editing:nil)
        let dir = store.folder(t), auth=dir.appendingPathComponent("client.auth")
        let metadata = try String(contentsOf:dir.appendingPathComponent("profile.json"),encoding:.utf8)
        let launch = try String(contentsOf:store.plist(t),encoding:.utf8)
        precondition(!launch.contains(fake) && !metadata.contains(fake))
        precondition(store.load().0 == [t])
        let attrs=try FileManager.default.attributesOfItem(atPath:auth.path)
        precondition((attrs[.posixPermissions] as? NSNumber)?.intValue == 0o600)
        precondition(t.arguments.last == "127.0.0.1:\(t.local):127.0.0.1:9000")
        let old = t
        t.login=false; t.name="Updated"
        try store.save(t,password:"",connect:false,editing:old)
        let unchanged = try String(contentsOf:auth,encoding:.utf8)
        precondition(unchanged == "demo:"+fake && !store.exists(store.plist(old)) && store.exists(store.plist(t)))
        var changed=t; changed.server="https://other.example.com"
        mustFail { try store.save(changed,password:"",connect:false,editing:t) }
        mustFail { try store.delete(old) }
        try store.delete(t)
        precondition(!store.exists(dir))
        try store.setAppLogin(true); precondition(store.exists(store.appLogin))
        try store.setAppLogin(false); precondition(!store.exists(store.appLogin))
        try testLocalization()
        await testUpdates()
        try await testInstaller(in:temp.appendingPathComponent("updates"))
        try testServerSetup()
        try testProfiles(temp.appendingPathComponent("profiles"))
        print("PASS: validation, protection, credential storage, create/edit/delete, login policies")
    }
}
