import SwiftUI

struct Footer<Content: View>: View {
    @ObservedObject var model: Model
    let content: Content
    init(_ model: Model,@ViewBuilder content: () -> Content) {
        self.model=model; self.content=content()
    }
    var body: some View {
        VStack(spacing:0) {
            Divider()
            HStack(spacing:10) {
                if !model.error.isEmpty {
                    Text(model.error).font(.caption).foregroundStyle(.red).lineLimit(3).textSelection(.enabled)
                } else if !model.notice.isEmpty {
                    Text(model.notice).font(.caption).foregroundStyle(.secondary).lineLimit(2)
                }
                Spacer(minLength:0)
                content
            }.padding(.horizontal,20).frame(minHeight:56)
        }
    }
}

struct Editor: View {
    @ObservedObject var model: Model
    @State var draft: Profile
    let original: Profile?
    @State var password = ""
    @State var connect = true
    @State var removeAuth = false
    @State var showingSetup = false
    @State var setup: ServerSetup
    @State var customLocal: Bool
    @State var imported = ""

    init(model: Model, draft: Profile, original: Profile?) {
        self.model = model
        self.original = original
        _draft = State(initialValue:draft)
        _setup = State(initialValue:ServerSetup(draft))
        _customLocal = State(initialValue:draft.hasCustomLocalPort)
    }

    var resolved: Profile { draft.resolvedPorts(customLocal:customLocal) }
    var conflict: Profile? { resolved.localConflict(in:model.items) }
    var dropsAuth: Bool { original?.user.isEmpty == false && draft.user.clean.isEmpty }
    var needsPassword: Bool {
        guard let p = original, !draft.user.clean.isEmpty else { return false }
        return p.server != draft.server.clean || p.user != draft.user.clean || p.fingerprint != draft.fingerprint.clean
    }
    var existing: Bool { original != nil }
    var busy: Bool { model.pending.contains(draft.id) }

    private var forwarding: some View {
        Section {
            TextField(L("ports.remote"), text:$draft.port, prompt:Text(L("ports.remoteHint")))
                .help(L("ports.help"))
            Toggle(L("ports.custom"), isOn:$customLocal)
            if customLocal {
                TextField(L("ports.local"), text:$draft.local, prompt:Text(L("ports.localHint")))
            }
        } header: {
            Text(L("ports.title"))
        } footer: {
            VStack(alignment:.leading,spacing:4) {
                if let other = conflict {
                    Label(L(customLocal ? "ports.conflict" : "ports.enableCustom", resolved.local, other.name),systemImage:"exclamationmark.triangle")
                        .foregroundStyle(.orange)
                } else if Profile.portNumber(resolved.local) != nil, Profile.portNumber(resolved.port) != nil {
                    Text(L("ports.preview", resolved.address, resolved.port)).monospacedDigit()
                } else {
                    Text(customLocal ? L("ports.free") : L("ports.same"))
                }
                if draft.target != "127.0.0.1" {
                    Text(L("ports.savedAddress", draft.target))
                }
            }
        }
    }

