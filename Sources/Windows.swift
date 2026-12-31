import SwiftUI
import Combine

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
                    LabeledContent(L("editor.serverSection"),value:p.server).textSelection(.enabled)
                    LabeledContent(L("editor.pin"),value:p.fingerprint.isEmpty ? L("details.unset") : p.fingerprint)
                        .font(.system(size:11,design:.monospaced)).textSelection(.enabled)
                }
                Section(L("rule.count",String(p.rules.count))) {
                    ForEach(p.rules) { rule in
                        HStack {
                            Text(rule.summary).font(.system(.body,design:.monospaced)).textSelection(.enabled)
                            Spacer()
                            if !rule.kind.stdio {
                                Button { model.copy(rule.address) } label: { Image(systemName:"doc.on.doc") }
                                    .buttonStyle(.plain).help(L("action.copyAddress"))
                            }
                        }
                    }
                    if p.foreground {
                        Text(L("rule.foreground")).foregroundStyle(.secondary)
                        Text(model.store.foregroundCommand(p)).font(.system(.caption,design:.monospaced)).textSelection(.enabled)
                    }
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
            Divider()
            CommandPreview(profile:p,password:"",original:p,store:model.store)
                .padding(.horizontal,20).padding(.vertical,10)
            Footer(model) {
                if p.foreground {
                    Button(L("action.runCopy")) { model.copyCommand(p) }
                } else {
                    if status.loaded {
                        Button(L("action.retry")) { model.signal(p,.retry) }
                        Button(L("action.stats")) { model.signal(p,.stats) }
                        Button(L("action.reconnect")){model.restart(p)}
                    }
                    Button(status.loaded ? L("action.disconnectLong") : L("action.connect")){model.toggle(p)}
                        .disabled(model.pending.contains(p.id))
                }
                Button(L("action.done")){model.done()}.keyboardShortcut(.defaultAction)
            }
        }.frame(minWidth:500,idealWidth:560,minHeight:420,idealHeight:610)
    }
}

struct Logs: View {
    @ObservedObject var model: Model
    let p: Profile
    @ViewState var text = ""
    @ViewState var live = true
    @ViewState var filter = ""
    @ViewState var autoScroll = true
    let clock=Timer.publish(every:2,on:.main,in:.common).autoconnect()
    func refresh() {
        let new = p.displayLog(readTail(model.store.logURL(p)))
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

    @ViewBuilder private var general: some View {
        Section {
            Picker(selection:$model.language) {
                ForEach(AppLanguage.allCases,id:\.self) { choice in
                    Text(choice.name).tag(choice)
                }
            } label: {
                Label(L("settings.language"),systemImage:"globe")
            }.pickerStyle(.menu)
            Picker(selection:$model.appearance) {
                ForEach(AppAppearance.allCases,id:\.self) { choice in
                    Text(choice.name).tag(choice)
                }
            } label: {
                Label(L("settings.appearance"),systemImage:"circle.lefthalf.filled")
            }.pickerStyle(.menu)
            Toggle(isOn:Binding(get:{model.startup}, set:{ on in
                model.perform("startup"){ try $0.setAppLogin(on) }
            })) {
                Label(L("settings.login"),systemImage:"power")
            }.disabled(model.pending.contains("startup"))
        } footer: {
            Text(L("settings.independent")).fixedSize(horizontal:false,vertical:true)
        }
        // NSPopUpButton caches its selected title across locale changes.
        .id(model.language.resolved())
        ClientHelp(model:model)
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
                        Text(p.summary).lineLimit(1).font(.system(size:11,design:.monospaced)).foregroundStyle(.secondary)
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
            sidebar.id(model.language.resolved())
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
        }.frame(minWidth:650,idealWidth:690,minHeight:320,idealHeight:380)
    }
}

struct ConfirmDelete: View {
    @ObservedObject var model: Model
    let p: Profile
    var body: some View {
        VStack(alignment:.leading,spacing:0) {
            Text(L("delete.title", p.name)).font(.headline).padding([.horizontal,.top],20)
            Text(L("delete.message", p.summary))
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

private struct ClientHelp: View {
    @ObservedObject var model: Model
    @ViewState private var output = ""
    @ViewState private var pending = false
    @ViewState private var showingHelp = false

    var body: some View {
        Section(L("options.client")) {
            HStack {
                Text("~/.local/bin/chisel").font(.system(.body,design:.monospaced)).textSelection(.enabled)
                Spacer()
                Button(L("options.help")) {
                    pending = true
                    let path = model.store.chisel
                    model.queue.async {
                        let result: String
                        do {
                            let version = try run(path,["--version"]).body.clean
                            let help = try run(path,["client","--help"]).body.clean
                            result = "Chisel " + version + "\n\n" + help
                        } catch { result = L("error.missing",path) }
                        DispatchQueue.main.async {
                            output = result
                            pending = false
                            showingHelp = true
                        }
                    }
                }.disabled(pending)
            }
        }.sheet(isPresented:$showingHelp) {
            VStack(alignment:.leading) {
                ScrollView([.horizontal,.vertical]) {
                    Text(verbatim:output).font(.system(.body,design:.monospaced)).textSelection(.enabled)
                }
                HStack {
                    Spacer()
                    Button(L("action.close")) { showingHelp = false }.keyboardShortcut(.cancelAction)
                }
            }.padding().frame(width:660,height:460)
        }
    }
}
