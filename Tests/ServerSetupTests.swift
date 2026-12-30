import Foundation

func testServerSetup() throws {
    func rejects(_ body: () throws -> Void) {
        do { try body(); fatalError("invalid configuration accepted") } catch {}
    }
    let draft = Profile(name:"private label",server:"https://gateway.invalid:6443",local:"19000",
                        user:"private user",fingerprint:"private key")
    var s = ServerSetup(draft)
    precondition(s.deployment == .systemd)
    precondition(s.port == "9000" && s.listen == "8080")
    precondition(s.port == ServerSetup(Profile.newTunnel()).port)
    let script = try String(contentsOfFile:"Resources/setup-server.py",encoding:.utf8)
    let command = try s.command(script:script)
    precondition(command.hasPrefix("sudo /usr/bin/python3 -I - auto 8080 127.0.0.1 9000 <<'CHISEL_MENU'\n"))
    precondition(![draft.name, draft.server, draft.local, draft.user, draft.fingerprint].contains(where:command.contains))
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
            precondition(![draft.name, draft.server, draft.local, draft.user, draft.fingerprint].contains(where:output.contains))
            let file = ".build/setup-\(method.rawValue)-\(language.rawValue).sh"
            try (output + "\n").write(toFile:file,atomically:true,encoding:.utf8)
        }
        setup.listen = "8000;exit"
        rejects { _ = try setup.command(script:script) }
    }
    let service = Profile(local:"19000",port:"9100")
    let forwarded = try ServerSetup(service.resolvedPorts(customLocal:true)).command(script:script)
    let samePort = try ServerSetup(service.resolvedPorts(customLocal:false)).command(script:script)
    precondition(forwarded == samePort && forwarded.contains("auto 8080 127.0.0.1 9100 "))
    for bad in ["","0","01","65536","9100;exit"] {
        var copy = s; copy.port = bad
        rejects { _ = try copy.command(script:script) }
    }
    for bad in ["socks","STDIO","-v","a'b", "x;id", "$(id)", "a\nid", "x..y", "a/b", ""] {
        var copy = s; copy.target = bad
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
    s.port = s.listen; s.target = s.bind
    rejects { _ = try s.command(script:script) }
    s.target = "service.internal"; s.port = "9100"
    let custom = try s.command(script:script)
    precondition(custom.contains("10.0.0.2 8888 service.internal 9100"))
    print("PASS: installer rendering, input validation, credential parsing, mismatched destination and listener")
}