    var body: some View {
        VStack(spacing:0) {
            Form {
                Section {
                    TextField(L("editor.name"),text:$draft.name,prompt:Text(L("editor.nameHint")))
                    TextField(L("editor.server"),text:$draft.server,prompt:Text("https://tunnel.example.com"))
                    TextField(L("editor.pin"),text:$draft.fingerprint,prompt:Text(L("editor.pinHint")))
                        .help(L("editor.pinHelp"))
                } header: {
                    HStack {
                        Text(L("editor.serverSection"))
                        Spacer()
                        if !existing {
                            Button {
                                setup.port = ServerSetup(draft).port
                                showingSetup = true
                            } label: {
                                Label(L("editor.setup"), systemImage:"terminal")
                            }.buttonStyle(.link)
                        }
                    }
                } footer: {
                    if !imported.isEmpty { Text(imported).foregroundStyle(.secondary) }
                }
                forwarding
                Section {
                    TextField(L("auth.user"),text:$draft.user,prompt:Text(L("auth.userHint")))
                    SecureField(L("auth.password"),text:$password,prompt: Text(needsPassword ? L("auth.reenter") :
                        (original?.user.isEmpty == false ? L("auth.keep") : L("auth.hint"))))
                    if dropsAuth {
                        Toggle(L("auth.remove"),isOn:$removeAuth).foregroundStyle(.red)
                    }
                } header:{ Text(L("auth.title")) } footer:{
                    Text(L("auth.help"))
                }
                Section {
                    Toggle(L("editor.login"),isOn:$draft.login)
                    if !existing { Toggle(L("editor.connect"),isOn:$connect) }
                    else if let original, model.states[draft.id]?.loaded == true {
                        if resolved.requiresReconnect(from:original,password:password) {
                            Label(L("editor.reconnect"),systemImage:"exclamationmark.triangle")
                                .font(.caption).foregroundStyle(.orange)
                        } else {
                            Label(L("editor.unchanged"),systemImage:"checkmark.circle")
                                .font(.caption).foregroundStyle(.secondary)
                        }
                    }
                }
            }.formStyle(.grouped).disabled(busy).autocorrectionDisabled()
            Footer(model) {
                Button(L("action.cancel")){model.done()}.keyboardShortcut(.cancelAction)
                Button(existing ? L("action.saveChanges") : (connect ? L("action.saveConnect") : L("action.save"))) {
                    let p=resolved, secret=password, now = !existing && connect, old=original
                    model.perform(p.id,close:true) { try $0.save(p,password:secret,connect:now,editing:old) }
                }.buttonStyle(.borderedProminent).keyboardShortcut(.defaultAction)
                    .disabled((dropsAuth && !removeAuth) || conflict != nil)
                    .onChange(of:dropsAuth) { _,_ in removeAuth = false }
            }.disabled(busy)
        }.frame(minWidth:490,idealWidth:530,minHeight:470,idealHeight:630)
            .sheet(isPresented:$showingSetup) {
                SetupPanel(setup:$setup,draft:$draft,password:$password,imported:$imported)
            }
    }
}

struct Details: View {
    @ObservedObject var model: Model
    let p: Profile
    var status: Snapshot { model.states[p.id] ?? Snapshot() }
    var body: some View {
        VStack(spacing:0) {
            Form {
                Section {
                    LabeledContent(L("details.status")) { Pill(status:status,language:model.language.resolved()) }
                    if !status.note.isEmpty { Text(status.note).font(.caption).foregroundStyle(.secondary).textSelection(.enabled) }
                    LabeledContent(L("details.address")) {
                        Text(p.address).monospaced().textSelection(.enabled)
                        Button {model.copy(p.address)} label: {Image(systemName:"doc.on.doc")}.buttonStyle(.plain)
                    }
                    LabeledContent(L("ports.remote"),value:p.port).textSelection(.enabled)
                    if p.target != "127.0.0.1" {
                        LabeledContent(L("details.remote"),value:p.target).textSelection(.enabled)
                    }
                    LabeledContent(L("editor.serverSection"),value:p.server).textSelection(.enabled)
                    LabeledContent(L("editor.pin"),value:p.fingerprint.isEmpty ? L("details.unset") : p.fingerprint)
                        .font(.system(size:11,design:.monospaced)).textSelection(.enabled)
                }
                Section {
                    LabeledContent(L("details.login"),value:p.login ? L("details.on") : L("details.off"))
                    LabeledContent(L("details.manager"),value:"Chisel Menu")
                    LabeledContent(L("auth.title"), value:p.user.isEmpty ? L("details.unset") : L("details.configured"))
                    HStack {
                        Button(L("action.configFolder")){ NSWorkspace.shared.open(model.store.folder(p)) }
                        Button(L("action.viewLog")){model.display(.logs(p))}
                        Spacer()
                        Button(L("action.editTunnel")){model.display(.editor(p,p))}
                        Button(L("action.deleteShort"),role:.destructive){model.display(.delete(p))}
                    }
                }
            }.formStyle(.grouped)
            Footer(model) {
                if status.loaded { Button(L("action.reconnect")){model.restart(p)} }
                Button(status.loaded ? L("action.disconnectLong") : L("action.connect")){model.toggle(p)}
                    .disabled(model.pending.contains(p.id))
                Button(L("action.done")){model.done()}.keyboardShortcut(.defaultAction)
            }
        }.frame(minWidth:500,idealWidth:560,minHeight:350,idealHeight:460)
    }
}

