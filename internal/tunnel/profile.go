package tunnel

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/beyond5959/chisel-menu/internal/locale"
	"github.com/beyond5959/chisel-menu/internal/macos"

	"golang.org/x/net/http/httpguts"
)

var (
	uuidPattern = regexp.MustCompile(`^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$`)
	dnsLabel    = regexp.MustCompile(`^[a-zA-Z0-9-]{1,63}$`)
	legacyPin   = regexp.MustCompile(`^(?:[a-f0-9]{2}:){15}[a-f0-9]{2}$`)
)

func uuid() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func NewProfile(source *Profile) Profile {
	id := uuid()
	if source != nil {
		p := *source
		p.ID, p.Name = id, locale.Text("tunnel.copyName", p.Name)
		p.HTTP = HTTPOptions{}
		p.Rules = slices.Clone(p.Rules)
		p.Options.Environment = maps.Clone(p.Options.Environment)
		return p
	}
	return Profile{ID: id, Login: true, Rules: []Rule{{ID: id, Kind: "tcp", Bind: "127.0.0.1", Target: "127.0.0.1", Port: "9000"}},
		Options: ClientOptions{KeepAlive: "25s", MaxRetryInterval: "25s", Environment: map[string]string{}}}
}

func portNumber(value string) int {
	n, err := strconv.ParseUint(value, 10, 16)
	if err != nil || strconv.Itoa(int(n)) != value {
		return 0
	}
	return int(n)
}

func unbracket(h string) string {
	if strings.Contains(h, ":") && strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") {
		return h[1 : len(h)-1]
	}
	return h
}

func validHost(h string) bool {
	if strings.Contains(h, ":") {
		ip, err := netip.ParseAddr(h)
		return err == nil && ip.Is6() && ip.Zone() == ""
	}
	// Chisel treats numeric hosts in the port range as ports.
	if n, _ := strconv.Atoi(h); n > 0 && n <= 65535 || len(h) > 253 {
		return false
	}
	for label := range strings.SplitSeq(h, ".") {
		if !dnsLabel.MatchString(label) || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
	}
	return true
}

func canonical(h string) string {
	if ip, err := netip.ParseAddr(h); err == nil {
		return ip.String()
	}
	return strings.ToLower(h)
}

type listener struct{ host, port, network string }

func (l listener) String() string { return endpoint(l.host, l.port) + "/" + l.network }
func wildcard(h string) bool      { return h == "::" || h == "0.0.0.0" }
func loopback(h string) bool      { return h == "::1" || h == "127.0.0.1" }
func (l listener) overlaps(b listener) bool {
	if l.network != b.network || l.port != b.port {
		return false
	}
	x, y := canonical(l.host), canonical(b.host)
	return x == y || wildcard(x) || wildcard(y) || x == "localhost" && loopback(y) || y == "localhost" && loopback(x)
}

func (l listener) available() bool {
	address := endpoint(l.host, l.port)
	if l.network == "udp" {
		c, err := net.ListenPacket("udp", address)
		if err != nil {
			return false
		}
		c.Close()
	} else {
		c, err := net.Listen("tcp", address)
		if err != nil {
			return false
		}
		c.Close()
	}
	return true
}

func (r Rule) listeners() []listener {
	switch r.Kind {
	case "stdio", "stdioSocks":
		return nil
	case "udpsocks":
		return []listener{{r.Bind, r.Local, "tcp"}, {r.Bind, r.Local, "udp"}}
	case "udp":
		return []listener{{r.Bind, r.Local, "udp"}}
	default:
		return []listener{{r.Bind, r.Local, "tcp"}}
	}
}

func (p Profile) listeners() []listener {
	var out []listener
	for _, r := range p.Rules {
		if !r.Reverse {
			out = append(out, r.listeners()...)
		}
	}
	return out
}

func (p Profile) Conflict(others []Profile) string {
	own := p.listeners()
	for _, other := range others {
		if p.ID == other.ID {
			continue
		}
		existing := other.listeners()
		for _, l := range own {
			if slices.ContainsFunc(existing, l.overlaps) {
				return locale.Text("ports.conflict", l, other.Name)
			}
		}
	}
	return ""
}

