import Foundation

func testClient(_ home: URL) throws {
    let store = Store(home:home)
    func rejects(_ action: () throws -> Void) {
        do { try action(); fatalError("Unexpected success") } catch {}
    }
    var p = Profile(name:"Shared",server:"wss://[::1]:8443/path",local:"15000",port:"80")
    p.rules += [
        ForwardRule(kind:.udp,local:"15000",target:"::1",port:"53"),
        ForwardRule(kind:.socks,bind:"::1",local:"1080"),
        ForwardRule(kind:.udpsocks,local:"1081"),
        ForwardRule(kind:.tcp,reverse:true,local:"15000",target:"mac.test",port:"22"),
        ForwardRule(kind:.udp,reverse:true,local:"15000",port:"53"),
        ForwardRule(kind:.socks,reverse:true,local:"1080"),
        ForwardRule(kind:.udpsocks,reverse:true,local:"1081")
    ]
    p.options = ClientOptions(keepAlive:"0s",maxRetryCount:"0",minRetryInterval:"200ms",maxRetryInterval:"2m30s",
                              hostname:"origin.test:8443",sni:"front.test",ca:"/tmp/ca file",cert:"/tmp/cert",
                              key:"/tmp/key",pid:true,verbose:true)
    p.http = HTTPOptions(proxy:"socks5h://user:my%23pass@127.0.0.1:3128",
                         headers:"Foo: abc\nAuthorization: Bearer fixture",query:"token=private")
    let checked = try p.checked(others:[],password:"",saved:nil)
    precondition(p == checked && p.listeners.count == 5 && ServerSetup(p).issue == nil)
    let expected = ["client","--keepalive","0s","--max-retry-count","0","--min-retry-interval","200ms",
                    "--max-retry-interval","2m30s","--hostname","origin.test:8443","--sni","front.test",
                    "--tls-ca","/tmp/ca file","--tls-cert","/tmp/cert","--tls-key","/tmp/key","--pid","-v",
                    "--proxy",p.http.proxy,"--header","Foo: abc","--header","Authorization: Bearer fixture",
                    "https://[::1]:8443/path?token=private","127.0.0.1:15000:127.0.0.1:80",
                    "127.0.0.1:15000:[::1]:53/udp","[::1]:1080:socks","127.0.0.1:1081:udpsocks",
                    "R:127.0.0.1:15000:mac.test:22","R:127.0.0.1:15000:127.0.0.1:53/udp",
                    "R:127.0.0.1:1080:socks","R:127.0.0.1:1081:udpsocks"]
    precondition(p.arguments == expected)
    let job = try PropertyListSerialization.propertyList(from:store.jobData(p),format:nil) as! [String:Any]
    precondition(job["KeepAlive"] as? Bool == false)
    precondition(!store.foregroundCommand(p).contains("private"))
    precondition(!p.displayLog("Connecting via " + p.http.proxy).contains("my%23pass"))
    let history = Profile().displayLog("Connecting to wss://old.test:443/path?token=private via http://alice:oldPass@localhost:8080")
    precondition(!history.contains("private") && !history.contains("oldPass") && history.contains("old.test"))
    precondition(!p.displayLog("Authorization: Bearer fixture").contains("fixture"))
    var tls = p
    tls.options.ca = ""
    tls.options.skipVerify = true
    precondition(tls.arguments.contains("--tls-skip-verify") && tls.requiresReconnect(from:p,password:""))
    _ = try tls.checked(others:[],password:"",saved:nil)

    func invalid(_ change: (inout Profile) -> Void) {
        var copy = p
        change(&copy)
        rejects { _ = try copy.checked(others:[],password:"",saved:nil) }
    }
    invalid { $0.rules = [] }
    invalid { $0.rules.append(ForwardRule(kind:.udp,local:"1081",port:"80")) }
    invalid { $0.rules.append(ForwardRule(bind:"0.0.0.0",local:"15000",port:"90")) }
    invalid { $0.rules.append(ForwardRule(reverse:true,local:"15000",port:"90")) }
    invalid { $0.rules.append(ForwardRule(kind:.stdio,reverse:true,port:"22")) }
    invalid { $0.rules += [ForwardRule(kind:.stdio,port:"22"),ForwardRule(kind:.stdioSocks)] }
    invalid { $0.rules[0].bind = "stdio" }
    invalid { $0.rules[0].target = "[bad:host]" }
    invalid { $0.rules[0].local = "0" }
    invalid { $0.rules[0].target = "12" }
    invalid { $0.rules[0].target = "a:8000/udp" }
    invalid { $0.http.proxy = "file:///tmp/a" }
    invalid { $0.http.headers = "No colon" }
    invalid { $0.http.headers = "Foo: bad\rInjected: yes" }
    invalid { $0.options.skipVerify = true }
    invalid { $0.options.key = "" }
    invalid { $0.options.ca = "../test" }
    invalid { $0.options.hostname = "host/path" }
    invalid { $0.options.keepAlive = "0.5" }
    invalid { $0.options.minRetryInterval = "-1s" }
    invalid { $0.options.maxRetryInterval = "10000000000h" }
    invalid { $0.options.maxRetryCount = "-2" }
    invalid { $0.options.maxRetryCount = "3.0" }
    precondition(ClientOptions.duration("2h3m4s") == 7384)
    precondition(ClientOptions.duration("0.5ms") == 0.0005)
    invalid { $0.options.environment["DYLD_INSERT_LIBRARIES"] = "bad" }
    invalid { $0.options.environment["CHISEL_UDP_MAX_CONNS"] = "20s" }
    invalid { $0.options.environment["CHISEL_WS_TIMEOUT"] = "oops" }
    var tuned = p
    tuned.options.environment = ["CHISEL_UDP_MAX_CONNS":"20","CHISEL_WS_TIMEOUT":"1m"]
    _ = try tuned.checked(others:[],password:"",saved:nil)
    precondition(tuned.requiresReconnect(from:p,password:""))
    var http = Profile(name:"Opt in",server:"http://localhost",local:"49002",port:"9000")
    rejects { _ = try http.checked(others:[],password:"",saved:nil) }
    http.options.allowUnpinned = true
    _ = try http.checked(others:[],password:"",saved:nil)
    var other = Profile(name:"Another",local:"15000",port:"123")
    precondition(p.conflict(in:[other]) != nil)
    other.rules[0].reverse = true
    precondition(p.conflict(in:[other]) == nil)
    other.rules = [ForwardRule(kind:.udp,local:"1081",port:"80")]
    precondition(p.conflict(in:[other]) != nil)
    other.rules[0].bind = "127.0.0.2"
    precondition(p.conflict(in:[other]) == nil)
    print("PASS: multi-rule client flags, IPv6, TLS, validation and protocol-aware conflicts")

    var state = Profile(name:"Status",local:"9010",port:"80")
    state.rules.append(ForwardRule(kind:.udp,local:"9010",port:"53"))
    let upstream = "p123\nf4\nPTCP\nn127.0.0.1:49512->127.0.0.1:8080\nTST=ESTABLISHED\n"
    let listeners = "f5\nPTCP\nn127.0.0.1:9010\nTST=LISTEN\nf6\nPUDP\nn127.0.0.1:9010\n"
    let log = "client: Connected (Latency 1.45ms)"
    let status = Snapshot.running(state,sockets:upstream+listeners,log:log)
    precondition(status.state == .connected && status.latency == "1 ms")
    precondition(Snapshot.running(state,sockets:upstream,log:log).state == .error)
    precondition(Snapshot.running(state,sockets:upstream+listeners,log:log+"\nDisconnected").state == .retrying)
    state.rules = [ForwardRule(kind:.socks,reverse:true,local:"1080")]
    precondition(Snapshot.running(state,sockets:upstream,log:log).state == .connected)
    state.rules = [ForwardRule(kind:.udp,local:"9010",port:"53")]
    precondition(Snapshot.running(state,sockets:upstream+listeners,log:log).state == .connected)

    // Load an actual pre-rules record without rewriting, relabeling or
    // regenerating its credential. An isolated store cannot touch launchd.
    let port = (48000...49000).map(String.init).first(where:portFree)!
    let old = Profile(name:"Legacy",server:"https://old.test",local:port,target:"backend.test",port:"80",user:"alice")
    try store.mkdir(store.folder(old))
    let json = try JSONSerialization.data(withJSONObject:["id":old.id,"name":old.name,"server":old.server,"local":port,
        "target":"backend.test","port":"80","user":"alice","fingerprint":"","login":true] as [String:Any])
    try store.write(json,to:store.metadata(old))
    try store.write(Data("alice:fixture".utf8),to:store.authFile(old))
    let firstLoad = try store.profile(old.id)
    let untouched = try Data(contentsOf:store.metadata(old))
    precondition(firstLoad == old && store.load().0 == [old] && untouched == json)
    var upgraded = old
    upgraded.rules.append(ForwardRule(kind:.socks,reverse:true,local:"1080"))
    upgraded.http = p.http
    upgraded.options.maxRetryCount = "2"
    try store.save(upgraded,password:"",connect:false,editing:old)
    let restored = try store.profile(old.id)
    let password = try store.credential(old)
    precondition(restored == upgraded && password.value == "alice:fixture")
    for url in [store.metadata(old),store.plist(old)] {
        let contents = try String(contentsOf:url,encoding:.utf8)
        precondition(!contents.contains("my%23pass") && !contents.contains("token=private") && !contents.contains("Bearer fixture"))
    }
    let attrs = try store.files.attributesOfItem(atPath:store.httpFile(old).path)
    precondition((attrs[.posixPermissions] as? NSNumber)?.intValue == 0o600)
    var replacement = restored
    replacement.http.headers = "Foo: replacement"
    rejects { try store.save(replacement,password:"",connect:true,editing:restored) }
    let rolledBack = try store.profile(restored.id)
    precondition(rolledBack == restored)
    try store.files.setAttributes([.posixPermissions:0o644],ofItemAtPath:store.httpFile(old).path)
    rejects { _ = try store.profile(restored.id) }
    try store.files.setAttributes([.posixPermissions:0o600],ofItemAtPath:store.httpFile(old).path)
    var stdio = restored
    stdio.rules = [ForwardRule(kind:.stdio,target:"host.test",port:"22")]
    stdio.http = HTTPOptions()
    rejects { try store.save(stdio,password:"",connect:true,editing:restored) }
    try store.save(stdio,password:"",connect:false,editing:restored)
    let saved = try store.profile(old.id)
    precondition(saved.foreground && !saved.login && saved.rules.first?.mapping == "stdio:host.test:22")
    precondition(!store.exists(store.plist(old)) && !store.exists(store.plist(saved)) && !store.exists(store.httpFile(saved)))
    precondition(ForwardRule(kind:.stdioSocks).mapping == "stdio:socks")
    rejects { try store.start(saved) }
    try store.delete(saved)
    precondition(!store.exists(store.folder(saved)))
    print("PASS: mixed and reverse-only status, legacy migration, private HTTP options and foreground-only stdio")
}
