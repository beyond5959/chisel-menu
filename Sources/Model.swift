import SwiftUI
import AppKit

// Select the property wrapper explicitly. The standalone Command Line Tools
// can ship the new State macro declaration without its SwiftUIMacros plugin.
typealias ViewState<Value> = SwiftUI.State<Value>

enum SettingsPane: CaseIterable {
    case general, tunnels, updates

    var title: String {
        switch self {
        case .general: return L("settings.general")
        case .tunnels: return L("settings.tunnels")
        case .updates: return L("updates.title")
        }
    }

    var icon: String {
        switch self {
        case .general: return "gearshape"
        case .tunnels: return "arrow.left.arrow.right"
        case .updates: return "arrow.triangle.2.circlepath"
        }
    }
}

enum Screen {
    case editor(Profile, Profile?)
    case info(Profile)
    case logs(Profile)
    case settings
    case delete(Profile)

    var title: String {
        switch self {
        case .editor(_,let old): return old == nil ? L("action.add") : L("action.editTunnel")
        case .info(let p): return L("window.details", p.name)
        case .logs(let p): return L("window.logs", p.name)
        case .settings: return L("window.settings")
        case .delete: return L("window.delete")
        }
    }
}

final class Model: ObservableObject {
    @Published var language = AppLanguage.selected() {
        didSet {
            guard oldValue != language else { return }
            language.save()
            refreshLanguage()
        }
    }
    var languageChanged: () -> Void = {}
    func refreshLanguage() {
        notice = ""
        error = ""
        languageChanged()
        refresh()
    }

    @Published var appearance = AppAppearance.selected() {
        didSet {
            if oldValue != appearance { appearance.save() }
        }
    }

    @Published var settingsPane: SettingsPane = .general
    @Published var items: [Profile] = []
    @Published var states: [String:Snapshot] = [:]
    @Published var startup = false
    @Published var pending: Set<String> = []
    @Published var notice = ""
    @Published var warning = ""
    @Published var error = ""
    @Published private(set) var updateStatus: UpdateStatus = .idle

    @Published private(set) var installPhase: InstallPhase?
    @Published private(set) var installError: InstallFailure?
    var updating: Bool { installPhase != nil }

    func didUpdate() {
        updateStatus = .updated
        settingsPane = .updates
        settings()
    }

    @MainActor func installUpdate() {
        guard !updating, pending.isEmpty,
              case .available(let version, _, let url?) = updateStatus else { return }
        installError = nil
        installPhase = .downloading
        Task {
            do {
                try await UpdateInstaller().install(version:version,from:url) { phase in
                    self.installPhase = phase
                }
                installPhase = nil
                NSApp.terminate(nil)
            } catch {
                installError = error as? InstallFailure ?? .location
                installPhase = nil
            }
        }
    }

    @MainActor func checkForUpdates() {
        guard !updating, updateStatus != .checking else { return }
        installError = nil
        updateStatus = .checking
        Task { updateStatus = await Updates.check() }
    }

    let store = Store()
    let queue = DispatchQueue(label:"ChiselMenu.jobs",qos:.userInitiated)
    var display: (Screen) -> Void = { _ in }
    var done: () -> Void = {}
    var update: () -> Void = {}
    var expanded: () -> Bool = { false }
    var refreshInFlight = false
    var timer: Timer?
    var slowTicks = 0
    var online: Int { items.filter { states[$0.id]?.state == .connected }.count }

