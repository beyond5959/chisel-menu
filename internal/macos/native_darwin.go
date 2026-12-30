// Package macos supplements MyGo where its public API lacks a macOS operation.
// Keep Objective-C types and direct purego calls inside this package.
package macos

import (
	"cmp"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

const ProductionID = "net.myones.chisel-menu"

var sel = objc.RegisterName

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }
func ns(s string) objc.ID       { return class("NSString").Send(sel("stringWithUTF8String:"), s) }
func str(id objc.ID) string {
	if id == 0 {
		return ""
	}
	return objc.Send[string](id, sel("UTF8String"))
}

var loadFrameworks = sync.OnceFunc(func() {
	// MyGo normally loads AppKit. Standalone fixtures and unit tests can
	// reach Foundation before any MyGo backend has been initialized.
	if class("NSApplication") != 0 {
		return
	}
	if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
		panic(err)
	}
})

// Cocoa autorelease pools belong to a thread. Never carry an autoreleased
// object across this boundary, even when called by a background goroutine.
func nativePool() func() {
	runtime.LockOSThread()
	loadFrameworks()
	pool := class("NSAutoreleasePool").Send(sel("new"))
	return func() { pool.Send(sel("drain")); runtime.UnlockOSThread() }
}

type Bundle struct{ ID, Version, Binary, Minimum string }

// BundleAt also reads staged updates and other bundles. MyGo's App.Version
// describes only the current process, which can still be running the old app.
func BundleAt(path string) Bundle {
	defer nativePool()()
	dict := class("NSDictionary").Send(sel("dictionaryWithContentsOfFile:"), ns(filepath.Join(path, "Contents", "Info.plist")))
	field := func(key string) string {
		v := dict.Send(sel("objectForKey:"), ns(key))
		if !objc.Send[bool](v, sel("isKindOfClass:"), class("NSString")) {
			return ""
		}
		return str(v)
	}
	return Bundle{field("CFBundleIdentifier"), field("CFBundleShortVersionString"), field("CFBundleExecutable"), field("LSMinimumSystemVersion")}
}

var Installed = sync.OnceValue(func() Bundle {
	version := cmp.Or(mygo.App.Version(), "—")
	// MyGo reads the identifier internally but does not expose it.
	defer nativePool()()
	b := class("NSBundle").Send(sel("mainBundle"))
	id := str(b.Send(sel("bundleIdentifier")))
	if !strings.HasPrefix(id, ProductionID+".mygo") {
		id = ProductionID
	}
	return Bundle{ID: id, Version: version}
})

// UserHome must identify the login account independently of $HOME. MyGo's
// PathHome follows the environment, which can differ between a CLI and launchd.
// An isolated store must never gain access to the real account's jobs.
var UserHome = sync.OnceValue(func() string {
	defer nativePool()()
	manager := class("NSFileManager").Send(sel("defaultManager"))
	return str(manager.Send(sel("homeDirectoryForCurrentUser")).Send(sel("path")))
})

// SortByName uses Finder's locale-sensitive, numeric ordering.
func SortByName[T any](items []T, name func(T) string) {
	if len(items) < 2 {
		return
	}
	defer nativePool()()
	names := make(map[string]objc.ID, len(items))
	for _, p := range items {
		n := name(p)
		names[n] = ns(n)
	}
	slices.SortStableFunc(items, func(a, b T) int {
		return objc.Send[int](names[name(a)], sel("localizedStandardCompare:"), names[name(b)])
	})
}
