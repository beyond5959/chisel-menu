package app

import (
	"github.com/beyond5959/chisel-menu/internal/locale"
	"github.com/beyond5959/chisel-menu/internal/macos"
	"github.com/beyond5959/chisel-menu/internal/tunnel"

	"github.com/egoist/mygo"
)

type preferences struct {
	Language, Locale, Appearance, Version, ServerVersion, Identifier string
	Strings                                                          locale.Table
}

func readPreferences(op, value string) (preferences, error) {
	language, appearance, tags := macos.Preferences(op, value)
	code := interfaceLocale(language, tags)
	table, err := locale.Load(code)
	if err != nil {
		return preferences{}, err
	}
	locale.Use(table)
	bundle := macos.Installed()
	return preferences{Language: language, Locale: code, Appearance: appearance,
		Version: bundle.Version, ServerVersion: tunnel.ServerVersion(), Identifier: bundle.ID,
		Strings: table}, nil
}

func interfaceLocale(language string, argumentLanguages []string) string {
	if language != "system" || len(argumentLanguages) != 0 {
		return locale.Resolve(language, argumentLanguages...)
	}
	// Respect the per-app language in System Settings before the global list.
	tags := append([]string{mygo.App.ChosenLocale()}, mygo.App.PreferredLanguages()...)
	return locale.Resolve(language, tags...)
}

// Older versions opened the menu with a LaunchAgent. Keep that registration
// until the user switches it off, without registering the same app twice.
func (a *app) refreshLogin() {
	a.login.Set(a.store.HasLegacyAppLogin() || mygo.App.OpenAtLogin())
}

func (a *app) changeLogin() {
	enabled := a.login.Peek()
	defer a.refreshLogin()
	if enabled && a.store.HasLegacyAppLogin() {
		return
	}
	if err := mygo.App.SetOpenAtLogin(enabled); err != nil {
		a.problem.Set(err.Error())
		return
	}
	if !enabled {
		if err := a.store.RemoveLegacyAppLogin(); err != nil {
			a.problem.Set(err.Error())
		}
	}
}
