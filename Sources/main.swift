import SwiftUI
import AppKit

umask(0o077)
let cli = Array(CommandLine.arguments.dropFirst())
if let option = cli.first, option.hasPrefix("--"), option != "--show" {
    let store = Store()
    do {
        switch option {
        case "--worker" where cli.count == 2: try store.worker(cli[1])
        case "--tunnel" where (2...3).contains(cli.count):
            exit(try store.control(cli[1],action:cli.count == 3 ? cli[2] : "status"))
        default: throw Problem(L("cli.invalid"))
        }
        exit(0)
    } catch {
        FileHandle.standardError.write(Data("Chisel Menu · \(error.localizedDescription)\n".utf8))
        exit(1)
    }
}

struct LocalizedContent<Content: View>: View {
    @ObservedObject var model: Model
    let content: Content
    var body: some View {
        content.environment(\.locale, Locale(identifier:model.language.resolved().rawValue))
    }
}

final class AppDelegate: NSObject, NSApplicationDelegate, NSWindowDelegate {
    let model = Model()
    let panel = NSPopover()
    var button: NSStatusItem!
    var window: NSWindow?
    var currentScreen: Screen?
    var iconState = ""

    func updateMenus() {
        let bar = NSMenu()
        let appItem=NSMenuItem(),editItem=NSMenuItem()
        bar.addItem(appItem);bar.addItem(editItem)
        let appMenu=NSMenu(title:"Chisel Menu"), editMenu=NSMenu(title:L("action.edit"))
        appItem.submenu=appMenu;editItem.submenu=editMenu
        appMenu.addItem(withTitle:L("action.closeWindow"),action:#selector(NSWindow.performClose(_:)),keyEquivalent:"w")
        appMenu.addItem(withTitle:L("action.quit"),action:#selector(NSApplication.terminate(_:)),keyEquivalent:"q")
        for (name,action,key) in [(L("action.undo"),"undo:","z"),(L("action.redo"),"redo:","Z"),(L("action.cut"),"cut:","x"),(L("action.copy"),"copy:","c"),(L("action.paste"),"paste:","v"),(L("action.selectAll"),"selectAll:","a")] {
            editMenu.addItem(withTitle:name,action:Selector(action),keyEquivalent:key)
        }
        NSApp.mainMenu=bar
        button.button?.setAccessibilityLabel(L("menu.accessibility"))
        iconState = ""
        refreshIcon()
        window?.title = currentScreen?.title ?? "Chisel Menu"
    }
    @objc func systemLocaleChanged(_ note: Notification) {
        DispatchQueue.main.async { [weak self] in
            guard let self, model.language == .system else { return }
            model.refreshLanguage()
        }
    }
    func applicationDidFinishLaunching(_ notification: Notification) {
        NSApp.setActivationPolicy(.accessory)
        button=NSStatusBar.system.statusItem(withLength:NSStatusItem.variableLength)
        button.button?.target=self
        button.button?.action = #selector(toggle)
        let host = NSHostingController(rootView:LocalizedContent(model:model,content:Panel(model:model)))
        host.sizingOptions = [.preferredContentSize]
        panel.contentViewController=host
        panel.behavior = .transient
        panel.animates=false
        model.display = { [weak self] screen in
            DispatchQueue.main.async { self?.show(screen) }
        }
        model.done = { [weak self] in self?.window?.close() }
        model.update = { [weak self] in self?.refreshIcon() }
        model.expanded = { [weak self] in self?.panel.isShown == true || self?.window?.isVisible == true }
        model.languageChanged = { [weak self] in self?.updateMenus() }
        NotificationCenter.default.addObserver(self,selector:#selector(systemLocaleChanged(_:)),
                                               name:NSLocale.currentLocaleDidChangeNotification,object:nil)
        updateMenus()
        model.begin()
        if ProcessInfo.processInfo.environment["CHISEL_MENU_UPDATED"] == Updates.installed {
            model.didUpdate()
        } else if CommandLine.arguments.contains("--show") {
            DispatchQueue.main.asyncAfter(deadline:.now()+0.65){ [weak self] in self?.toggle() }
        }
    }
    func refreshIcon() {
        let description = L("menu.tooltip", String(model.online), String(model.items.count))
        button.button?.toolTip=description
        let state = model.states.values.contains(where:{$0.state == .retrying || $0.state == .error}) ? "exclamationmark.triangle" : (model.online > 0 ? "link" : "link.badge.plus")
        if iconState != state {
            let icon = NSImage(systemSymbolName:state,accessibilityDescription:L("menu.accessibility")) ??
                       NSImage(systemSymbolName:"link",accessibilityDescription:L("menu.accessibility"))
            icon?.isTemplate=true
            button.button?.image=icon
            iconState=state
        }
    }
    @objc func toggle() {
        if panel.isShown { panel.performClose(nil); return }
        if let window, window.isVisible {
            NSApp.activate(ignoringOtherApps:true)
            window.makeKeyAndOrderFront(nil)
            return
        }
        guard let anchor = button.button else { return }
        model.error=""
        model.refresh()
        NSApp.activate(ignoringOtherApps:true)
        panel.show(relativeTo:anchor.bounds,of:anchor,preferredEdge:.minY)
        panel.contentViewController?.view.window?.makeKey()
    }
    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        if !panel.isShown { toggle() }
        return true
    }
    func show(_ screen: Screen) {
        if model.updating {
            guard case .settings = screen else { return }
        }
        panel.performClose(nil)
        window?.close()
        model.error="";model.notice=""
        let content: AnyView
        switch screen {
        case .editor(let p,let old):
            content=AnyView(Editor(model:model,draft:p,original:old))
        case .info(let p):
            content=AnyView(Details(model:model,p:p))
        case .logs(let p):
            content=AnyView(Logs(model:model,p:p))
        case .settings:
            content=AnyView(Preferences(model:model))
        case .delete(let p):
            content=AnyView(ConfirmDelete(model:model,p:p))
        }
        currentScreen = screen
        let vc = NSHostingController(rootView:LocalizedContent(model:model,content:content))
        let w = NSWindow(contentViewController:vc)
        w.styleMask=[.titled,.closable,.resizable,.miniaturizable]
        if case .settings = screen {
            w.styleMask.insert(.fullSizeContentView)
            w.titleVisibility = .hidden
            w.titlebarAppearsTransparent = true
            w.titlebarSeparatorStyle = .none
            w.isMovableByWindowBackground = true
        }
        w.title=screen.title
        w.isReleasedWhenClosed=false
        w.delegate=self
        w.setContentSize(vc.view.fittingSize)
        w.center()
        w.collectionBehavior.insert(.moveToActiveSpace)
        self.window=w
        NSApp.activate(ignoringOtherApps:true)
        w.makeKeyAndOrderFront(nil)
    }
    func windowWillClose(_ notification: Notification) {
        if notification.object as? NSWindow === window { window=nil; currentScreen=nil }
    }
    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        model.updating ? .terminateCancel : .terminateNow
    }
    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { false }
}

let app=NSApplication.shared
let controller=AppDelegate()
app.delegate=controller
app.run()