func (r Rule) normalized() Rule {
	r.Bind = unbracket(strings.TrimSpace(r.Bind))
	r.Target = unbracket(strings.TrimSpace(r.Target))
	r.Local = strings.TrimSpace(r.Local)
	r.Port = strings.TrimSpace(r.Port)
	return r
}

func (r Rule) validate() error {
	if !slices.Contains(Kinds, r.Kind) {
		return locale.Error("rule.required")
	}
	if r.Stdio() {
		if r.Reverse {
			return locale.Error("rule.stdioLimit")
		}
	} else {
		if portNumber(r.Local) == 0 {
			return locale.Error("rule.listenPortError")
		}
		if !validHost(r.Bind) || r.Bind == "stdio" || r.Bind == "R" {
			return locale.Error("rule.bindError")
		}
	}
	if !r.SOCKS() {
		if portNumber(r.Port) == 0 {
			return locale.Error("rule.targetPortError")
		}
		if !validHost(r.Target) {
			return locale.Error("rule.targetError")
		}
	}
	return nil
}

func checkedRules(rules []Rule) ([]Rule, error) {
	if len(rules) == 0 {
		return nil, locale.Error("rule.required")
	}
	seen := map[string]bool{}
	sockets := map[bool][]listener{}
	hasStdio := false
	out := make([]Rule, len(rules))
	for i, r := range rules {
		id := strings.ToLower(r.ID)
		if !uuidPattern.MatchString(id) || seen[id] {
			return nil, locale.Error("rule.required")
		}
		seen[id] = true
		if r.Stdio() && hasStdio {
			return nil, locale.Error("rule.stdioLimit")
		}
		hasStdio = hasStdio || r.Stdio()
		r = r.normalized()
		if err := r.validate(); err != nil {
			return nil, locale.Error("rule.problem", i+1, err)
		}
		for _, l := range r.listeners() {
			if slices.ContainsFunc(sockets[r.Reverse], l.overlaps) {
				return nil, locale.Error("rule.problem", i+1, locale.Text("rule.duplicate", l))
			}
			sockets[r.Reverse] = append(sockets[r.Reverse], l)
		}
		out[i] = r
	}
	return out, nil
}

func (r Rule) mapping() string {
	left, right := r.Address(), endpoint(r.Target, r.Port)
	if r.Reverse {
		left = "R:" + left
	}
	switch r.Kind {
	case "socks", "stdioSocks":
		right = "socks"
	case "udpsocks":
		right = "udpsocks"
	case "udp":
		right += "/udp"
	}
	return left + ":" + right
}

func (p Profile) Summary() string {
	if len(p.Rules) != 1 {
		return locale.Text("rule.count", len(p.Rules))
	}
	r := p.Rules[0]
	addr := r.Address()
	if r.Reverse {
		addr = "R:" + addr
	}
	return addr + " · " + KindTitle(r.Kind)
}

func controls(s string) bool { return strings.IndexFunc(s, unicode.IsControl) >= 0 }
func spaces(s string) bool   { return strings.IndexFunc(s, unicode.IsSpace) >= 0 }
func parseEndpoint(raw string, schemes ...string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil || !slices.Contains(schemes, u.Scheme) || !strings.HasPrefix(raw, u.Scheme+"://") ||
		!validHost(u.Hostname()) || strings.HasSuffix(u.Host, ":") || strings.ContainsAny(raw, "\\?#") || spaces(raw) || controls(raw) {
		return nil
	}
	if u.Port() != "" && portNumber(u.Port()) == 0 {
		return nil
	}
	return u
}

func (h HTTPOptions) lines() []string {
	var lines []string
	for line := range strings.SplitSeq(h.Headers, "\n") {
		if v := strings.TrimSpace(line); v != "" {
			lines = append(lines, v)
		}
	}
	return lines
}

