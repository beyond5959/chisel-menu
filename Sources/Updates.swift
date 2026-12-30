import Foundation

enum UpdateStatus: Equatable {
    case idle, checking, current, failed, updated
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

    static func isAssetHost(_ url: URL) -> Bool {
        url.scheme == "https" && url.host == "release-assets.githubusercontent.com" &&
            url.port == nil && url.user == nil && url.password == nil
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
    static func components(_ version: String) -> [Int]? {
        let parts = version.split(separator:".", omittingEmptySubsequences:false)
        guard (1...3).contains(parts.count) else { return nil }
        var result = [0, 0, 0]
        for (i, part) in parts.enumerated() {
            guard part.utf8.allSatisfy({ (48...57).contains($0) }), let value = Int(part) else { return nil }
            result[i] = value
        }
        return result
    }

    static func installerURL(_ version: String, tag: String) -> URL? {
        guard components(version) != nil, [version, "v"+version, "V"+version].contains(tag) else { return nil }
        return URL(string:releases + "/download/\(tag)/ChiselMenu-\(version)-macOS-arm64.dmg")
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

        // GitHub can publish the tag before both release assets are ready.
        guard let dmg = installerURL(version,tag:tag) else { return .failed }
        for url in [dmg, dmg.appendingPathExtension("sha256")] {
            guard let asset = try? await request(url), asset.statusCode == 302,
                  let location = asset.value(forHTTPHeaderField:"Location"),
                  let redirect = URL(string:location), isAssetHost(redirect) else {
                return .available(version:version, notes:notes, installer:nil)
            }
        }
        return .available(version:version, notes:notes, installer:dmg)
    }
}

extension Updates {
    // Only follow GitHub's redirect to its HTTPS release asset host.
    private final class AssetDelegate: NSObject, URLSessionDownloadDelegate {
        let limit: Int
        init(limit: Int) { self.limit = limit }
        func urlSession(_ session: URLSession, task: URLSessionTask,
                        willPerformHTTPRedirection response: HTTPURLResponse,
                        newRequest request: URLRequest,
                        completionHandler: @escaping (URLRequest?) -> Void) {
            completionHandler(request.url.map(Updates.isAssetHost) == true ? request : nil)
        }
        func urlSession(_ session: URLSession, downloadTask: URLSessionDownloadTask,
                        didWriteData bytesWritten: Int64, totalBytesWritten: Int64,
                        totalBytesExpectedToWrite: Int64) {
            if totalBytesWritten > limit || totalBytesExpectedToWrite > limit { downloadTask.cancel() }
        }
        func urlSession(_ session: URLSession, downloadTask: URLSessionDownloadTask,
                        didFinishDownloadingTo location: URL) {}
    }

    static func download(_ url: URL, limit: Int) async throws -> Data {
        let config = URLSessionConfiguration.ephemeral
        config.httpCookieStorage = nil
        config.urlCredentialStorage = nil
        config.timeoutIntervalForRequest = 30
        config.timeoutIntervalForResource = 120
        let session = URLSession(configuration:config)
        defer { session.invalidateAndCancel() }
        let file: URL, response: URLResponse
        do {
            (file,response) = try await session.download(from:url,delegate:AssetDelegate(limit:limit))
        } catch let error as URLError where [.timedOut,.networkConnectionLost].contains(error.code) {
            // Restart at the public URL so GitHub can issue a fresh, short-lived redirect.
            (file,response) = try await session.download(from:url,delegate:AssetDelegate(limit:limit))
        }
        defer { try? FileManager.default.removeItem(at:file) }
        guard (response as? HTTPURLResponse)?.statusCode == 200,
              response.url.map(isAssetHost) == true,
              let size = try file.resourceValues(forKeys:[.fileSizeKey]).fileSize,
              (1...limit).contains(size) else { throw URLError(.badServerResponse) }
        return try Data(contentsOf:file)
    }
}
