package macos

import (
	"os"
	"slices"

	"github.com/ebitengine/purego/objc"
)

func preferenceChoice(defaults objc.ID, key, value string, allowed ...string) string {
	if value != "" {
		if value == "system" {
			defaults.Send(sel("removeObjectForKey:"), ns(key))
		} else if slices.Contains(allowed, value) {
			defaults.Send(sel("setObject:forKey:"), ns(value), ns(key))
		}
	}
	v := str(defaults.Send(sel("stringForKey:"), ns(key)))
	if slices.Contains(allowed, v) {
		return v
	}
	return "system"
}

// Preferences keeps the original per-bundle NSUserDefaults keys. MyGo's
// preferences plugin uses a separate JSON file in the app's data directory.
func Preferences(op, value string) (language, appearance string, argumentLanguages []string) {
	defer nativePool()()
	defaults := class("NSUserDefaults").Send(sel("standardUserDefaults"))
	var langValue, appearanceValue string
	switch op {
	case "language":
		langValue = value
	case "appearance":
		appearanceValue = value
	}
	language = preferenceChoice(defaults, "interfaceLanguage", langValue, "en", "zh-Hans")
	appearance = preferenceChoice(defaults, "interfaceAppearance", appearanceValue, "light", "dark")
	// MyGo reads the app and global domains, excluding one-launch overrides
	// in NSArgumentDomain. Let Cocoa parse the list only for that case.
	if language == "system" && slices.Contains(os.Args, "-AppleLanguages") {
		tags := defaults.Send(sel("stringArrayForKey:"), ns("AppleLanguages"))
		for i, n := 0, int(tags.Send(sel("count"))); i < n; i++ {
			argumentLanguages = append(argumentLanguages, str(tags.Send(sel("objectAtIndex:"), i)))
		}
	}
	return language, appearance, argumentLanguages
}