func (h *HTTPOptions) validate() error {
	h.Proxy, h.Query = strings.TrimSpace(h.Proxy), strings.TrimSpace(h.Query)
	if h.Proxy != "" {
		u := parseEndpoint(h.Proxy, "http", "https", "socks", "socks5", "socks5h")
		if u == nil || u.Path != "" && u.Path != "/" {
			return locale.Error("options.proxyError")
		}
	}
	if strings.Contains(h.Query, "#") || controls(h.Query) || spaces(h.Query) {
		return locale.Error("error.url")
	}
	for _, line := range h.lines() {
		field, _, ok := strings.Cut(line, ":")
		if !ok || !httpguts.ValidHeaderFieldName(field) || controls(line) {
			return locale.Error("options.headerError")
		}
	}
	return nil
}

func validDuration(value string) bool {
	d, err := time.ParseDuration(value)
	return err == nil && d >= 0 && !strings.HasPrefix(value, "-")
}

func validVariable(k, v string) bool {
	if !slices.ContainsFunc(Variables, func(o Variable) bool { return k == "CHISEL_"+o.Key }) {
		return false
	}
	switch k {
	case "CHISEL_WS_READ_LIMIT", "CHISEL_WS_BUFF_SIZE", "CHISEL_UDP_MAX_SIZE", "CHISEL_UDP_MAX_CONNS":
		n, err := strconv.ParseInt(v, 10, 32)
		return err == nil && strconv.FormatInt(n, 10) == v && (n >= 0 || k == "CHISEL_WS_READ_LIMIT")
	default:
		return validDuration(v)
	}
}

func (o ClientOptions) limited() bool { return o.MaxRetryCount != "" && o.MaxRetryCount != "-1" }
func (o *ClientOptions) validate(tls bool) error {
	for _, v := range []*string{&o.KeepAlive, &o.MaxRetryCount, &o.MinRetryInterval, &o.MaxRetryInterval, &o.Hostname, &o.SNI, &o.CA, &o.Cert, &o.Key} {
		*v = strings.TrimSpace(*v)
		if controls(*v) {
			return locale.Error("options.invalid")
		}
	}
	env := map[string]string{}
	for key, v := range o.Environment {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if !validVariable(key, v) {
			return locale.Error("options.envError", key)
		}
		env[key] = v
	}
	o.Environment = env
	for _, d := range []string{o.KeepAlive, o.MinRetryInterval, o.MaxRetryInterval} {
		if d != "" && !validDuration(d) {
			return locale.Error("options.durationError")
		}
	}
	if v := o.MaxRetryCount; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < -1 || strconv.Itoa(n) != v {
			return locale.Error("options.retryError")
		}
	}
	if o.Hostname != "" {
		u := parseEndpoint("https://"+o.Hostname, "https")
		if u == nil || u.User != nil || u.Path != "" {
			return locale.Error("options.hostError")
		}
	}
	if o.SNI != "" && !validHost(unbracket(o.SNI)) {
		return locale.Error("options.hostError")
	}
	if !tls && (o.SkipVerify || o.CA != "" || o.Cert != "" || o.Key != "" || o.SNI != "") {
		return locale.Error("options.tlsError")
	}
	if (o.Cert == "") != (o.Key == "") {
		return locale.Error("options.pairError")
	}
	if o.SkipVerify && o.CA != "" {
		return locale.Error("options.caError")
	}
	for _, path := range []*string{&o.CA, &o.Cert, &o.Key} {
		if strings.HasPrefix(*path, "~/") {
			*path = filepath.Join(macos.UserHome(), (*path)[2:])
		}
		if *path != "" && !filepath.IsAbs(*path) {
			return locale.Error("options.pathError")
		}
	}
	return nil
}

func validFingerprint(s string) bool {
	b, err := base64.StdEncoding.DecodeString(s)
	return err == nil && len(b) == 32 && base64.StdEncoding.EncodeToString(b) == s
}

