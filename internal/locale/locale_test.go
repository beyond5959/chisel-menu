package locale

import (
	"strings"
	"testing"
)

func TestLocalization(t *testing.T) {
	for _, v := range []struct {
		languages []string
		want      string
	}{
		{[]string{"zh-Hans-CN", "en"}, "zh-Hans"}, {[]string{"zh_HK"}, "zh-Hans"}, {[]string{"fr-FR", "zh-Hant-TW"}, "zh-Hans"},
		{[]string{"en-US", "zh-CN"}, "en"}, {[]string{"de-DE"}, "en"}, {nil, "en"},
	} {
		if got := Resolve("system", v.languages...); got != v.want {
			t.Errorf("%v => %s", v.languages, got)
		}
	}
	en, err := Load("en")
	if err != nil {
		t.Fatal(err)
	}
	zh, err := Load("zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	if len(en) == 0 || len(en) != len(zh) || en["action.add"] != "Add Tunnel" || zh["action.add"] != "添加隧道" {
		t.Fatal("localization table mismatch")
	}
	for key, v := range en {
		if v == "" || zh[key] == "" {
			t.Errorf("missing %s", key)
		}
		for _, marker := range []string{"%@", "{}"} {
			if strings.Count(v, marker) != strings.Count(zh[key], marker) {
				t.Errorf("placeholder mismatch %s", key)
			}
		}
	}
	p := en
	name := "My tunnel %@ 100% / 示例"
	if p.Text("delete.title", name) != "Delete “"+name+"”?" || p.Text("menu.summary", 2, 3) != "2 / 3 connected" {
		t.Fatal("formatting failed")
	}
}
