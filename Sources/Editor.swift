import SwiftUI
import AppKit

struct Editor: View {
    @ObservedObject var model: Model
    @ViewState var draft: Profile
    let original: Profile?
    @ViewState private var password = ""
    @ViewState private var connect = true
    @ViewState private var removeAuth = false
    @ViewState private var showingImport = false
    @ViewState private var showingSetup = false
    @ViewState private var setup: ServerSetup
    @ViewState private var customLocal: Set<UUID>
    @ViewState private var imported: ServerSetup.Receipt?
    @ViewState private var tab = 0
    @ViewState private var selected: UUID?

    init(model: Model, draft: Profile, original: Profile?) {
        self.model = model
        self.original = original
        _draft = State(initialValue:draft)
        _setup = State(initialValue:ServerSetup(draft))
        _customLocal = State(initialValue:draft.customPorts)
        _selected = State(initialValue:draft.rules.first?.id)
    }

    private var resolved: Profile { draft.resolvedPorts(customLocal:customLocal) }
    private var dropsAuth: Bool { original?.user.isEmpty == false && draft.user.clean.isEmpty }
    private var needsPassword: Bool { !draft.user.clean.isEmpty && original.map { draft.needsPassword(from:$0) } == true }
    private var existing: Bool { original != nil }
    private var busy: Bool { model.pending.contains(draft.id) }

    @ViewBuilder private var connection: some View {
        Section {
            TextField(L("editor.name"),text:$draft.name,prompt:Text(L("editor.nameHint")))
            TextField(L("editor.server"),text:$draft.server,prompt:Text(verbatim:"https://tunnel.example.com"))
            TextField(L("editor.pin"),text:$draft.fingerprint,prompt:Text(L("editor.pinHint")))
                .help(L("editor.pinHelp"))
        } header: {
            HStack {
                Text(L("editor.serverSection"))
                Spacer()
                Button {
                    setup.rules = resolved.rules
                    showingSetup = true
                } label: {
                    Label(L("editor.setup"), systemImage:"terminal")
                }.buttonStyle(.link)
            }
        } footer: {
            if let imported {
                if imported.scope == ServerSetup(resolved).scope {
                    Text(imported.message).foregroundStyle(.secondary)
                } else {
                    Label(L("setup.changed"),systemImage:"exclamationmark.triangle").foregroundStyle(.orange)
                }
            }
            if draft.fingerprint.contains(":") { Text(L("options.legacy")) }
            if draft.fingerprint.clean.isEmpty && draft.options.allowUnpinned {
                Text(L("options.pinWarning")).foregroundStyle(.orange)
            }
        }
        Section {
            Button { tab = 1 } label: {
                HStack {
                    Label(L("rule.count",String(draft.rules.count)),systemImage:"arrow.left.arrow.right")
                    Spacer()
                    Text(resolved.rules.first?.summary ?? "").font(.system(.caption,design:.monospaced))
                        .lineLimit(1).truncationMode(.middle).foregroundStyle(.secondary)
                    Image(systemName:"chevron.right").foregroundStyle(.tertiary)
                }.contentShape(Rectangle())
            }.buttonStyle(.plain)
        }
        Section {
            TextField(L("auth.user"),text:$draft.user,prompt:Text(L("auth.userHint")))
            SecureField(L("auth.password"),text:$password,prompt:Text(needsPassword ? L("auth.reenter") :
                (original?.user.isEmpty == false ? L("auth.keep") : L("auth.hint"))))
            if dropsAuth { Toggle(L("auth.remove"),isOn:$removeAuth).foregroundStyle(.red) }
        } header: { Text(L("auth.title")) } footer: { Text(L("auth.help")) }
        if !draft.foreground {
            Section {
                Toggle(L("editor.login"),isOn:$draft.login)
                if !existing { Toggle(L("editor.connect"),isOn:$connect) }
                else if let original, model.states[draft.id]?.loaded == true {
                    Text(L(resolved.requiresReconnect(from:original,password:password) ? "editor.reconnect" : "editor.unchanged"))
                        .font(.caption).foregroundStyle(.secondary)
                }
            }
        }
    }

    @ViewBuilder private var rules: some View {
        Section {
            ForEach(resolved.rules) { r in
                HStack {
                    Button { selected = r.id } label: {
                        HStack {
                            Image(systemName:selected == r.id ? "checkmark.circle.fill" : "circle")
                                .foregroundStyle(selected == r.id ? Color.accentColor : .secondary)
                            Text(r.summary).font(.system(.body,design:.monospaced)).lineLimit(1).truncationMode(.middle)
                            Spacer()
                        }.contentShape(Rectangle())
                    }.buttonStyle(.plain)
                    Button(role:.destructive) {
                        draft.rules.removeAll { $0.id == r.id }
                        customLocal.remove(r.id)
                        if selected == r.id { selected = draft.rules.first?.id }
                    } label: { Image(systemName:"minus.circle") }
                        .disabled(draft.rules.count == 1).help(L("rule.remove"))
                }
            }
        } header: {
            HStack {
                Text(L("rule.count",String(draft.rules.count)))
                Spacer()
                Button {
                    let r = ForwardRule()
                    draft.rules.append(r)
                    selected = r.id
                } label: { Label(L("rule.add"),systemImage:"plus") }.buttonStyle(.link)
            }
        } footer: { Text(L("rule.shared")) }
        ForEach($draft.rules) { $r in
            if r.id == selected { RuleFields(rule:$r, customLocal:$customLocal) }
        }
        if let (socket,other) = resolved.conflict(in:model.items) {
            Label(L("ports.conflict",socket.description,other.name),systemImage:"exclamationmark.triangle")
                .foregroundStyle(.orange)
        }
    }