func (p Profile) needsPassword(old Profile) bool {
	a, b := p.Options, old.Options
	return strings.TrimSpace(p.User) != old.User || strings.TrimSpace(p.Server) != old.Server || strings.TrimSpace(p.Fingerprint) != old.Fingerprint ||
		a.SkipVerify != b.SkipVerify || a.CA != b.CA || a.SNI != b.SNI || a.Hostname != b.Hostname
}

func (p Profile) reconnect(old Profile, password string) bool {
	return password != "" || p.User != old.User || !maps.Equal(p.Options.Environment, old.Options.Environment) || !slices.Equal(p.arguments(), old.arguments())
}

func (p Profile) checked(others []Profile, password string, old *Profile) (Profile, error) {
	p.Name, p.Server = strings.TrimSpace(p.Name), strings.TrimSpace(p.Server)
	p.User, p.Fingerprint = strings.TrimSpace(p.User), strings.TrimSpace(p.Fingerprint)
	if !uuidPattern.MatchString(p.ID) {
		return p, locale.Error("error.id")
	}
	if p.Name == "" || utf8.RuneCountInString(p.Name) > 56 || controls(p.Name) {
		return p, locale.Error("error.name")
	}
	u := parseEndpoint(p.Server, "http", "https", "ws", "wss")
	if u == nil || u.User != nil {
		return p, locale.Error("error.url")
	}
	tls := u.Scheme == "https" || u.Scheme == "wss"
	if err := p.Options.validate(tls); err != nil {
		return p, err
	}
	if err := p.HTTP.validate(); err != nil {
		return p, err
	}
	rules, err := checkedRules(p.Rules)
	if err != nil {
		return p, err
	}
	p.Rules = rules
	if p.Foreground() {
		p.Login = false
	}
	if msg := p.Conflict(others); msg != "" {
		return p, fmt.Errorf("%s", msg)
	}
	for _, other := range others {
		if other.ID != p.ID && strings.EqualFold(other.Name, p.Name) {
			return p, locale.Error("error.duplicateName")
		}
	}
	if p.Fingerprint != "" {
		if !validFingerprint(p.Fingerprint) && !legacyPin.MatchString(p.Fingerprint) {
			return p, locale.Error("error.pin")
		}
	} else if !tls && !p.Options.AllowUnpinned {
		return p, locale.Error("error.pinRequired")
	}
	if strings.Contains(p.User, ":") || spaces(p.User) || controls(p.User) || controls(password) {
		return p, locale.Error("error.credentials")
	}
	if p.User == "" && password != "" {
		return p, locale.Error("error.user")
	}
	if p.User != "" && password == "" && (old == nil || p.needsPassword(*old)) {
		return p, locale.Error("error.password")
	}
	return p, nil
}

func (p Profile) arguments() []string {
	o := p.Options
	args := []string{"client"}
	add := func(flag, v string) {
		if v != "" {
			args = append(args, flag, v)
		}
	}
	add("--keepalive", o.KeepAlive)
	add("--max-retry-count", o.MaxRetryCount)
	add("--min-retry-interval", o.MinRetryInterval)
	add("--max-retry-interval", o.MaxRetryInterval)
	add("--hostname", o.Hostname)
	add("--sni", o.SNI)
	add("--tls-ca", o.CA)
	add("--tls-cert", o.Cert)
	add("--tls-key", o.Key)
	if o.SkipVerify {
		args = append(args, "--tls-skip-verify")
	}
	if o.PID {
		args = append(args, "--pid")
	}
	if o.Verbose {
		args = append(args, "-v")
	}
	add("--fingerprint", p.Fingerprint)
	add("--proxy", p.HTTP.Proxy)
	for _, h := range p.HTTP.lines() {
		add("--header", h)
	}
	server := p.Server
	// The embedded client performs the HTTP(S) to WS(S) conversion itself.
	if strings.HasPrefix(server, "ws") {
		server = "http" + server[2:]
	}
	if p.HTTP.Query != "" {
		server += "?" + p.HTTP.Query
	}
	args = append(args, server)
	for _, r := range p.Rules {
		args = append(args, r.mapping())
	}
	return args
}
