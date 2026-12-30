package macos

import "github.com/ebitengine/purego/objc"

// ClipboardChangeCount is the synchronous revision missing from MyGo's
// Clipboard API. OnChanged notifications can arrive after the import.
func ClipboardChangeCount() int {
	defer nativePool()()
	board := class("NSPasteboard").Send(sel("generalPasteboard"))
	return objc.Send[int](board, sel("changeCount"))
}
