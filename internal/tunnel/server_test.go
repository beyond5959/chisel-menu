package tunnel

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/beyond5959/chisel-menu/internal/locale"
)

func testRule(kind, local, target, port string, reverse bool) Rule {
	return Rule{ID: uuid(), Kind: kind, Bind: "127.0.0.1", Local: local, Target: target, Port: port, Reverse: reverse}
}

func testPlan() ServerPlan {
	return ServerPlan{[]Rule{testRule("tcp", "19000", "127.0.0.1", "9000", false)}, "systemd", "", "8080"}
}

func multiPlan() ServerPlan {
	plan := testPlan()
	plan.Rules = []Rule{
		testRule("tcp", "19000", "127.0.0.1", "9100", false), testRule("udp", "19000", "127.0.0.1", "9100", false),
		testRule("tcp", "19002", "127.0.0.1", "9100", false), testRule("udp", "19003", "::1", "53", false),
		testRule("socks", "1080", "", "", false), testRule("udpsocks", "1081", "", "", false),
		testRule("tcp", "42002", "private-mac.test", "49199", true), testRule("udp", "42002", "private-mac.test", "49199", true),
		testRule("socks", "42003", "", "", true), testRule("udpsocks", "42004", "", "", true),
	}
	return plan
}

func TestInstallers(t *testing.T) {
	if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(ServerVersion()) {
		t.Fatal("missing installer version")
	}
	save := func(name, body string) {
		t.Helper()
		if dir := os.Getenv("CHISEL_FIXTURE_DIR"); dir != "" {
			if err := os.WriteFile(filepath.Join(dir, "setup-"+name+".sh"), []byte(body+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, method := range Deployments {
		for _, lang := range []string{"en", "zh-Hans"} {
			t.Run(method+"/"+lang, func(t *testing.T) {
				values, err := locale.Load(lang)
				if err != nil {
					t.Fatal(err)
				}
				for _, plan := range []ServerPlan{testPlan(), multiPlan()} {
					plan.Deployment = method
					body, err := plan.Command(values)
					if err != nil {
						t.Fatal(err)
					}
					if !strings.HasPrefix(body, "sudo /usr/bin/python3 -I - auto 8080 <<'CHISEL_MENU'\n") || !strings.Contains(body, `DEPLOYMENT = "`+method+`"`) ||
						strings.Contains(body, "systemctl") != (method == "systemd") || strings.Contains(body, "docker.io/jpillora/chisel") == (method == "systemd") {
						t.Fatal("wrong installer backend")
					}
					for _, private := range []string{"private-mac.test", "49199", "19000", "installer.detect"} {
						if strings.Contains(body, private) {
							t.Fatalf("unexpected installer content %s", private)
						}
					}
					if len(plan.Rules) > 1 {
						if lang == "en" {
							save("multi-"+method, body)
						}
					} else {
						save(method+"-"+lang, body)
						if method == "systemd" && lang == "en" {
							save("command", body)
						}
					}
				}
			})
		}
	}
}

func TestServerGrants(t *testing.T) {
	plan := multiPlan()
	scope := plan.Scope()
	if len(plan.grants()) != 9 {
		t.Fatal(plan.grants())
	}
	slices.Reverse(plan.Rules)
	if plan.Scope() != scope {
		t.Fatal("ordering changed grants")
	}
	plan.Rules[0].Kind = "socks"
	if plan.Scope() == scope {
		t.Fatal("mode change accepted")
	}
	for _, host := range []string{"10.1.2.3", "127.0.0.1", "172.16.0.1", "172.31.255.255", "192.168.0.1"} {
		if !privateIP(host) {
			t.Error(host)
		}
	}
	for _, host := range []string{"127.0.0.2", "10.1.1.01", "192.169.1.1", "172.32.0.1", "172.15.0.1", "0.0.0.0", "::1", "8.8.8.8"} {
		if privateIP(host) {
			t.Error(host)
		}
	}
	for _, value := range []string{"", "socks", "STDIO", "-v", "x;id", "$(id)", "x..y", "10.0.0.1\nCHISEL_MENU", "a/b"} {
		p := testPlan()
		p.Rules[0].Target = value
		if _, err := p.Command(locale.Table{}); err == nil {
			t.Errorf("accepted target %q", value)
		}
	}
	for _, value := range []string{"", "80", "0001", "8080;exit", "65536"} {
		p := testPlan()
		p.Listen = value
		if _, err := p.Command(locale.Table{}); err == nil {
			t.Errorf("accepted port %q", value)
		}
	}
	p := testPlan()
	p.Bind = "127.0.0.1"
	p.Rules[0].Port = "8080"
	if p.Validate() == nil {
		t.Fatal("gateway and destination overlap")
	}
	p.Rules[0] = testRule("udpsocks", "8080", "", "", true)
	if p.Validate() == nil {
		t.Fatal("gateway and reverse listener overlap")
	}
	p.Rules[0] = testRule("udp", "8080", "localhost", "53", true)
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSetupReceipt(t *testing.T) {
	p := testPlan()
	scope, target := p.Scope(), "127.0.0.1:9000"
	c := credentials{Host: "10.2.3.4", Port: 8080, User: "chisel-menu", Password: strings.Repeat("a", 43), Scope: &scope, Fingerprint: base64.StdEncoding.EncodeToString(make([]byte, 32))}
	token := func(c credentials) string {
		b, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		return "CHISEL1:" + base64.StdEncoding.EncodeToString(b)
	}
	if r, err := p.Parse(token(c)); err != nil || r.Scope != scope || r.Password != c.Password {
		t.Fatal("receipt rejected", err)
	}
	for name, change := range map[string]func(*credentials){
		"wrong port":     func(c *credentials) { c.Port++ },
		"public address": func(c *credentials) { c.Host = "203.0.113.1" },
		"bad username":   func(c *credentials) { c.User = "other" },
		"bad password":   func(c *credentials) { c.Password = strings.Repeat("*", 43) },
		"bad pin":        func(c *credentials) { c.Fingerprint = "invalid" },
		"both grants":    func(c *credentials) { c.Target = &target },
		"wrong scope":    func(c *credentials) { c.Scope = &target },
	} {
		t.Run(name, func(t *testing.T) {
			bad := c
			change(&bad)
			if _, err := p.Parse(token(bad)); err == nil {
				t.Error("invalid receipt accepted")
			}
		})
	}
	c.Scope, c.Target = nil, &target
	if _, err := p.Parse(token(c)); err != nil {
		t.Fatal(err)
	}
	p.Rules[0].Kind = "udp"
	if _, err := p.Parse(token(c)); err == nil {
		t.Error("legacy receipt authorized UDP")
	}
}