struct Logs: View {
    @ObservedObject var model: Model
    let p: Profile
    @State var text = ""
    @State var live = true
    @State var filter = ""
    @State var autoScroll = true
    let clock=Timer.publish(every:2,on:.main,in:.common).autoconnect()
    func refresh() {
        let new = readTail(model.store.logURL(p))
        if text != new { text = new }
    }
    var filtered: String {
        if filter.clean.isEmpty { return text }
        return text.components(separatedBy:"\n").filter { $0.localizedCaseInsensitiveContains(filter.clean) }.joined(separator:"\n")
    }
    var body: some View {
        VStack(spacing:0) {
            HStack(spacing:12) {
                Pill(status:model.states[p.id] ?? Snapshot(),language:model.language.resolved()).fixedSize()
                TextField(L("logs.filter"),text:$filter).textFieldStyle(.roundedBorder)
                Toggle(L("logs.live"),isOn:$live)
                Toggle(L("logs.follow"),isOn:$autoScroll)
            }.padding(16)
            Divider()
            ScrollViewReader { proxy in
                ScrollView([.horizontal,.vertical]) {
                    VStack(alignment:.leading,spacing:3) {
                        let lines = filtered
                        Text(lines.isEmpty ? (text.isEmpty ? L("logs.empty") : L("logs.noResults")) : lines)
                            .font(.system(size:12,design:.monospaced)).lineSpacing(4)
                            .textSelection(.enabled).fixedSize()
                        Color.clear.frame(width:1,height:1).id("end")
                    }.padding(12)
                }.background(Color(nsColor:.textBackgroundColor))
                .onChange(of:filtered,initial:true) { _, _ in
                    if autoScroll { DispatchQueue.main.async {proxy.scrollTo("end",anchor:.bottomLeading)} }
                }
            }
            Footer(model) {
                Text(L("logs.tail")).font(.caption).foregroundStyle(.secondary)
                Button(L("logs.finder")){NSWorkspace.shared.activateFileViewerSelecting([model.store.logURL(p)])}
                Button(L("action.close")){ model.done() }.keyboardShortcut(.cancelAction)
            }
        }.onAppear {refresh()}.onReceive(clock){_ in if live {refresh()} }
        .frame(minWidth:565,idealWidth:780,minHeight:300,idealHeight:490)
    }
}

struct UpdateSettings: View {
    @ObservedObject var model: Model
    var body: some View {
        Section {
            HStack {
                Text(L("updates.version", Updates.installed)).monospacedDigit()
                Spacer()
                if model.updateStatus == .checking {
                    ProgressView().controlSize(.small)
                }
                Button(model.updateStatus == .checking ? L("updates.checking") : L("updates.check")) {
                    model.checkForUpdates()
                }.disabled(model.updateStatus == .checking || model.updating)
            }
            switch model.updateStatus {
            case .idle, .checking:
                EmptyView()
            case .updated:
                Label(L("updates.updated", Updates.installed),systemImage:"checkmark.circle.fill")
                    .foregroundStyle(.green)
            case .current:
                Label(L("updates.current"),systemImage:"checkmark.circle")
                    .foregroundStyle(.secondary)
            case .available(let version, let notes, let installer):
                VStack(alignment:.leading,spacing:8) {
                    HStack {
                        Text(L("updates.available", version)).fontWeight(.medium)
                        Spacer()
                        Link(L("updates.notes"),destination:notes)
                        if installer != nil && !model.updating {
                            Button(L("updates.install")) { model.installUpdate() }
                                .buttonStyle(.borderedProminent).disabled(!model.pending.isEmpty)
                        }
                    }
                    if let phase = model.installPhase {
                        HStack {
                            ProgressView().controlSize(.small)
                            Text(L("updates." + phase.rawValue))
                        }
                    }
                    if let failure = model.installError {
                        Label(failure.message,systemImage:"exclamationmark.triangle")
                            .foregroundStyle(.red).textSelection(.enabled)
                    } else {
                        Text(L(installer == nil ? "updates.notReady" : "updates.hint"))
                            .font(.caption).foregroundStyle(.secondary)
                    }
                }.fixedSize(horizontal:false,vertical:true)
            case .failed:
                HStack {
                    Label(L("updates.failed"),systemImage:"exclamationmark.triangle")
                        .foregroundStyle(.secondary)
                    Spacer()
                    Link(L("updates.releases"),destination:Updates.latest).fixedSize()
                }
            }
        }
    }
}

struct TunnelSheetContent: View {
    @ObservedObject var model: Model
    let screen: Screen
    let content: AnyView

    var body: some View {
        VStack(alignment:.leading,spacing:0) {
            switch screen {
            case .delete: EmptyView() // The confirmation already names the tunnel.
            default:
                Text(screen.title).font(.headline).lineLimit(1).truncationMode(.middle)
                    .padding(.horizontal,20).padding(.top,16)
            }
            content
        }.environment(\.locale, Locale(identifier:model.language.resolved().rawValue))
    }
}

struct Preferences: View {
    @ObservedObject var model: Model

