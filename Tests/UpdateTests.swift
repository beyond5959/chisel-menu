import Foundation

func testUpdates() async {
    let root = "https://github.com/beyond5959/chisel-menu/releases"
    let tag = root + "/tag/"
    let cdn = "https://release-assets.githubusercontent.com/example"
    func check(_ current: String, _ location: String?, status: Int = 302,
               asset: String? = nil, missingChecksum: Bool = false) async -> UpdateStatus {
        await Updates.check(current:current) { url in
            let isLatest = url.absoluteString == root + "/latest"
            if !isLatest {
                let path = root + "/download/v1.10/ChiselMenu-1.10-macOS-arm64.dmg"
                precondition([path, path+".sha256"].contains(url.absoluteString))
            }
            let redirect = isLatest ? location : (missingChecksum && url.pathExtension == "sha256" ? nil : asset)
            let code = isLatest ? status : (redirect == nil ? 404 : 302)
            return HTTPURLResponse(url:url,statusCode:code,httpVersion:nil,
                                   headerFields:redirect.map { ["Location":$0] })!
        }
    }

    for release in ["v1.6", "1.6.0", "V1.5.9", "v1.2"] {
        let result = await check("1.6", tag + release)
        precondition(result == .current)
    }
    let notes = URL(string:tag + "v1.10")!
    let dmg = URL(string:root + "/download/v1.10/ChiselMenu-1.10-macOS-arm64.dmg")!
    let available = await check("1.9.9", notes.absoluteString, asset:cdn)
    precondition(available == .available(version:"1.10", notes:notes, installer:dmg))
    let incomplete = await check("1.9.9", notes.absoluteString, asset:cdn, missingChecksum:true)
    precondition(incomplete == .available(version:"1.10", notes:notes, installer:nil))
    for asset in [nil, "https://release-assets.githubusercontent.com.example.org/file",
                  "https://release-assets.githubusercontent.com@other.example/file",
                  "https://user@release-assets.githubusercontent.com/file",
                  "https://release-assets.githubusercontent.com:8443/file",
                  "http://release-assets.githubusercontent.com/file"] {
        let result = await check("1.6", notes.absoluteString, asset:asset)
        precondition(result == .available(version:"1.10", notes:notes, installer:nil))
    }
    for url in [nil, tag + "v", tag + "1..7", tag + "v1.7-beta", tag + "1.7?bad",
                tag + "v2.0.1.1", "https://example.org/tag/v1.7", root + "/other/v1.7"] {
        let result = await check("1.6", url)
        precondition(result == .failed)
    }
    for code in [200, 403, 404, 429, 503] {
        let result = await check("1.6", notes.absoluteString, status:code)
        precondition(result == .failed)
    }
    let offline = await Updates.check(current:"1.6") { _ in throw URLError(.notConnectedToInternet) }
    precondition(offline == .failed)
    print("PASS: update version comparison, GitHub redirects, installer availability and failures")
}

