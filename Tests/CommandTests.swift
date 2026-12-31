import AppKit

func testCommands(_ home: URL) throws {
    let draft = Profile(name:"Development",login:false)
    func parse(_ text: String) throws -> ClientCommand {
        try ClientCommand.parse(text,into:draft)
    }
    func reject(_ text: String) {
        do { _ = try parse(text); fatalError("Unexpected command accepted") }
        catch { precondition(!error.localizedDescription.contains("privateFixture")) }
    }
    func roundTrip(_ command: ClientCommand) throws {
        let p = command.profile
        let full = ClientCommand.render(p,password:command.password)
        let result = try parse(full)
        precondition(result.password == command.password && result.profile.user == p.user)
        precondition(result.profile.arguments == p.arguments && result.profile.options.environment == p.options.environment)
    }
    let input = #"""
      env CHISEL_WS_TIMEOUT=9s /opt/homebrew/bin/chisel client \
        -v --pid --auth "alice:privateFixture's pass:word" \
        --header='Authorization: Bearer privateFixtureA' --header "X-Test: privateFixtureB" \
        --proxy 'socks5h://bob:privateFixture%23@localhost:3128' \
        --keepalive=22s --min-retry-interval 1s --max-retry-interval 1m --max-retry-count 4 \
        --hostname foo.test --sni foo.test --tls-ca '/tmp/ca file' \
        --tls-cert /tmp/cert --tls-key '/tmp/privateFixture key' \
        'https://[::1]:4443/foo?token=privateFixture&trace=1' \
        127.0.0.1:8080:api.test:80 R:9000:localhost:9001/udp '[::1]:9876:socks'
      """#
    let cmd = try parse(input)
    let p = cmd.profile
    precondition(p.id == draft.id && p.name == draft.name && !p.login)
    precondition(p.user == "alice" && cmd.password == "privateFixture's pass:word")
    precondition(p.options.verbose && p.options.pid && p.options.environment == ["CHISEL_WS_TIMEOUT":"9s"])
    precondition(p.http.lines.count == 2 && p.server == "https://[::1]:4443/foo")
    precondition(p.http.query == "token=privateFixture&trace=1")
    precondition(p.rules.map(\.mapping) == ["127.0.0.1:8080:api.test:80","R:0.0.0.0:9000:localhost:9001/udp","[::1]:9876:socks"])
    try roundTrip(cmd)
    precondition(p.http.hasPrivateValues && p.hasCommandSecrets)
    precondition(!draft.hasCommandSecrets)
    precondition(HTTPOptions(proxy:"http://user:pass@localhost:8080").hasPrivateValues)
    let masked = ClientCommand.render(p)
    precondition(masked.contains("•••") && masked.contains("api.test:80") && masked.contains("Authorization:"))
    for secret in ["alice","privateFixture","bob","trace=1","%23"] { precondition(!masked.contains(secret)) }
    let board = NSPasteboard.withUniqueName()
    defer { board.releaseGlobally() }
    precondition(CommandClipboard.write(masked,concealed:false,to:board))
    precondition(board.string(forType:.string) == masked)
    let full = ClientCommand.render(p,password:cmd.password)
    precondition(CommandClipboard.write(full,concealed:true,to:board))
    precondition(board.types?.contains(NSPasteboard.PasteboardType("org.nspasteboard.ConcealedType")) == true)
    let pasted = try parse(board.string(forType:.string)!)
    precondition(pasted.password == cmd.password && pasted.profile.arguments == p.arguments)
    precondition(CommandClipboard.write(masked,concealed:false,to:board))
    precondition(board.string(forType:.string)?.contains("privateFixture") == false)
    reject(masked)
    let pin = Data(repeating:1,count:32).base64EncodedString()
    let basic = try parse("AUTH='demo:p$a|ss;1' chisel client --fingerprint=\(pin) --verbose=false host.test:9090 80 8080:81 example.org:53/udp R:udpsocks")
    precondition(basic.profile.server == "http://host.test:9090" && basic.profile.fingerprint == pin)
    precondition(!basic.profile.options.verbose && basic.password == "p$a|ss;1")
    precondition(basic.profile.rules.map(\.mapping) == ["0.0.0.0:80:127.0.0.1:80","0.0.0.0:8080:127.0.0.1:81","0.0.0.0:53:example.org:53/udp","R:127.0.0.1:1080:udpsocks"])
    precondition(basic.profile.customPorts.contains(basic.profile.rules[1].id))
    precondition(basic.profile.resolvedPorts(customLocal:basic.profile.customPorts).arguments == basic.profile.arguments)
    try roundTrip(basic)
    let bare = try ClientCommand.parse("chisel client demo.test 9000",into:.newTunnel(),others:[Profile(name:"demo.test")])
    precondition(bare.profile.name == "demo.test 2" && !bare.profile.options.allowUnpinned)
    precondition(bare.profile.arguments == ["client","http://demo.test","0.0.0.0:9000:127.0.0.1:9000"])
    do { _ = try bare.profile.checked(others:[],password:"",saved:nil); fatalError("Missing pin accepted") } catch {}
    for line in [
        "chisel client --tls-skip-verify https://server.test stdio:host.test:22",
        "chisel client wss://server.test stdio:socks",
        "chisel client https://server.test 127.0.0.1:9999/udp:localhost:53/udp",
        "chisel client https://server.test R:2222:localhost:22 1080:socks 1081:udpsocks",
        "chisel client --header 'X-Test: 中文' https://server.test '[::1]:8040:[::2]:80/tcp'",
        "chisel client --auth 'me:a'\\''b' https://server.test 1234:127.0.0.1:8080"
    ] { try roundTrip(parse(line)) }
    for text in [
        "", "chisel server --port 9999", "echo chisel client host 80", "chisel client --auth privateFixture host 80",
        "chisel client --auth user:privateFixture --unknown host 80", "chisel client host",
        "chisel client host 9000; echo privateFixture", "chisel client host 80 && whoami",
        "chisel client host 80\nchisel client host 81", "chisel client --auth \"user:$(id)\" host 80",
        "chisel client --header 'X: privateFixture host 8080", "chisel client host 80 | cat",
        "chisel client --auth $AUTH host 80", "chisel client host 80 > file",
        "OTHER=privateFixture chisel client host 80", "chisel client host R:stdio:22",
        "chisel client host 8000/tcp:localhost:53/udp",
        "chisel client host 0", "chisel client host 80 80", "chisel client host [::1:80",
        "chisel client host 127.0.0.1:80:example.com:80/quic", "chisel client host 8080 --pid",
        "chisel client host stdio:udpsocks", "chisel client --tls-key /temp/key https://host 80"
    ] { reject(text) }

    let store = Store(home:home)
    let savedCommand = try parse("chisel client --auth name:privateFixture https://server.test R:9000:localhost:80")
    let saved = savedCommand.profile
    try store.save(saved,password:savedCommand.password,connect:false,editing:nil)
    let read = try store.profile(saved.id)
    precondition(!ClientCommand.render(read).contains("privateFixture"))
    let revealed = try store.revealedCommand(read,password:"",original:read)
    precondition(revealed.contains("privateFixture"))
    var edited = read
    edited.server = "https://changed.test"
    do { _ = try store.revealedCommand(edited,password:"",original:read); fatalError("Reused password") } catch {}
    let explicit = try store.revealedCommand(edited,password:"newPass",original:read)
    precondition(explicit.contains("newPass") && !explicit.contains("privateFixture"))
    print("PASS: import, shell quoting, native defaults, rendering, redaction, saved credentials and invalid input")
}
