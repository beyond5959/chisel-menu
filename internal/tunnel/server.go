package tunnel

import (
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/beyond5959/chisel-menu/internal/locale"
)

//go:embed installer/setup-*.py
var scripts embed.FS

var Deployments = []string{"systemd", "docker", "compose"}

// Receipt contains the credentials returned by a validated server setup.
type Receipt struct {
	Text, Scope, Password, Fingerprint, User string
}

var ServerVersion = sync.OnceValue(func() string {
	data, _ := scripts.ReadFile("installer/setup-server.py")
	for line := range strings.Lines(string(data)) {
		if s, ok := strings.CutPrefix(line, "VERSION = "); ok {
			v, _ := strconv.Unquote(strings.TrimSpace(s))
			return v
		}
	}
	return ""
})

type grant struct {
	Mode    string `json:"mode"`
	Address string `json:"address"`
}

func (g grant) line() string { return g.Mode + " " + g.Address }

type ServerPlan struct {
	Rules                    []Rule
	Deployment, Bind, Listen string
}

func (plan ServerPlan) grants() []grant {
	var result []grant
	for _, raw := range plan.Rules {
		r := raw.normalized()
		g := grant{r.Kind, endpoint(r.Target, r.Port)}
		switch r.Kind {
		case "stdio":
			g.Mode = "tcp"
		case "stdioSocks":
			g.Mode = "socks"
		}
		if r.Reverse {
			g.Address = "R:" + r.Address()
		} else if r.SOCKS() {
			g.Address = "socks"
		}
		result = append(result, g)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].line() < result[j].line() })
	return slices.Compact(result)
}

func (plan ServerPlan) Scope() string {
	var lines []string
	for _, g := range plan.grants() {
		lines = append(lines, g.line())
	}
	digest := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return base64.StdEncoding.EncodeToString(digest[:])
}

func privateIP(host string) bool {
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Is4() && (ip.IsPrivate() || host == "127.0.0.1")
}

func (plan ServerPlan) Validate() error {
	if !slices.Contains(Deployments, plan.Deployment) {
		return locale.Error("cli.invalid")
	}
	rules, err := checkedRules(plan.Rules)
	if err != nil {
		return err
	}
	if plan.Bind != "" && !privateIP(plan.Bind) {
		return locale.Error("error.listenAddress")
	}
	if portNumber(plan.Listen) < 1024 {
		return locale.Error("error.listenPort")
	}
	gateway := listener{plan.Bind, plan.Listen, "tcp"}
	for _, r := range rules {
		if r.Reverse {
			if slices.ContainsFunc(r.listeners(), gateway.overlaps) {
				return locale.Error("error.samePort")
			}
		} else if !r.SOCKS() {
			if strings.EqualFold(r.Target, "socks") || strings.EqualFold(r.Target, "stdio") {
				return locale.Error("rule.targetError")
			}
			if r.Kind != "udp" && plan.Bind != "" && r.Port == plan.Listen && (plan.Bind == r.Target || plan.Bind == "127.0.0.1" && r.Target == "localhost") {
				return locale.Error("error.samePort")
			}
		}
	}
	return nil
}

func (plan ServerPlan) Command(lang locale.Table) (string, error) {
	if err := plan.Validate(); err != nil {
		return "", err
	}
	keys := "detect address conflict listener existing sensitive platform terminal port remote failed"
	backend := "setup-docker.py"
	if plan.Deployment == "systemd" {
		backend = "setup-systemd.py"
		keys += " download checksum startup systemd verify started"
	} else {
		keys += " docker compose composeFile image containerVerify containerStarted cleanup"
	}
	messages := map[string]string{}
	for _, k := range strings.Fields(keys) {
		messages[k] = lang.Text("installer." + k)
	}
	common, e1 := scripts.ReadFile("installer/setup-server.py")
	installer, e2 := scripts.ReadFile("installer/" + backend)
	if e1 != nil || e2 != nil {
		return "", locale.Error("error.missingScript")
	}
	grants, err := json.MarshalIndent(plan.grants(), "", "  ")
	if err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(messages, "", "  ")
	if err != nil {
		return "", err
	}
	body := strings.TrimSpace(string(common))
	for marker, value := range map[string]string{
		"GRANTS = []  # Server permissions":         "GRANTS = " + string(grants),
		"messages = {}  # Localized by Chisel Menu": "messages = " + string(data),
		"# Selected deployment backend":             "DEPLOYMENT = " + strconv.Quote(plan.Deployment) + "\n" + strings.TrimSpace(string(installer)),
	} {
		if strings.Count(body, marker) != 1 {
			return "", locale.Error("error.missingScript")
		}
		body = strings.Replace(body, marker, value, 1)
	}
	host := plan.Bind
	if host == "" {
		host = "auto"
	}
	return fmt.Sprintf("sudo /usr/bin/python3 -I - %s %s <<'CHISEL_MENU'\n%s\nCHISEL_MENU", host, plan.Listen, body), nil
}

type credentials struct {
	Host, User, Password, Fingerprint string
	Port                              int
	Scope, Target                     *string
}

var passwordPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

func (plan ServerPlan) Parse(text string) (Receipt, error) {
	if err := plan.Validate(); err != nil {
		return Receipt{}, err
	}
	line := strings.TrimSpace(text)
	payload, ok := strings.CutPrefix(line, "CHISEL1:")
	if !ok || len(line) >= 2048 || strings.ContainsAny(payload, "\n\r") {
		return Receipt{}, locale.Error("error.result")
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	var c credentials
	if err != nil || json.Unmarshal(data, &c) != nil || !privateIP(c.Host) || c.User != "chisel-menu" || !passwordPattern.MatchString(c.Password) || !validFingerprint(c.Fingerprint) {
		return Receipt{}, locale.Error("error.result")
	}
	scope := plan.Scope()
	matches := c.Scope != nil && c.Target == nil && *c.Scope == scope
	// Legacy installers only granted access to a single TCP target.
	if c.Scope == nil && c.Target != nil && len(plan.Rules) == 1 {
		r := plan.Rules[0]
		matches = r.Kind == "tcp" && !r.Reverse && *c.Target == plan.grants()[0].Address
	}
	if !matches || c.Port != portNumber(plan.Listen) || plan.Bind != "" && c.Host != plan.Bind {
		return Receipt{}, locale.Error("error.mismatch")
	}
	return Receipt{Text: locale.Text("setup.imported", c.Host, c.Port), Scope: scope, User: c.User, Password: c.Password, Fingerprint: c.Fingerprint}, nil
}
