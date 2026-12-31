import Foundation

func testProfiles(_ home: URL) throws {
    let store = Store(home:home)
    let info = try Data(contentsOf:URL(fileURLWithPath:"Info.plist"))
    let bundle = try PropertyListSerialization.propertyList(from:info,format:nil) as! [String:Any]
    precondition(store.appID == "net.three2four1.chisel-menu" && bundle["CFBundleIdentifier"] as? String == store.appID)
    try testAgentLabels(Store(home:home.appendingPathComponent("agent-tests")))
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
        precondition(t.validID && t.label == "net.three2four1.chisel.tunnel." + t.id)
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

// Model an in-place upgrade without ever loading or stopping a real service.
private func testAgentLabels(_ store: Store) throws {
    func moveJob(_ url: URL, to label: String) throws -> URL {
        let data = try Data(contentsOf:url)
        var job = try PropertyListSerialization.propertyList(from:data,format:nil) as! [String:Any]
        job["Label"] = label
        let legacy = url.deletingLastPathComponent().appendingPathComponent(label + ".plist")
        try store.write(store.plistData(job),to:legacy)
        try store.removeIfPresent(url)
        return legacy
    }
    try store.setAppLogin(true)
    let current = store.appLogin
    precondition(current.lastPathComponent == store.appID + ".plist")
    let prior = try moveJob(current,to:"net.previous.chisel-menu")
    precondition(store.appLogin == prior)
    try store.setAppLogin(false)
    precondition(!store.exists(prior))
    try store.setAppLogin(true)
    precondition(store.exists(current))

    let t = Profile(name:"Example",server:"https://example.test",local:"9100",port:"80")
    let label = "net.previous.chisel.tunnel." + t.id
    let canonical = store.plist(t)
    try store.write(store.jobData(t),to:canonical)
    let previous = try moveJob(canonical,to:label)
    precondition(store.plist(t) == previous && store.service(t) == store.domain + "/" + label)
    let other = Store(home:store.home,executable:store.home.appendingPathComponent("other"))
    precondition(other.plist(t) == canonical)
    try store.write(store.jobData(t),to:canonical)
    precondition(store.plist(t) == canonical && store.service(t) == store.domain + "/" + t.label)
    try store.removeIfPresent(canonical)
    try store.write(store.jobData(t),to:previous)
    precondition(store.plist(t) == canonical)
    print("PASS: application identity, launch agent matching, namespace precedence and login toggle")
}
