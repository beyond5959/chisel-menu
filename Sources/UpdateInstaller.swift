import AppKit
import CryptoKit
import Darwin

enum InstallPhase: String {
    case downloading, verifying, restarting
}

enum InstallFailure: Error, Equatable {
    case download, invalid, incompatible, location, launch, recovery(String)

    var message: String {
        switch self {
        case .download: return L("updates.downloadFailed")
        case .invalid: return L("updates.invalid")
        case .incompatible: return L("updates.incompatible")
        case .location: return L("updates.location")
        case .launch: return L("updates.launchFailed")
        case .recovery(let path): return L("updates.recovery",path)
        }
    }
}

struct UpdateInstaller {
    let target: URL
    let current: String
    private let files = FileManager.default
    private static let identifier = "net.myones.chisel-menu"

    init(target: URL = Bundle.main.bundleURL, current: String = Updates.installed) {
        self.target = target
        self.current = current
    }

    // The release is trusted through GitHub HTTPS. Ad hoc signing verifies
    // bundle integrity but does not identify the publisher.
    // Match the exact shasum -a 256 sidecar published alongside the DMG.
    static func verify(_ image: Data, checksum: Data, filename: String) throws {
        let digest = SHA256.hash(data:image).map { String(format:"%02x",$0) }.joined()
        guard !image.isEmpty, let line = String(data:checksum,encoding:.utf8),
              line.clean == digest + "  " + filename else { throw InstallFailure.invalid }
    }

    private func checkBundle(_ app: URL, version: String) throws {
        #if arch(arm64)
        // Read from disk rather than Bundle.main's cached metadata after a swap.
        let plist = app.appendingPathComponent("Contents/Info.plist")
        let executable = app.appendingPathComponent("Contents/MacOS/ChiselMenu")
        guard app.pathExtension == "app", app.resolvingSymlinksInPath().path == app.standardizedFileURL.path,
              executable.resolvingSymlinksInPath().path == executable.standardizedFileURL.path,
              plist.resolvingSymlinksInPath().path == plist.standardizedFileURL.path,
              files.isExecutableFile(atPath:executable.path),
              let data = try? Data(contentsOf:plist),
              let info = try? PropertyListSerialization.propertyList(from:data,format:nil) as? [String:Any],
              info["CFBundleIdentifier"] as? String == Self.identifier,
              info["CFBundleExecutable"] as? String == "ChiselMenu",
              info["CFBundleShortVersionString"] as? String == version else { throw InstallFailure.invalid }
        if let minimum = info["LSMinimumSystemVersion"] as? String {
            guard let v = Updates.components(minimum),
                  ProcessInfo.processInfo.isOperatingSystemAtLeast(
                    OperatingSystemVersion(majorVersion:v[0],minorVersion:v[1],patchVersion:v[2])
                  ) else { throw InstallFailure.incompatible }
        }
        #else
        throw InstallFailure.incompatible
        #endif
    }

    private func stage(_ image: URL, at candidate: URL, version: String) throws {
        let mount = image.deletingLastPathComponent().appendingPathComponent("mount")
        try files.createDirectory(at:mount,withIntermediateDirectories:false)
        let attach = try run("/usr/bin/hdiutil",["attach","-readonly","-nobrowse","-noautoopen",
                                               "-mountpoint",mount.path,image.path])
        guard attach.code == 0 else { throw InstallFailure.invalid }
        defer {
            if (try? run("/usr/bin/hdiutil",["detach",mount.path]).code) != 0 {
                // This is our own private, read-only mount.
                _ = try? run("/usr/bin/hdiutil",["detach","-force",mount.path])
            }
        }
        let source = mount.appendingPathComponent("ChiselMenu.app")
        try checkBundle(source,version:version)
        try files.copyItem(at:source,to:candidate)
        try checkBundle(candidate,version:version)
        guard Bundle(url:candidate)?.executableArchitectures?.contains(NSNumber(value:NSBundleExecutableArchitectureARM64)) == true,
              try run("/usr/bin/codesign",["--verify","--strict","--deep","--all-architectures",
                      "-R=identifier \"\(Self.identifier)\"",candidate.path]).code == 0
        else { throw InstallFailure.invalid }
    }

    // Keep the launchd worker path valid throughout. Only exchange the two app
    // bundles. No tunnel commands or changes to Application Support are needed.
    private func exchange(_ candidate: URL) throws {
        guard renamex_np(target.path,candidate.path,UInt32(RENAME_SWAP)) == 0 else { throw InstallFailure.location }
    }

    func install(version: String, from url: URL,
                 download: (URL, Int) async throws -> Data = Updates.download,
                 launch: (URL, String) async throws -> Void = startMenu,
                 phase: @MainActor (InstallPhase) -> Void) async throws {
        let tag = url.deletingLastPathComponent().lastPathComponent
        guard let local = Updates.components(current), let remote = Updates.components(version),
              local.lexicographicallyPrecedes(remote), url == Updates.installerURL(version,tag:tag)
        else { throw InstallFailure.invalid }
        guard files.isWritableFile(atPath:target.deletingLastPathComponent().path),
              !target.path.contains("/AppTranslocation/") else { throw InstallFailure.location }
        try checkBundle(target,version:current)

        await phase(.downloading)
        let checksum: Data, image: Data
        do {
            checksum = try await download(url.appendingPathExtension("sha256"),1024)
            image = try await download(url,64 * 1024 * 1024)
        } catch { throw InstallFailure.download }
        await phase(.verifying)
        try Self.verify(image,checksum:checksum,filename:url.lastPathComponent)

        let work = try files.url(for:.itemReplacementDirectory,in:.userDomainMask,appropriateFor:target,create:true)
        let dmg = work.appendingPathComponent(url.lastPathComponent)
        let candidate = work.appendingPathComponent("ChiselMenu.app")
        var preserveBackup = false
        defer {
            if !preserveBackup { try? files.removeItem(at:work) }
        }
        try image.write(to:dmg)
        try stage(dmg,at:candidate,version:version)
        await phase(.restarting)
        try checkBundle(target,version:current)
        try exchange(candidate)
        do {
            try await launch(target,version)
        } catch {
            do { try exchange(candidate) }
            catch {
                preserveBackup = true
                throw InstallFailure.recovery(candidate.path)
            }
            throw InstallFailure.launch
        }
    }

    @MainActor static func startMenu(_ app: URL, version: String) async throws {
        let configuration = NSWorkspace.OpenConfiguration()
        configuration.createsNewApplicationInstance = true
        configuration.activates = false
        configuration.environment = ["CHISEL_MENU_UPDATED":version]
        let menu = try await NSWorkspace.shared.openApplication(at:app,configuration:configuration)
        guard menu.processIdentifier != getpid(), menu.bundleIdentifier == identifier,
              menu.bundleURL?.standardizedFileURL.path == app.standardizedFileURL.path
        else { throw InstallFailure.launch }
        for _ in 0..<150 {
            if menu.isTerminated { throw InstallFailure.launch }
            if menu.isFinishedLaunching { return }
            try await Task.sleep(for:.milliseconds(100))
        }
        menu.terminate()
        throw InstallFailure.launch
    }
}
