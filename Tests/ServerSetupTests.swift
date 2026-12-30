import Foundation

func testServerSetup() throws {
    func rejects(_ body: () throws -> Void) {
        do { try body(); fatalError("invalid configuration accepted") } catch {}
    }
    let draft = Profile(name:"private label",server:"https://gateway.invalid:6443",local:"19000",port:"9000",
                        user:"private user",fingerprint:"private key")
    var s = ServerSetup(draft)
    precondition(s.deployment == .systemd)
    precondition(s.rules[0].port == "9000" && s.listen == "8080")
    precondition(s.rules[0].port == ServerSetup(Profile.newTunnel()).rules[0].port)
    let script = try String(contentsOfFile:"Resources/setup-server.py",encoding:.utf8)
    let command = try s.command(script:script)
    precondition(command.hasPrefix("sudo /usr/bin/python3 -I - auto 8080 <<'CHISEL_MENU'\n"))
    precondition(![draft.name, draft.server, draft.rules[0].local, draft.user, draft.fingerprint].contains(where:command.contains))
    try (command + "\n").write(toFile:".build/setup-command.sh",atomically:true,encoding:.utf8)
    for method in ServerSetup.Deployment.allCases {
        var setup = s
        setup.deployment = method
        precondition(setup != s || method == .systemd)
        for language in [AppLanguage.chinese, .english] {
            let output = try setup.command(script:script,language:language)
            precondition(output.split(separator:"\n").first == command.split(separator:"\n").first)
            precondition(output.contains("DEPLOYMENT = \"\(method.rawValue)\""))
            precondition(output.contains("systemctl") == (method == .systemd))
            precondition(output.contains("docker.io/jpillora/chisel") == (method != .systemd))
            precondition(![draft.name, draft.server, draft.rules[0].local, draft.user, draft.fingerprint].contains(where:output.contains))
            let file = ".build/setup-\(method.rawValue)-\(language.rawValue).sh"
            try (output + "\n").write(toFile:file,atomically:true,encoding:.utf8)
        }
        setup.listen = "8000;exit"
        rejects { _ = try setup.command(script:script) }
    }
    let service = Profile(local:"19000",port:"9100")
    var multiple = service
    multiple.rules += [
        ForwardRule(kind:.udp,local:"19000",port:"9100"),
        ForwardRule(kind:.tcp,local:"19002",port:"9100"),
        ForwardRule(kind:.udp,local:"19003",target:"::1",port:"53"),
        ForwardRule(kind:.socks,local:"1080"),
        ForwardRule(kind:.udpsocks,local:"1081"),
        ForwardRule(reverse:true,local:"42002",target:"private-mac.test",port:"49199"),
        ForwardRule(kind:.udp,reverse:true,local:"42002",target:"private-mac.test",port:"49199"),
        ForwardRule(kind:.socks,reverse:true,local:"42003"),
        ForwardRule(kind:.udpsocks,reverse:true,local:"42004")
    ]
    multiple.http = HTTPOptions(proxy:"http://sensitive:proxy@localhost:3128",headers:"Authorization: private-header")
    multiple.options.key = "/secret/never-upload.pem"
    var multi = ServerSetup(multiple)
    precondition(multi.needsReverse && multi.needsSocks && !multi.singleTarget)
    precondition(Set(multi.grants.map(\.line)) == [
        "tcp 127.0.0.1:9100","udp 127.0.0.1:9100","udp [::1]:53","socks socks","udpsocks socks",
        "tcp R:127.0.0.1:42002","udp R:127.0.0.1:42002","socks R:127.0.0.1:42003","udpsocks R:127.0.0.1:42004"
    ])
    for method in ServerSetup.Deployment.allCases {
        multi.deployment = method
        let output = try multi.command(script:script,language:.english)
        precondition(!["private-mac.test","49199","private-header","sensitive:proxy","never-upload.pem"].contains(where:output.contains))
        try (output + "\n").write(toFile:".build/setup-multi-\(method.rawValue).sh",atomically:true,encoding:.utf8)
    }
    var reverse = service
    reverse.rules = [ForwardRule(kind:.udpsocks,reverse:true,local:"1080")]
    let reverseOnly = ServerSetup(reverse)
    precondition(reverseOnly.needsReverse && !reverseOnly.needsSocks && reverseOnly.issue == nil)
    var invalid = multi
    invalid.rules[1].port = "53;exit"
    rejects { _ = try invalid.command(script:script) }
    invalid = multi
    invalid.rules[6].bind = "test\nCHISEL_MENU"
    rejects { _ = try invalid.command(script:script) }
    invalid = multi
    invalid.rules.append(ForwardRule(kind:.tcp,reverse:true,bind:"0.0.0.0",local:"42002",port:"22"))
    rejects { _ = try invalid.command(script:script) }
    invalid = multi
    invalid.rules = []
    rejects { _ = try invalid.command(script:script) }
    invalid = reverseOnly
    invalid.bind = "127.0.0.1"
    invalid.listen = "1080"
    rejects { _ = try invalid.command(script:script) }
    invalid.rules = [ForwardRule(kind:.udp,reverse:true,local:"1080",port:"53")]
    _ = try invalid.command(script:script)
    invalid.rules = [ForwardRule(kind:.stdioSocks)]
    precondition(invalid.needsSocks && !invalid.needsReverse && invalid.grants.first?.line == "socks socks")
    _ = try invalid.command(script:script)
    let forwarded = try ServerSetup(service.resolvedPorts(customLocal:[service.rules[0].id])).command(script:script)
    let samePort = try ServerSetup(service.resolvedPorts(customLocal:[])).command(script:script)
    precondition(forwarded == samePort && forwarded.contains("127.0.0.1:9100"))
    for bad in ["","0","01","65536","9100;exit"] {
        var copy = s; copy.rules[0].port = bad
        rejects { _ = try copy.command(script:script) }
    }
    for bad in ["socks","STDIO","-v","a'b", "x;id", "$(id)", "a\nid", "x..y", "a/b", ""] {
        var copy = s; copy.rules[0].target = bad
        rejects { _ = try copy.command(script:script) }
    }
    for bad in ["0","08080","22","65536","8080;ls",""] {
        var copy = s; copy.listen = bad
        rejects { _ = try copy.command(script:script) }
    }
    for bad in ["0.0.0.0","172.15.0.1","172.32.1.1","10.0.0.256","192.168.01.1","10.0.0.1 && id"] {
        var copy = s; copy.bind = bad
        rejects { _ = try copy.command(script:script) }
    }
    for ip in ["127.0.0.1","192.168.1.1","172.20.1.22","10.0.0.1"] {
        precondition(ServerSetup.isPrivateIP(ip))
    }
    let secret = String(repeating:"a",count:43)
    let pin = Data(repeating:1,count:32).base64EncodedString()
    func token(target:String="127.0.0.1:9000", user:String="chisel-menu",
               pass:String=secret, fingerprint:String=pin) throws -> String {
        let record: [String:Any] = ["host":"10.0.0.2", "port":8080, "target":target, "user":user,
                                    "password":pass, "fingerprint":fingerprint]
        return "CHISEL1:" + (try JSONSerialization.data(withJSONObject:record)).base64EncodedString()
    }
    let valid = try token()
    let record: [String:Any] = ["host":"10.0.0.2","port":8080,"scope":multi.scope,"user":"chisel-menu",
                                "password":secret,"fingerprint":pin]
    let receipt = "CHISEL1:" + (try JSONSerialization.data(withJSONObject:record)).base64EncodedString()
    _ = try multi.parse(receipt)
    rejects { _ = try multi.parse(valid) }
    rejects { _ = try s.parse(receipt) }
    var modified = multi
    modified.rules.reverse()
    _ = try modified.parse(receipt)
    modified = multi
    modified.rules[3].kind = .tcp
    rejects { _ = try modified.parse(receipt) }
    modified = multi
    modified.rules[6].local = "42010"
    rejects { _ = try modified.parse(receipt) }
    modified = multi
    modified.rules.removeLast()
    rejects { _ = try modified.parse(receipt) }
    modified = multi
    modified.rules[6].target = "different-local.test"
    _ = try modified.parse(receipt) // the remote grant is unchanged
    for method in ServerSetup.Deployment.allCases {
        var setup = s
        setup.deployment = method
        let res = try setup.parse(valid + "\n")
        precondition(res.password == secret && res.fingerprint == pin)
    }
    for bad in ["", "CHISEL1:{}",valid + "x",try token(target:"127.0.0.1:80"), try token(user:"other"),
                try token(pass:"short"), try token(fingerprint:"x")] {
        rejects { _ = try s.parse(bad) }
    }
    s.bind = "192.168.0.1"
    rejects { _ = try s.parse(valid) }
    s.bind = "10.0.0.2"; s.listen = "8888"
    rejects { _ = try s.parse(valid) }
    s.rules[0].port = s.listen; s.rules[0].target = s.bind
    rejects { _ = try s.command(script:script) }
    s.rules[0].target = "service.internal"; s.rules[0].port = "9100"
    let custom = try s.command(script:script)
    precondition(custom.contains("10.0.0.2 8888 ") && custom.contains("service.internal:9100"))
    print("PASS: installer rendering, minimal multi-rule grants, legacy receipts and permission mismatches")
}
