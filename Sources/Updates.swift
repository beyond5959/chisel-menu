import Foundation

enum UpdateStatus: Equatable {
    case idle, checking, current, failed
    case available(version: String, notes: URL, installer: URL?)
}

enum Updates {
    static let installed = Bundle.main.object(forInfoDictionaryKey:"CFBundleShortVersionString") as? String ?? "—"
    private static let releases = "https://github.com/beyond5959/chisel-menu/releases"
    static let latest = URL(string:releases + "/latest")!

    // GitHub redirects /latest to the latest published release. Read only the
    // redirect headers, without an API token or a request for the DMG contents.
    private final class NoRedirect: NSObject, URLSessionTaskDelegate {
        func urlSession(_ session: URLSession, task: URLSessionTask,
                        willPerformHTTPRedirection response: HTTPURLResponse,
                        newRequest request: URLRequest,
                        completionHandler: @escaping (URLRequest?) -> Void) {
            completionHandler(nil)
        }
    }

    private static func head(_ url: URL) async throws -> HTTPURLResponse {
        var request = URLRequest(url:url, cachePolicy:.reloadIgnoringLocalCacheData, timeoutInterval:12)
        request.httpMethod = "HEAD"
        request.httpShouldHandleCookies = false
        let (_, response) = try await URLSession.shared.data(for:request, delegate:NoRedirect())
        guard let http = response as? HTTPURLResponse else { throw URLError(.badServerResponse) }
        return http
    }

    // Treat 1.6 and 1.6.0 as equal, and compare 1.10 numerically against 1.9.
    private static func components(_ version: String) -> [Int]? {
        let parts = version.split(separator:".", omittingEmptySubsequences:false)
        guard (1...3).contains(parts.count) else { return nil }
        var result = [0, 0, 0]
        for (i, part) in parts.enumerated() {
            guard part.utf8.allSatisfy({ (48...57).contains($0) }), let value = Int(part) else { return nil }
            result[i] = value
        }
        return result
    }

    static func check(current: String = installed,
                      request: (URL) async throws -> HTTPURLResponse = head) async -> UpdateStatus {
        guard let local = components(current),
              let response = try? await request(latest),
              (300...399).contains(response.statusCode),
              let location = response.value(forHTTPHeaderField:"Location"),
              let notes = URL(string:location, relativeTo:latest)?.absoluteURL else { return .failed }

        let tag = notes.lastPathComponent
        let version = tag.first == "v" || tag.first == "V" ? String(tag.dropFirst()) : tag
        guard notes.absoluteString == releases + "/tag/" + tag,
              let remote = components(version) else { return .failed }
        guard local.lexicographicallyPrecedes(remote) else { return .current }

        // A release may be published before its Apple Silicon installer is uploaded.
        let dmg = URL(string:releases + "/download/\(tag)/ChiselMenu-\(version)-macOS-arm64.dmg")!
        let asset = try? await request(dmg)
        let ready = asset?.statusCode == 302 &&
            asset?.value(forHTTPHeaderField:"Location")?.hasPrefix("https://release-assets.githubusercontent.com/") == true
        return .available(version:version, notes:notes, installer:ready ? dmg : nil)
    }
}