@MainActor func testInstaller(in home: URL) async throws {
    let dmg = Updates.installerURL("1.10",tag:"v1.10")!
    let payload = Data("abc".utf8)
    let digest = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
    let line = digest + "  " + dmg.lastPathComponent
    try UpdateInstaller.verify(payload,checksum:Data((line+"\n").utf8),filename:dmg.lastPathComponent)
    for bad in ["", digest, line+"x", line+"\n"+line, line.uppercased(), "0"+line.dropFirst()] {
        do {
            try UpdateInstaller.verify(payload,checksum:Data(bad.utf8),filename:dmg.lastPathComponent)
            fatalError("Accepted invalid checksum or filename")
        } catch InstallFailure.invalid {}
    }

    let target = home.appendingPathComponent("Applications/Chisel Menu.app")
    let executable = target.appendingPathComponent("Contents/MacOS/ChiselMenu")
    let store = Store(home:home,executable:executable)
    let plist = target.appendingPathComponent("Contents/Info.plist")
    let info = ["CFBundleIdentifier":store.appID, "CFBundleShortVersionString":"0.1", "CFBundleExecutable":"ChiselMenu"]
    let original = try PropertyListSerialization.data(fromPropertyList:info,format:.xml,options:0)
    try store.mkdir(executable.deletingLastPathComponent())
    try original.write(to:plist)
    try payload.write(to:executable)
    try store.files.setAttributes([.posixPermissions:0o700],ofItemAtPath:executable.path)
    let installer = UpdateInstaller(target:target,current:"0.1")
    for (version, url) in [("0.1",Updates.installerURL("0.1",tag:"v0.1")!),
                           ("0",Updates.installerURL("0",tag:"v0")!),
                           ("1.9",dmg), ("1.10",URL(string:"https://example.org/"+dmg.lastPathComponent)!)] {
        do {
            try await installer.install(version:version,from:url,download:{ _,_ in fatalError("unexpected request") },
                                        phase:{ _ in fatalError("unexpected install") })
            fatalError("Accepted downgrade or invalid URL")
        } catch InstallFailure.invalid {}
    }
    for expected in [InstallFailure.download,.invalid] {
        var phases = [InstallPhase]()
        do {
            try await installer.install(version:"1.10",from:dmg,download:{ url,_ in
                if expected == .download { throw URLError(.timedOut) }
                return url == dmg ? Data("altered".utf8) : Data(line.utf8)
            },launch:{ _,_ in fatalError("Started an unverified app") },phase:{ phases.append($0) })
            fatalError("Unexpected update success")
        } catch let failure as InstallFailure { precondition(failure == expected) }
        precondition(phases == (expected == .download ? [.downloading] : [.downloading,.verifying]))
    }
    let unmodified = try Data(contentsOf:plist)
    precondition(unmodified == original)
    print("PASS: release origin, version, checksum and unchanged installation on failure")

    // Optional integration test with a local release and its .sha256 file.
    // Only a disposable target is replaced. Never launch the fixture or touch real jobs.
    guard let path = ProcessInfo.processInfo.environment["CHISEL_TEST_DMG"] else { return }
    let file = URL(fileURLWithPath:path)
    let version = file.lastPathComponent.replacingOccurrences(of:"ChiselMenu-",with:"")
        .replacingOccurrences(of:"-macOS-arm64.dmg",with:"")
    guard let url = Updates.installerURL(version,tag:"v"+version), url.lastPathComponent == file.lastPathComponent
    else { throw Problem("Expected a ChiselMenu-<version>-macOS-arm64.dmg fixture") }
    let image = try Data(contentsOf:file)
    let checksum = try Data(contentsOf:file.appendingPathExtension("sha256"))
    let first = Profile(name:"One",server:"https://example.org",local:"49201",port:"9000",user:"demo")
    let second = Profile(name:"Two",server:"https://example.org",local:"49202",port:"9001",user:"test",login:false)
    try store.setAppLogin(true)
    for profile in [first,second] {
        try store.save(profile,password:UUID().uuidString,connect:false,editing:nil)
    }
    let files = [store.appLogin] + [first,second].flatMap { [store.metadata($0),store.authFile($0),store.plist($0)] }
    func snapshot() throws -> [Data] { try files.map { try Data(contentsOf:$0) } }
    let saved = try snapshot()
    for fail in [true,false] {
        var phases = [InstallPhase]()
        do {
            try await installer.install(version:version,from:url,download:{ request,_ in
                if request == url { return image }
                precondition(request == url.appendingPathExtension("sha256"))
                return checksum
            },launch:{ app, expected in
                let meta = try PropertyListSerialization.propertyList(from:Data(contentsOf:plist),format:nil) as! [String:Any]
                precondition(app == target && meta["CFBundleShortVersionString"] as? String == expected)
                if fail { throw InstallFailure.launch }
            },phase:{ phases.append($0) })
            precondition(!fail)
        } catch InstallFailure.launch {
            let restored = try Data(contentsOf:plist)
            precondition(fail && restored == original)
        }
        precondition(phases == [.downloading,.verifying,.restarting])
        let now = try snapshot()
        precondition(saved == now)
    }
    print("PASS: DMG validation, atomic swap, rollback, successful update and preservation of both profiles, credentials and login jobs")
}