    private var sidebar: some View {
        VStack(alignment:.leading, spacing:8) {
            HStack(spacing:10) {
                Image(nsImage:NSApp.applicationIconImage)
                    .resizable().frame(width:36,height:36).accessibilityHidden(true)
                VStack(alignment:.leading,spacing:2) {
                    Text("Chisel Menu").font(.headline)
                    Text("v" + Updates.installed).font(.caption).foregroundStyle(.secondary)
                }
            }.padding(.horizontal,16).padding(.top,8)
            List(selection:Binding<SettingsPane?>(
                get:{ model.settingsPane },
                set:{ if let pane = $0 { model.settingsPane = pane } }
            )) {
                ForEach(SettingsPane.allCases,id:\.self) { pane in
                    Label(pane.title,systemImage:pane.icon)
                        .lineLimit(1).padding(.vertical,3).tag(pane)
                }
            }
            .listStyle(.inset)
            .scrollContentBackground(.hidden)
            .disabled(model.updating)
        }
        .frame(width:184)
        .background(.regularMaterial)
    }

    private var general: some View {
        Section {
            Picker(selection:$model.language) {
                ForEach(AppLanguage.allCases,id:\.self) { choice in
                    Text(choice.name).tag(choice)
                }
            } label: {
                Label(L("settings.language"),systemImage:"globe")
            }.pickerStyle(.menu)
                // NSPopUpButton caches its selected title across locale changes.
                .id(model.language.resolved())
            Toggle(isOn:Binding(get:{model.startup}, set:{ on in
                model.perform("startup"){ try $0.setAppLogin(on) }
            })) {
                Label(L("settings.login"),systemImage:"power")
            }.disabled(model.pending.contains("startup"))
        } footer: {
            Text(L("settings.independent")).fixedSize(horizontal:false,vertical:true)
        }
    }

    private var tunnels: some View {
        Section {
            if model.items.isEmpty {
                Text(L("menu.empty")).foregroundStyle(.secondary)
            }
            ForEach(model.items) { p in
                HStack {
                    VStack(alignment:.leading,spacing:3) {
                        Text(p.name).fontWeight(.medium).lineLimit(1).truncationMode(.middle).help(p.name)
                        Text(p.address).font(.system(size:11,design:.monospaced)).foregroundStyle(.secondary)
                    }
                    Spacer()
                    Group {
                        Button(L("action.logs")){ model.display(.logs(p)) }
                        Button(L("action.details")){ model.display(.info(p)) }
                        Button(L("action.edit")){ model.display(.editor(p,p)) }
                        Button(role:.destructive){ model.display(.delete(p)) } label:{Image(systemName:"trash")}
                            .help(L("window.delete")).accessibilityLabel(L("action.deleteName",p.name))
                    }.fixedSize()
                }
            }
        }
    }

    var body: some View {
        HStack(spacing:0) {
            sidebar
            Divider().ignoresSafeArea(.container,edges:.top)
            VStack(spacing:0) {
                HStack {
                    Text(model.settingsPane.title).font(.title2.weight(.semibold))
                    Spacer()
                    if model.settingsPane == .tunnels {
                        Button { model.new() } label: {
                            Label(L("action.add"),systemImage:"plus")
                        }.disabled(model.updating)
                    }
                }.frame(minHeight:26).padding(.horizontal,20).padding(.top,8)
                Form {
                    switch model.settingsPane {
                    case .general: general.disabled(model.updating)
                    case .tunnels: tunnels.disabled(model.updating)
                    case .updates: UpdateSettings(model:model)
                    }
                }.formStyle(.grouped).id(model.settingsPane)
                Footer(model) {
                    Button(L("action.done")){model.done()}.keyboardShortcut(.defaultAction)
                }
            }
        }.frame(minWidth:650,idealWidth:690,minHeight:320,idealHeight:360)
    }
}

struct ConfirmDelete: View {
    @ObservedObject var model: Model
    let p: Profile
    var body: some View {
        VStack(alignment:.leading,spacing:0) {
            Text(L("delete.title", p.name)).font(.headline).padding([.horizontal,.top],20)
            Text(L("delete.message", p.address))
                .foregroundStyle(.secondary).fixedSize(horizontal:false,vertical:true).padding(20)
            Footer(model) {
                Button(L("action.cancel")){model.done()}.keyboardShortcut(.cancelAction)
                Button(L("action.delete"),role:.destructive) {
                    model.perform(p.id,close:true) { try $0.delete(p) }
                }
            }.disabled(model.pending.contains(p.id))
        }.frame(width:450)
    }
}