    private func save() {
        let p = resolved, secret = password, now = !existing && connect && !p.foreground, old = original
        model.perform(p.id,close:true) { try $0.save(p,password:secret,connect:now,editing:old) }
    }

    var body: some View {
        VStack(spacing:0) {
            HStack(spacing:14) {
                Picker("",selection:$tab) {
                    Text(L("editor.connection")).tag(0)
                    Text(L("rule.count",String(draft.rules.count))).tag(1)
                    Text(L("editor.advanced")).tag(2)
                }.labelsHidden().pickerStyle(.segmented)
                Button { showingImport = true } label: {
                    Label(L("command.paste"),systemImage:"doc.on.clipboard")
                }
            }.padding(.horizontal,20).padding(.vertical,12)
            Divider()
            Form {
                switch tab {
                case 0: connection
                case 1: rules
                default: AdvancedFields(options:$draft.options,http:$draft.http)
                }
            }.formStyle(.grouped).id(tab).autocorrectionDisabled()
            if draft.foreground {
                Label(L("rule.foreground"),systemImage:"terminal").font(.callout).foregroundStyle(.secondary)
                    .fixedSize(horizontal:false,vertical:true).padding(.horizontal,20).padding(.bottom,12)
            }
            Divider()
            CommandPreview(profile:resolved,password:password,original:original,store:model.store)
                .padding(.horizontal,20).padding(.vertical,10)
            Footer(model) {
                Button(L("action.cancel")){model.done()}.keyboardShortcut(.cancelAction)
                Button(existing ? L("action.saveChanges") : (connect && !draft.foreground ? L("action.saveConnect") : L("action.save")),
                       action:save).buttonStyle(.borderedProminent).keyboardShortcut(.defaultAction)
                    .disabled(dropsAuth && !removeAuth)
            }
        }.disabled(busy).frame(minWidth:520,idealWidth:580,minHeight:520,idealHeight:700)
            .onChange(of:dropsAuth) { _,_ in removeAuth = false }
            .sheet(isPresented:$showingImport) {
                CommandImport(draft:draft,others:model.items) { command in
                    draft = command.profile
                    password = command.password
                    customLocal = draft.customPorts
                    selected = draft.rules.first?.id
                    setup = ServerSetup(draft)
                    imported = nil
                    removeAuth = false
                    tab = 0
                    model.error = ""
                }
            }
            .sheet(isPresented:$showingSetup) {
                SetupPanel(setup:$setup,draft:$draft,password:$password,imported:$imported,
                           linkedPort:setup.rules.first.map { !customLocal.contains($0.id) } ?? false) { tab = 1 }
            }
    }
}

private struct RuleFields: View {
    @Binding var rule: ForwardRule
    @Binding var customLocal: Set<UUID>
    var custom: Binding<Bool> {
        Binding(get:{ customLocal.contains(rule.id) },set:{ enabled in
            if enabled { customLocal.insert(rule.id) } else { customLocal.remove(rule.id) }
        })
    }
    var body: some View {
        Section {
            Picker(L("rule.kind"),selection:$rule.kind) {
                ForEach(ForwardRule.Kind.allCases,id:\.self) { kind in Text(kind.title).tag(kind) }
            }.onChange(of:rule.kind) { old,new in
                if new.stdio { rule.reverse = false }
                if new.socks && !old.socks && !custom.wrappedValue { rule.local = "1080" }
            }
            if !rule.kind.stdio {
                Picker(L("rule.direction"),selection:$rule.reverse) {
                    Text(L("rule.forward")).tag(false)
                    Text(L("rule.reverse")).tag(true)
                }.pickerStyle(.segmented)
            }
            if !rule.kind.socks {
                TextField(L(rule.reverse ? "rule.macTarget" : "rule.serverTarget"),text:$rule.target,prompt:Text("127.0.0.1"))
                TextField(L("rule.targetPort"),text:$rule.port,prompt:Text(L("ports.remoteHint")))
            }
            if !rule.kind.stdio {
                TextField(L(rule.reverse ? "rule.serverBind" : "rule.macBind"),text:$rule.bind,prompt:Text("127.0.0.1"))
                if !rule.kind.socks { Toggle(L("rule.custom"),isOn:custom) }
                if rule.kind.socks || custom.wrappedValue {
                    TextField(L("rule.listenPort"),text:$rule.local,prompt:Text(rule.kind.socks ? "1080" : L("ports.localHint")))
                } else {
                    LabeledContent(L("rule.listenPort"),value:rule.port)
                }
            }
        } header: { Text(L("rule.edit")) } footer: {
            VStack(alignment:.leading,spacing:4) {
                if rule.reverse { Text(L("rule.reverseHelp")) }
                if rule.kind.socks && !rule.reverse { Text(L("rule.socksHelp")) }
                if rule.kind == .udpsocks { Text(L("rule.udpHelp")) }
                if !rule.kind.stdio && !["127.0.0.1","localhost","::1","[::1]"].contains(rule.bind.clean) {
                    Label(L("rule.exposed"),systemImage:"exclamationmark.triangle").foregroundStyle(.orange)
                }
            }
        }
    }
}

