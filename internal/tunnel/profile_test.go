package tunnel

import (
	"slices"
	"strings"
	"testing"
)

func exampleProfile() Profile {
	p := NewProfile(nil)
	p.Name, p.Server = "Example", "https://example.test"
	p.Rules[0].Local = "15000"
	return p
}

func TestClientArguments(t *testing.T) {
	p := exampleProfile()
	p.Server = "wss://[::1]:8443/path"
	p.Rules = []Rule{
		testRule("tcp", "15000", "127.0.0.1", "80", false), testRule("udp", "15000", "[::1]", "53", false),
		testRule("socks", "1080", "", "", false), testRule("udpsocks", "1081", "", "", false),
		testRule("tcp", "15000", "mac.test", "22", true), testRule("udp", "15000", "127.0.0.1", "53", true),
		testRule("socks", "1080", "", "", true), testRule("udpsocks", "1081", "", "", true),
	}
	p.Rules[2].Bind = "::1"
	p.Options = ClientOptions{KeepAlive: "0s", MaxRetryCount: "0", MinRetryInterval: "200ms", MaxRetryInterval: "2m30s",
		Hostname: "origin.test:8443", SNI: "front.test", CA: "/tmp/ca file", Cert: "/tmp/cert", Key: "/tmp/key", PID: true, Verbose: true}
	p.HTTP = HTTPOptions{Proxy: "socks5h://user:my%23pass@127.0.0.1:3128", Headers: "Foo: abc\nAuthorization: Bearer fixture", Query: "token=private"}
	p, err := p.checked(nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"client", "--keepalive", "0s", "--max-retry-count", "0", "--min-retry-interval", "200ms",
		"--max-retry-interval", "2m30s", "--hostname", "origin.test:8443", "--sni", "front.test",
		"--tls-ca", "/tmp/ca file", "--tls-cert", "/tmp/cert", "--tls-key", "/tmp/key", "--pid", "-v",
		"--proxy", p.HTTP.Proxy, "--header", "Foo: abc", "--header", "Authorization: Bearer fixture",
		"https://[::1]:8443/path?token=private", "127.0.0.1:15000:127.0.0.1:80",
		"127.0.0.1:15000:[::1]:53/udp", "[::1]:1080:socks", "127.0.0.1:1081:udpsocks",
		"R:127.0.0.1:15000:mac.test:22", "R:127.0.0.1:15000:127.0.0.1:53/udp",
		"R:127.0.0.1:1080:socks", "R:127.0.0.1:1081:udpsocks"}
	if !slices.Equal(p.arguments(), expected) || len(p.listeners()) != 5 {
		t.Fatal("client arguments or listeners changed")
	}
	other := exampleProfile()
	if p.Conflict([]Profile{other}) == "" {
		t.Fatal("overlap missed")
	}
	other.Rules[0].Reverse = true
	if p.Conflict([]Profile{other}) != "" {
		t.Fatal("reserved remote port on Mac")
	}
	other.Rules[0] = testRule("udp", "1081", "localhost", "80", false)
	if p.Conflict([]Profile{other}) == "" {
		t.Fatal("UDP SOCKS overlap missed")
	}
	other.Rules[0].Bind = "127.0.0.2"
	if p.Conflict([]Profile{other}) != "" {
		t.Fatal("unrelated listener")
	}
	history := p.displayLog("wss://old.test:443/path?token=private via http://alice:oldPass@localhost:8080\n" + p.HTTP.Proxy + "\nauthorization: Bearer fixture")
	for _, v := range []string{"private", "oldPass", "my%23pass", "fixture"} {
		if strings.Contains(history, v) {
			t.Fatal("credentials in log")
		}
	}
}

