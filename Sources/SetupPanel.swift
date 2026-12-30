import AppKit
import SwiftUI

struct SetupPanel: View {
    @Binding var setup: ServerSetup
    @Binding var draft: Profile
    @Binding var password: String
    @Binding var imported: ServerSetup.Receipt?
    let linkedPort: Bool
    let editRules: () -> Void
    @Environment(\.dismiss) private var dismiss
    @ViewState private var preview = false
    @ViewState private var copied = false
    @ViewState private var error = ""
    @ViewState private var confirm = false

    private func applyPort() {
        if setup.singleTarget { draft.rules[0].port = setup.rules[0].port.clean }
    }

    private var targetPort: Binding<String> {
        Binding(get:{ setup.rules[0].port },set:{ port in
            setup.rules[0].port = port
            if linkedPort { setup.rules[0].local = port }
        })
    }

    private func copy() {
        do {
            let command = try setup.command()
            let board = NSPasteboard.general
            board.clearContents()
            guard board.setString(command, forType:.string) else { throw Problem(L("setup.copyError")) }
            applyPort()
            error = ""
            copied = true
        } catch { self.error = error.localizedDescription }
    }

    private func paste() {
        do {
            let board = NSPasteboard.general
            let count = board.changeCount
            let result = try setup.parse(board.string(forType:.string) ?? "")
            applyPort()
            draft.user = result.user
            draft.fingerprint = result.fingerprint
            password = result.password
            imported = ServerSetup.Receipt(message:L("setup.imported",result.host,String(result.port)),scope:setup.scope)
            if count == board.changeCount { board.clearContents() }
            dismiss()
        } catch { self.error = error.localizedDescription }
    }

    private var fields: some View {
        Form {
            Section {
                Picker(L("setup.deployment"), selection:$setup.deployment) {
                    ForEach(ServerSetup.Deployment.allCases, id:\.self) { method in
                        Text(method.title).tag(method)
                    }
                }.pickerStyle(.segmented)
                HStack {
                    Text(L("rule.count", String(setup.rules.count))).fontWeight(.medium)
                    Spacer()
                    Button(L("setup.editRules")) { applyPort(); dismiss(); editRules() }.buttonStyle(.link)
                }
                ForEach(setup.rules) { rule in
                    HStack {
                        Text(rule.kind.title).font(.caption).foregroundStyle(.secondary)
                        Spacer()
                        Text(rule.summary).font(.system(.caption,design:.monospaced)).textSelection(.enabled)
                            .multilineTextAlignment(.trailing)
                    }
                }
                if setup.singleTarget {
                    TextField(L("ports.remote"),text:targetPort,prompt:Text(L("ports.remoteHint")))
                }
                if setup.needsReverse || setup.needsSocks {
                    LabeledContent(L("setup.flags")) {
                        Text([setup.needsReverse ? "--reverse" : "",setup.needsSocks ? "--socks5" : ""]
                            .filter { !$0.isEmpty }.joined(separator:"  ")).monospaced()
                    }
                }
                DisclosureGroup {
                    TextField(L("setup.bind"), text:$setup.bind, prompt:Text(L("setup.autoIPv4")))
                    TextField(L("setup.port"), text:$setup.listen, prompt:Text("8080"))
                    Text(L("setup.example"))
                        .font(.caption).foregroundStyle(.secondary)
                } label: {
                    HStack {
                        Text(L("setup.listener"))
                        Spacer()
                        Text("\(setup.bind.clean.isEmpty ? L("setup.auto") : setup.bind.clean) · \(setup.listen.clean)")
                            .foregroundStyle(.secondary).lineLimit(1)
                    }
                }
            } header: {
                Text(L("setup.confirm"))
            } footer: {
                VStack(alignment:.leading,spacing:5) {
                    Text(L("setup.scope"))
                    if setup.needsReverse { Text(L("setup.reverseScope")) }
                    if setup.needsSocks { Text(L("setup.socksScope")) }
                    if setup.rules.contains(where:{ $0.reverse && $0.kind.socks }) {
                        Text(L("setup.reverseSocks"))
                    }
                    if setup.needsLowPorts { Text(L("setup.lowPorts")) }
                    if setup.rules.contains(where:{ $0.reverse && !["127.0.0.1","::1","[::1]","localhost"].contains($0.bind.clean) }) {
                        Label(L("rule.exposed"),systemImage:"exclamationmark.triangle").foregroundStyle(.orange)
                    }
                }.fixedSize(horizontal:false,vertical:true)
            }
            Section {
                HStack {
                    Label("Chisel \(ServerSetup.version) · x86_64 / ARM64",systemImage:"server.rack")
                    Spacer()
                    Button(L("setup.preview")) { preview = true }.disabled(setup.issue != nil)
                }
                Text(setup.deployment == .systemd ? L("setup.runHelp") : L("setup.containerHelp"))
                    .font(.callout).foregroundStyle(.secondary).fixedSize(horizontal:false,vertical:true)
            } header: {
                Text(L("setup.run"))
            } footer: {
                Text(setup.deployment.requirements)
            }
            Section {
                HStack {
                    Text(L("setup.fill"))
                    Spacer()
                    Button(L("setup.paste")) {
                        if draft.user.isEmpty && password.isEmpty && draft.fingerprint.isEmpty {
                            paste()
                        } else { confirm = true }
                    }.disabled(setup.issue != nil)
                    .confirmationDialog(L("setup.replacePrompt"),isPresented:$confirm,titleVisibility:.visible) {
                        Button(L("setup.replace")) { paste() }
                        Button(L("action.cancel"),role:.cancel) {}
                    }
                }
            } header: {
                Text(L("setup.copyResult"))
            } footer: {
                Text(L("setup.sensitive"))
            }
        }.formStyle(.grouped).autocorrectionDisabled()
    }

    var body: some View {
        VStack(spacing:0) {
            HStack(spacing:10) {
                Image(systemName:"terminal").font(.title2).foregroundStyle(.tint)
                Text(preview ? L("setup.previewTitle") : L("setup.title")).font(.title3.weight(.semibold))
                if preview { Text(setup.deployment.title).foregroundStyle(.secondary) }
                Spacer()
            }.padding(EdgeInsets(top:18,leading:22,bottom:14,trailing:22))
            Divider()
            if preview {
                ScrollView([.horizontal,.vertical]) {
                    Text(verbatim:(try? setup.command()) ?? L("setup.unavailable"))
                        .font(.system(size:11,design:.monospaced)).textSelection(.enabled)
                        .fixedSize().padding()
                }.frame(maxWidth:.infinity,maxHeight:.infinity,alignment:.topLeading)
            } else { fields }
            Divider()
            HStack(spacing:10) {
                if let issue = setup.issue ?? (error.isEmpty ? nil : error) {
                    Text(issue).font(.caption).foregroundStyle(.red).lineLimit(3)
                } else if copied {
                    Label(L("setup.copied"),systemImage:"checkmark.circle.fill")
                        .font(.caption).foregroundStyle(.green)
                }
                Spacer(minLength:0)
                Button(preview ? L("action.back") : L("action.close")) {
                    if preview { preview = false } else { dismiss() }
                }.keyboardShortcut(.cancelAction)
                Button(action:copy) {
                    Label(L("setup.copy"),systemImage:"doc.on.doc")
                }.buttonStyle(.borderedProminent).keyboardShortcut(.defaultAction)
                    .disabled(setup.issue != nil)
            }.padding(.horizontal,20).frame(minHeight:58)
        }.frame(width:570,height:650)
            .onChange(of:setup) { _,_ in copied = false; error = "" }
    }
}