private struct AdvancedFields: View {
    @Binding var options: ClientOptions
    @Binding var http: HTTPOptions
    @ViewState private var hidden: Bool

    init(options: Binding<ClientOptions>, http: Binding<HTTPOptions>) {
        _options = options
        _http = http
        _hidden = State(initialValue:http.wrappedValue.hasPrivateValues || !options.wrappedValue.key.isEmpty)
    }

    private func file(_ title: String, _ path: Binding<String>) -> some View {
        HStack {
            TextField(L(title),text:path,prompt:Text("/path/to/file.pem"))
            Button {
                let panel = NSOpenPanel()
                panel.canChooseDirectories = false
                panel.allowsMultipleSelection = false
                if panel.runModal() == .OK, let url = panel.url { path.wrappedValue = url.path }
            } label: { Image(systemName:"folder") }.help(L("options.choose"))
        }
    }
    var body: some View {
        Section {
            TextField("Host",text:$options.hostname,prompt:Text("gateway.example.com"))
            if hidden {
                LabeledContent(L("options.proxy"),value:http.proxy.isEmpty ? "—" : ClientCommand.mask)
                LabeledContent(L("options.query"),value:http.query.isEmpty ? "—" : ClientCommand.mask)
                LabeledContent(L("options.headers"),value:http.headers.isEmpty ? "—" : ClientCommand.mask)
            } else {
                TextField(L("options.proxy"),text:$http.proxy,prompt:Text(verbatim:"http://proxy.example:8080"))
                TextField(L("options.query"),text:$http.query,prompt:Text("key=value"))
                VStack(alignment:.leading,spacing:5) {
                    Text(L("options.headers"))
                    TextEditor(text:$http.headers).font(.system(.body,design:.monospaced))
                        .frame(minHeight:64).border(.quaternary)
                }
            }
        } header: {
            HStack {
                Text(L("options.network"))
                Spacer()
                if http.hasPrivateValues || !options.key.isEmpty {
                    Button(L(hidden ? "command.hidden" : "command.visible")) { hidden.toggle() }.buttonStyle(.link)
                }
            }
        } footer: { Text(L("options.httpHelp")) }
        Section {
            TextField("SNI",text:$options.sni,prompt:Text("tls.example.com"))
            file("options.ca",$options.ca)
            file("options.cert",$options.cert)
            if hidden {
                LabeledContent(L("options.key"),value:options.key.isEmpty ? "—" : ClientCommand.mask)
            } else { file("options.key",$options.key) }
            Toggle(L("options.skipVerify"),isOn:$options.skipVerify)
            Toggle(L("options.unpinned"),isOn:$options.allowUnpinned)
        } header: { Text(L("options.identity")) } footer: {
            if options.skipVerify {
                Label(L("options.skipWarning"),systemImage:"exclamationmark.triangle").foregroundStyle(.orange)
            } else { Text(L("options.tlsHelp")) }
            if options.allowUnpinned { Text(L("options.pinWarning")).foregroundStyle(.orange) }
        }
        Section {
            TextField(L("options.keepalive"),text:$options.keepAlive,prompt:Text("25s"))
            TextField(L("options.maxRetry"),text:$options.maxRetryCount,prompt:Text(L("options.unlimited")))
            TextField(L("options.minDelay"),text:$options.minRetryInterval,prompt:Text("1s"))
            TextField(L("options.maxDelay"),text:$options.maxRetryInterval,prompt:Text("5m"))
        } header: { Text(L("options.retry")) } footer: { Text(L("options.retryHelp")) }
        Section {
            DisclosureGroup(L("options.tuning")) {
                ForEach(ClientVariable.allCases,id:\.self) { variable in
                    TextField(variable.key,text:Binding(
                        get:{ options.environment[variable.key] ?? "" },
                        set:{ options.environment[variable.key] = $0.isEmpty ? nil : $0 }
                    ),prompt:Text(variable.hint))
                    .help(L("options." + variable.rawValue))
                }
                Text(L("options.tuningHelp")).font(.caption).foregroundStyle(.secondary)
            }
        }
        Section {
            Toggle(L("options.verbose"),isOn:$options.verbose)
            Toggle(L("options.pid"),isOn:$options.pid)
        } header: { Text(L("options.diagnostics")) } footer: { Text(L("options.pidHelp")) }
    }
}
