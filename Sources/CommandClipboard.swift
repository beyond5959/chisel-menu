import AppKit

enum CommandClipboard {
    // Do not use Model.copy: its notification includes the copied text.
    static func write(_ text: String, concealed: Bool, to board: NSPasteboard = .general) -> Bool {
        let item = NSPasteboardItem()
        guard item.setString(text,forType:.string) else { return false }
        // Tell clipboard managers that support this convention to ignore secrets.
        if concealed {
            guard item.setData(Data(),forType:NSPasteboard.PasteboardType("org.nspasteboard.ConcealedType"))
            else { return false }
        }
        board.clearContents()
        return board.writeObjects([item])
    }
}
