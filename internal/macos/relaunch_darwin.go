package macos

import (
	"os"
	"time"

	"github.com/beyond5959/chisel-menu/internal/locale"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

// Relaunch must verify the exact replacement before the installer can commit.
// App.Relaunch quits first and Shell.LaunchExecutable returns no process handle.
func Relaunch(app, version string) error {
	running := openApplication(app, version)
	if running == 0 {
		return locale.Error("updates.launchFailed")
	}
	defer nativePool()()
	defer running.Send(sel("release"))
	return waitForMenu(running, app, ProductionID)
}

// The caller owns the returned NSRunningApplication.
func openApplication(app, version string) objc.ID {
	// NSWorkspace copies the completion block. Retain the application until
	// the verifying goroutine has finished checking its identity and state.
	started := make(chan objc.ID)
	expired := make(chan struct{})
	defer close(expired)
	mygo.RunOnMain(func() {
		defer nativePool()()
		config := class("NSWorkspaceOpenConfiguration").Send(sel("configuration"))
		config.Send(sel("setCreatesNewApplicationInstance:"), true)
		config.Send(sel("setActivates:"), false)
		env := class("NSDictionary").Send(sel("dictionaryWithObject:forKey:"), ns(version), ns("CHISEL_MENU_UPDATED"))
		config.Send(sel("setEnvironment:"), env)
		url := class("NSURL").Send(sel("fileURLWithPath:"), ns(app))
		block := objc.NewBlock(func(_ objc.Block, running, err objc.ID) {
			if err != 0 {
				running = 0
			}
			retained := running.Send(sel("retain"))
			select {
			case started <- retained:
			case <-expired:
				retained.Send(sel("release"))
			}
		})
		defer block.Release()
		class("NSWorkspace").Send(sel("sharedWorkspace")).Send(sel("openApplicationAtURL:configuration:completionHandler:"), url, config, block)
	})
	select {
	case running := <-started:
		return running
	case <-time.After(30 * time.Second):
		return 0
	}
}

func waitForMenu(running objc.ID, app, identifier string) error {
	pid := objc.Send[int32](running, sel("processIdentifier"))
	if pid <= 0 || int(pid) == os.Getpid() || str(running.Send(sel("bundleIdentifier"))) != identifier || str(running.Send(sel("bundleURL")).Send(sel("path"))) != app {
		return locale.Error("updates.launchFailed")
	}
	for range 150 {
		if objc.Send[bool](running, sel("isTerminated")) {
			return locale.Error("updates.launchFailed")
		}
		if objc.Send[bool](running, sel("isFinishedLaunching")) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	running.Send(sel("terminate"))
	return locale.Error("updates.launchFailed")
}
