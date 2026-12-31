import AppKit
import SwiftUI

private struct CommandText: View {
    let text: String
    var body: some View {
        ScrollView {
            Text(verbatim:text)
                .font(.system(size:12,design:.monospaced)).textSelection(.enabled)
                .fixedSize(horizontal:false,vertical:true)
                .frame(maxWidth:.infinity,alignment:.leading)
                .padding(.horizontal,10).padding(.vertical,8)
        }
        .background(.quaternary.opacity(0.5),in:RoundedRectangle(cornerRadius:7))
    }
}

struct CommandPreview: View {
    let profile: Profile
    let password: String
    let original: Profile?
    let store: Store
    @ViewState private var revealed: String?
    @ViewState private var confirm = false
    @ViewState private var copied = false
    @ViewState private var error = ""

    private func reset() {
        revealed = nil
        error = ""
        copied = false
    }

    private func copy(_ command: String) {
        guard CommandClipboard.write(command,concealed:revealed != nil) else {
            error = L("setup.copyError")
            return
        }
        error = ""
        copied = true
        DispatchQueue.main.asyncAfter(deadline:.now()+2) { copied = false }
    }

    var body: some View {
        let checked = try? profile.commandProfile(password:password)
        let masked = checked.map { ClientCommand.render($0) }
        let sensitive = checked?.hasCommandSecrets == true
        let text = revealed ?? masked
        VStack(alignment:.leading,spacing:7) {
            HStack(spacing:9) {
                Label(L("command.title"),systemImage:"terminal").font(.headline)
                if sensitive {
                    Button {
                        if revealed == nil { confirm = true } else { reset() }
                    } label: {
                        Label(L(revealed == nil ? "command.show" : "command.visible"),
                              systemImage:revealed == nil ? "eye.slash" : "eye")
                    }.buttonStyle(.link).font(.caption)
                        .foregroundStyle(revealed == nil ? Color.secondary : Color.orange)
                }
                Spacer()
                Button {
                    if let text { copy(text) }
                } label: {
                    Label(L(copied ? "command.copied" : sensitive && revealed == nil ? "command.copyMasked" : "command.copy"),
                          systemImage:copied ? "checkmark" : "doc.on.doc")
                }.disabled(text == nil).controlSize(.small)
            }
            if let text {
                CommandText(text:text).frame(height:62)
            } else {
                Text(L("command.incomplete")).font(.callout).foregroundStyle(.secondary)
                    .frame(maxWidth:.infinity,minHeight:36,alignment:.leading)
            }
            if !error.isEmpty { Text(error).font(.caption).foregroundStyle(.red) }
        }
        .onChange(of:profile) { _,_ in reset() }
        .onChange(of:password) { _,_ in reset() }
        .onReceive(NotificationCenter.default.publisher(for:NSApplication.didResignActiveNotification)) { _ in reset() }
        .onDisappear { reset() }
        .alert(L("command.reveal"),isPresented:$confirm) {
            Button(L("action.cancel"),role:.cancel) {}
            Button(L("command.show")) {
                guard let checked else { return }
                reset()
                do { revealed = try store.revealedCommand(checked,password:password,original:original) }
                catch { self.error = L("command.password") }
            }
        } message: { Text(L("command.warning")) }
    }
}

struct CommandImport: View {
    let draft: Profile
    let others: [Profile]
    let apply: (ClientCommand) -> Void
    @Environment(\.dismiss) private var dismiss
    @ViewState private var parsed: ClientCommand?
    @ViewState private var error = ""

    private func paste() {
        parsed = nil
        error = ""
        do {
            let input = NSPasteboard.general.string(forType:.string) ?? ""
            parsed = try ClientCommand.parse(input,into:draft,others:others)
        } catch { self.error = error.localizedDescription }
    }

    var body: some View {
        VStack(alignment:.leading,spacing:14) {
            Label(L("command.import"),systemImage:"terminal").font(.title2.bold())
            if let p = parsed?.profile {
                Text(L("command.review")).foregroundStyle(.secondary)
                    .fixedSize(horizontal:false,vertical:true)
                HStack {
                    Text(L("rule.count",String(p.rules.count))).font(.headline)
                    Spacer()
                    if p.hasCommandSecrets {
                        Label(L("command.masked"),systemImage:"lock.fill").font(.caption).foregroundStyle(.secondary)
                    }
                }
                CommandText(text:ClientCommand.render(p)).frame(height:126)
                if p.rules.contains(where:{ !$0.kind.stdio && !["127.0.0.1","::1","localhost"].contains($0.bind) }) {
                    Label(L("rule.exposed"),systemImage:"exclamationmark.triangle").foregroundStyle(.orange)
                }
                if p.options.skipVerify {
                    Label(L("options.skipWarning"),systemImage:"exclamationmark.triangle").foregroundStyle(.orange)
                }
                if p.fingerprint.isEmpty && (p.server.hasPrefix("http://") || p.server.hasPrefix("ws://")) {
                    Label(L("editor.pinHelp"),systemImage:"info.circle").foregroundStyle(.secondary)
                }
                if !draft.user.isEmpty && p.user.isEmpty {
                    Label(L("command.noAuth"),systemImage:"exclamationmark.triangle").foregroundStyle(.orange)
                }
            } else {
                Text(error).foregroundStyle(.red)
                Text(L("command.example")).foregroundStyle(.secondary)
                CommandText(text:"chisel client https://tunnel.example.com 127.0.0.1:8080:127.0.0.1:80").frame(height:60)
            }
            Divider()
            HStack {
                Button(action:paste) { Label(L("command.again"),systemImage:"doc.on.clipboard") }
                Spacer()
                Button(L("action.cancel")) { dismiss() }.keyboardShortcut(.cancelAction)
                Button(L("command.apply")) {
                    if let parsed { apply(parsed); dismiss() }
                }.keyboardShortcut(.defaultAction).disabled(parsed == nil)
            }
        }.padding(22).frame(width:540).fixedSize(horizontal:false,vertical:true)
            .onAppear(perform:paste)
    }
}