    func begin() {
        refresh()
        let t = Timer(timeInterval:2,repeats:true) { [weak self] _ in
            guard let self else { return }
            slowTicks += 1
            if expanded() || slowTicks % 15 == 0 { refresh() }
        }
        RunLoop.main.add(t,forMode:.common)
        timer = t
    }
    func refresh() {
        guard !refreshInFlight else { return }
        refreshInFlight = true
        queue.async { [self] in
            let (profiles, errors) = store.load()
            let status = Dictionary(uniqueKeysWithValues: profiles.map { ($0.id,store.snapshot($0)) })
            let auto = store.exists(store.appLogin)
            DispatchQueue.main.async { [self] in
                refreshInFlight = false
                if items != profiles { items = profiles }
                if states != status { states = status }
                if startup != auto { startup = auto }
                let msg = errors.joined(separator:"\n")
                if msg != warning { warning = msg }
                update()
            }
        }
    }
    func message(_ text: String) {
        notice=text
        DispatchQueue.main.asyncAfter(deadline:.now()+2) { [weak self] in
            if self?.notice == text { self?.notice="" }
        }
    }
    func copy(_ value: String) {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(value,forType:.string)
        message(L("notice.copied", value))
    }
    func perform(_ id: String, close: Bool = false, task: @escaping (Store) throws -> Void) {
        guard !updating, !pending.contains(id) else { return }
        // Complete the initiating window only, even if another action has opened.
        let finish = close ? done : nil
        pending.insert(id)
        error = ""
        queue.async { [self] in
            var problem = ""
            do { try task(store) } catch { problem = error.localizedDescription }
            let result = problem
            DispatchQueue.main.async { [self] in
                pending.remove(id)
                error = result
                if result.isEmpty { finish?() }
                refresh()
                DispatchQueue.main.asyncAfter(deadline:.now()+0.7) { [weak self] in self?.refresh() }
            }
        }
    }
    func copyCommand(_ p: Profile) {
        copy(store.foregroundCommand(p))
        message(L("action.runCopied"))
    }
    func signal(_ p: Profile, _ signal: Store.ClientSignal) {
        perform(p.id) { try $0.signal(p,signal) }
    }
    func toggle(_ p: Profile) {
        let loaded=states[p.id]?.loaded == true
        perform(p.id) { store in
            if loaded { try store.stop(p) } else { try store.start(p) }
        }
    }
    func restart(_ p: Profile) { perform(p.id){try $0.restart(p)} }
    func new(_ source: Profile? = nil) {
        var p = Profile.newTunnel()
        if let source {
            p.name = L("tunnel.copyName", source.name); p.server=source.server
            p.rules = source.rules
            p.options = source.options
            p.fingerprint = source.fingerprint
            p.user = source.user
            // Do not silently copy proxy credentials, tokens or authentication.
            p.login = source.login
        }
        display(.editor(p,nil))
    }
    func settings() { display(.settings) }
}

extension TunnelState {
    var color: Color {
        switch self {
        case .connected: return Color(nsColor:.systemGreen)
        case .stopped, .foreground: return .secondary
        case .retrying: return .orange
        case .error: return .red
        }
    }
}

struct Pill: View {
    let status: Snapshot
    let language: AppLanguage
    var body: some View {
        HStack(spacing:5) {
            Circle().fill(status.state.color).frame(width:7,height:7)
            Text(status.state.displayName(in:language)).foregroundStyle(.secondary)
            if let latency = status.latency {
                Text(latency).monospacedDigit().foregroundStyle(.secondary)
                    .help(language.text("state.latency"))
            }
        }.font(.system(size:11,weight:.medium)).lineLimit(1).help(status.note)
    }
}

struct TunnelRow: View {
    @ObservedObject var model: Model
    let item: Profile
    @ViewState var hover=false
    var status: Snapshot { model.states[item.id] ?? Snapshot() }
    var body: some View {
        HStack(spacing:12) {
            VStack(alignment:.leading,spacing:7) {
                HStack(spacing:9) {
                    Text(item.name).font(.system(size:14,weight:.semibold)).lineLimit(1)
                        .truncationMode(.middle).help(item.name)
                    Pill(status:status,language:model.language.resolved()).fixedSize()
                }
                if item.rules.count == 1, let rule = item.rules.first, !rule.kind.stdio {
                    Button { model.copy(rule.address) } label: {
                        HStack(spacing:6) {
                            Text(item.summary).lineLimit(1).truncationMode(.middle)
                            Image(systemName:"doc.on.doc")
                        }.font(.system(size:12,design:.monospaced)).foregroundStyle(.secondary)
                    }.buttonStyle(.plain).help(L("action.copyAddress"))
                } else {
                    Button { model.display(.info(item)) } label: {
                        Label(item.summary,systemImage:"list.bullet").font(.system(size:12)).foregroundStyle(.secondary)
                    }.buttonStyle(.plain)
                }
            }
            Spacer(minLength:0)
            if model.pending.contains(item.id) {
                ProgressView().controlSize(.small).frame(width:52)
            } else if item.foreground {
                Button(L("action.runCopy")) { model.copyCommand(item) }.fixedSize()
            } else {
                Button(status.loaded ? L("action.disconnect") : L("action.connect")) { model.toggle(item) }
                    .controlSize(.regular).fixedSize().accessibilityLabel(status.loaded ? L("action.disconnectName", item.name) : L("action.connectName", item.name))
            }
            Menu {
                Button(L("action.detailsMenu")){ model.display(.info(item)) }
                Button(L("action.logsMenu")){ model.display(.logs(item)) }
                ForEach(item.rules.filter { !$0.kind.stdio }) { rule in
                    Button(L("action.copy") + " " + rule.summary) { model.copy(rule.address) }
                }
                Button(L("action.runCopy")) { model.copyCommand(item) }
                Divider()
                if !item.foreground {
                    Button(L("action.reconnect")){ model.restart(item) }
                    if status.loaded {
                        Button(L("action.retry")) { model.signal(item,.retry) }
                        Button(L("action.stats")) { model.signal(item,.stats) }
                    }
                }
                Button(L("action.editMenu")){ model.display(.editor(item,item)) }
                Button(L("action.duplicate")){ model.new(item) }
                Divider()
                Button(L("action.deleteMenu"),role:.destructive){ model.display(.delete(item)) }
            } label: {
                Image(systemName:"ellipsis.circle").font(.system(size:17)).frame(width:22,height:28)
            }
            .menuStyle(.borderlessButton).menuIndicator(.hidden).fixedSize()
            .help(L("action.more")).accessibilityLabel(L("action.moreName", item.name)).disabled(model.pending.contains(item.id))
        }
        .padding(.horizontal,12).frame(height:72)
        .background(RoundedRectangle(cornerRadius:12).fill(Color.primary.opacity(hover ? 0.075 : 0.035)))
        .onHover { hover=$0 }
    }
}

