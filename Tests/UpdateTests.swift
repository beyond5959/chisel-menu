import Foundation

func testUpdates() async {
    let root = "https://github.com/beyond5959/chisel-menu/releases"
    let tag = root + "/tag/"
    let cdn = "https://release-assets.githubusercontent.com/example"
    func check(_ current: String, _ location: String?, status: Int = 302, asset: String? = nil) async -> UpdateStatus {
        await Updates.check(current:current) { url in
            let isLatest = url.absoluteString == root + "/latest"
            if !isLatest {
                precondition(url.absoluteString == root + "/download/v1.10/ChiselMenu-1.10-macOS-arm64.dmg")
            }
            let redirect = isLatest ? location : asset
            let code = isLatest ? status : (asset == nil ? 404 : 302)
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
    for asset in [nil, "https://release-assets.githubusercontent.com.example.org/file"] {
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
