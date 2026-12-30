import Foundation

func testProfiles(_ home: URL) throws {
    let store = Store(home:home)
    func rejects(_ action: () throws -> Void) {
        do { try action(); fatalError("Unexpected success") } catch {}
    }

    var ports = [String]()
    for _ in 0..<40 where ports.count < 3 {
        let port = String(Int.random(in:41000...61000))
        if !ports.contains(port) && portFree(port) { ports.append(port) }
    }
    guard ports.count == 3 else { throw Problem("Unable to allocate loopback ports") }
    let pin = Data(repeating:1,count:32).base64EncodedString()
    let first = Profile(name:"Alpha",server:"https://one.example",local:ports[0],port:"9000",
                        user:"alice",fingerprint:pin)
    let second = Profile(name:"Beta",server:"https://two.example",local:ports[1],port:"9000",
                         user:"bob",fingerprint:pin,login:false)
    let secret = "test:with:colons"
    for t in [first,second] {
        try store.save(t,password:secret,connect:false,editing:nil)
        let folder = store.root.appendingPathComponent(t.id)
        let plist = (t.login ? store.agents : folder).appendingPathComponent(t.label + ".plist")
        precondition(t.validID && t.label == "net.myones.chisel.tunnel." + t.id)
        precondition(store.folder(t).path == folder.path && store.plist(t).path == plist.path)
        let job = try PropertyListSerialization.propertyList(from:Data(contentsOf:plist),format:nil) as! [String:Any]
        precondition(job["Label"] as? String == t.label)
        precondition(job["ProgramArguments"] as? [String] == [store.executable.path,"--worker",t.id])
        precondition(job["StandardErrorPath"] as? String == store.logURL(t).path)
        let info = try store.credential(t)
        precondition(info.user == t.user && info.value == t.user + ":" + secret)
    }
    precondition(store.load().0 == [first,second] && store.load().1.isEmpty)
    for id in ["", "..", "../outside", "site-name", "AABBCCDD-AAAA-BBBB-CCCC-0123456789AB"] {
        var bad = first
        bad.id = id
        precondition(!bad.validID)
        rejects { _ = try store.profile(id) }
        rejects { try store.delete(bad) }
        rejects { try store.save(bad,password:secret,connect:false,editing:nil) }
    }
    rejects { try store.save(second,password:"",connect:false,editing:first) }
    var edited = first
    edited.name = "beta"
    rejects { try store.save(edited,password:"",connect:false,editing:first) }
    edited.name = "Updated"
    precondition(!edited.requiresReconnect(from:first,password:""))
    edited.login = false
    edited.rules[0].local = ports[2]
    precondition(edited.requiresReconnect(from:first,password:""))
    let originalAuth = Data((first.user + ":" + secret + "\n").utf8)
    try store.write(originalAuth,to:store.authFile(first))
    try store.save(edited,password:"",connect:false,editing:first)
    precondition(!store.exists(store.plist(first)) && store.exists(store.plist(edited)))
    let saved = try store.profile(first.id)
    let retained = try Data(contentsOf:store.authFile(saved))
    precondition(saved == edited && retained == originalAuth)
    var changed = saved
    changed.fingerprint = Data(repeating:2,count:32).base64EncodedString()
    rejects { try store.save(changed,password:"",connect:false,editing:saved) }
    // The isolated store rejects launchd requests. Verify that a failed start
    // restores both the previous profile and the exact credential file.
    rejects { try store.save(changed,password:"replacement",connect:true,editing:saved) }
    let restored = try store.profile(saved.id)
    let auth = try Data(contentsOf:store.authFile(saved))
    precondition(restored == saved && auth == originalAuth)
    try store.save(changed,password:"replacement",connect:false,editing:saved)
    let reloaded = try store.profile(changed.id)
    precondition(reloaded == changed)
    rejects { try store.delete(saved) }
    let extra = store.folder(changed).appendingPathComponent("unrelated")
    try store.write(Data(),to:extra)
    try store.delete(changed)
    precondition(store.exists(extra) && store.load().0 == [second])
    try store.delete(second)
    for t in [changed,second] {
        for url in [store.plist(t),store.metadata(t),store.authFile(t),store.logURL(t)] {
            precondition(!store.exists(url))
        }
    }
    print("PASS: UUID profiles, independent jobs, credential retention, rollback and deletion")
}