struct Panel: View {
    @ObservedObject var model: Model
    @ViewState var search=""

    var rows: [Profile] {
        model.items.filter { search.clean.isEmpty || model.items.count < 5 ||
            ([$0.name,$0.server] + $0.rules.map(\.summary)).joined(separator:" ").localizedCaseInsensitiveContains(search.clean) }
    }
    var body: some View {
        VStack(spacing:0) {
            HStack(spacing:10) {
                Image(nsImage:NSApp.applicationIconImage).resizable().frame(width:40,height:40)
                VStack(alignment:.leading,spacing:2) {
                    Text("Chisel").font(.system(size:17,weight:.bold))
                    Text(L("menu.summary", String(model.online), String(model.items.count)))
                        .font(.system(size:11)).monospacedDigit().foregroundStyle(.secondary)
                }
                Spacer()
                Button { model.new() } label:{
                    Label(L("action.add"),systemImage:"plus").padding(.vertical,2)
                }.buttonStyle(.borderedProminent).controlSize(.regular).disabled(model.updating)
            }.padding(.horizontal,17).padding(.top,15).padding(.bottom,13)
            if model.items.count >= 5 {
                TextField(L("menu.search"),text:$search)
                    .textFieldStyle(.roundedBorder).padding(.horizontal,15).padding(.bottom,8)
            }
            if !model.error.isEmpty || !model.warning.isEmpty {
                HStack {
                    Text(model.error.isEmpty ? model.warning : model.error)
                        .font(.caption).foregroundStyle(.red).lineLimit(3)
                    Spacer()
                    if !model.error.isEmpty {
                        Button {model.error=""} label:{Image(systemName:"xmark.circle.fill")}.buttonStyle(.plain)
                    }
                }.padding(.horizontal,16).padding(.bottom,9)
            }
            if rows.isEmpty {
                Text(model.items.isEmpty ? L("menu.empty") : L("menu.noResults"))
                    .foregroundStyle(.secondary).frame(height:85)
            } else {
                ScrollView {
                    VStack(spacing:7) {
                        ForEach(rows) { item in TunnelRow(model:model,item:item).disabled(model.updating) }
                    }.padding(.horizontal,13)
                }
                .scrollDisabled(rows.count<=5).frame(height:CGFloat(min(rows.count,5)*79-7))
            }
            Divider().padding(.top,13)
            HStack(spacing:16) {
                Button {model.settings()} label:{ Label(L("action.settings"),systemImage:"gearshape") }
                    .help(L("menu.settingsHelp"))
                Button {model.refresh();model.message(L("notice.refreshed"))} label:{Image(systemName:"arrow.clockwise")}
                    .help(L("menu.refresh"))
                Spacer(minLength:0)
                if !model.notice.isEmpty {
                    Text(model.notice).font(.caption).lineLimit(1).foregroundStyle(.secondary)
                }
                Button {NSApp.terminate(nil)} label:{Image(systemName:"power")}
                    .disabled(model.updating).help(L("menu.quitHelp")).accessibilityLabel(L("menu.quitLabel"))
            }.buttonStyle(.plain).foregroundStyle(.secondary).padding(.horizontal,18).frame(height:43)
        }.frame(width:model.language.resolved() == .english ? 448 : 406).fixedSize(horizontal:false,vertical:true)
    }
}