func TestProfileValidation(t *testing.T) {
	for _, bad := range []string{"socks://abc", "https://usr:pass@abc", "https://abc:70000", "http://abc", "ws://abc", "https://abc?a=123", "https://x x", "https://abc#", "https://host:/path", "https://example.org\\bad"} {
		p := exampleProfile()
		p.Server = bad
		if _, err := p.checked(nil, "", nil); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	for _, bad := range []string{"0", "0123", "65536", "-1", "22:80", "abc", ""} {
		if portNumber(bad) != 0 {
			t.Errorf("accepted port %q", bad)
		}
	}
	for name, change := range map[string]func(*Profile){
		"name":          func(p *Profile) { p.Name = strings.Repeat("名", 57) },
		"missing rules": func(p *Profile) { p.Rules = nil },
		"duplicate id":  func(p *Profile) { p.Rules = append(p.Rules, p.Rules[0]) },
		"duplicate wildcard": func(p *Profile) {
			r := testRule("tcp", "15000", "localhost", "90", false)
			r.Bind = "0.0.0.0"
			p.Rules = append(p.Rules, r)
		},
		"multiple stdio": func(p *Profile) {
			p.Rules = []Rule{testRule("stdio", "", "localhost", "22", false), testRule("stdioSocks", "", "", "", false)}
		},
		"reverse stdio":      func(p *Profile) { p.Rules[0].Kind = "stdio"; p.Rules[0].Reverse = true },
		"reserved":           func(p *Profile) { p.Rules[0].Bind = "stdio" },
		"bad v6":             func(p *Profile) { p.Rules[0].Target = "[bad:host]" },
		"numeric":            func(p *Profile) { p.Rules[0].Target = "12" },
		"invalid target":     func(p *Profile) { p.Rules[0].Target = "a:8000/udp" },
		"unknown kind":       func(p *Profile) { p.Rules[0].Kind = "https" },
		"bad proxy":          func(p *Profile) { p.HTTP.Proxy = "file:///tmp/a" },
		"bad header":         func(p *Profile) { p.HTTP.Headers = "No colon" },
		"control header":     func(p *Profile) { p.HTTP.Headers = "Foo: a\rInjected: yes" },
		"bad query":          func(p *Profile) { p.HTTP.Query = "key=bad value" },
		"TLS trust":          func(p *Profile) { p.Options.SkipVerify = true; p.Options.CA = "/tmp/a" },
		"TLS pair":           func(p *Profile) { p.Options.Cert = "/tmp/a" },
		"relative path":      func(p *Profile) { p.Options.CA = "../key" },
		"hostname":           func(p *Profile) { p.Options.Hostname = "host/path" },
		"SNI":                func(p *Profile) { p.Options.SNI = "host/path" },
		"duration":           func(p *Profile) { p.Options.KeepAlive = "0.5" },
		"negative":           func(p *Profile) { p.Options.MinRetryInterval = "-1s" },
		"overflow":           func(p *Profile) { p.Options.MaxRetryInterval = "10000000000h" },
		"negative retry":     func(p *Profile) { p.Options.MaxRetryCount = "-2" },
		"float retry":        func(p *Profile) { p.Options.MaxRetryCount = "3.0" },
		"unknown env":        func(p *Profile) { p.Options.Environment["DYLD_INSERT_LIBRARIES"] = "bad" },
		"invalid count":      func(p *Profile) { p.Options.Environment["CHISEL_UDP_MAX_CONNS"] = "20s" },
		"invalid timeout":    func(p *Profile) { p.Options.Environment["CHISEL_WS_TIMEOUT"] = "oops" },
		"invalid pin":        func(p *Profile) { p.Fingerprint = "abcd" },
		"missing credential": func(p *Profile) { p.User = "example" },
	} {
		t.Run(name, func(t *testing.T) {
			p := exampleProfile()
			change(&p)
			if _, err := p.checked(nil, "", nil); err == nil {
				t.Error("invalid profile accepted")
			}
		})
	}
	p := exampleProfile()
	p.Server = "http://localhost"
	p.Options.AllowUnpinned = true
	p.Options.Environment = map[string]string{"CHISEL_WS_READ_LIMIT": "-1", "CHISEL_WS_TIMEOUT": "1m", "CHISEL_UDP_MAX_CONNS": "20"}
	if _, err := p.checked(nil, "", nil); err != nil {
		t.Fatal(err)
	}
}

func TestSocketStatus(t *testing.T) {
	p := exampleProfile()
	p.Rules = append(p.Rules, testRule("udp", "15000", "localhost", "53", false))
	const upstream = "p200\nf5\nPTCP\nn127.0.0.1:50000->192.0.2.1:443\nTST=ESTABLISHED\n"
	const tcp = "f6\nPTCP\nn127.0.0.1:15000\nTST=LISTEN\n"
	const udp = "f7\nPUDP\nn127.0.0.1:15000\n"
	const log = "Connected (Latency 0.8ms)"
	for _, tc := range []struct{ name, files, log, state string }{
		{"connected", upstream + tcp + udp, log, "connected"},
		{"missing UDP", upstream + tcp, log, "error"},
		{"missing TCP", upstream + udp, log, "error"},
		{"missing upstream", udp + tcp, log, "retrying"},
		{"disconnected", upstream + udp + tcp, log + "\nDisconnected", "retrying"},
		{"wrong endpoint", upstream + udp + strings.ReplaceAll(tcp, "127.0.0.1", "127.0.0.2"), log, "error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := running(p, tc.files, tc.log)
			if got.State != tc.state || !got.Loaded || got.State == "connected" && got.Latency != "1 ms" {
				t.Error(got)
			}
		})
	}
	p.Rules[0].Reverse = true
	p.Rules[1].Reverse = true
	if got := running(p, upstream, log); got.State != "connected" {
		t.Error(got)
	}
}
