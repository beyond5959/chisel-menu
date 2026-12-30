// Package tunnel manages forwarding profiles, server access and launchd jobs.
package tunnel

import (
	"net"
	"slices"
	"strings"
)

type Rule struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Reverse bool   `json:"reverse"`
	Bind    string `json:"bind"`
	Local   string `json:"local"`
	Target  string `json:"target"`
	Port    string `json:"port"`
}

func (r Rule) Stdio() bool { return strings.HasPrefix(r.Kind, "stdio") }
func (r Rule) SOCKS() bool {
	return r.Kind == "socks" || r.Kind == "udpsocks" || r.Kind == "stdioSocks"
}

func endpoint(host, port string) string { return net.JoinHostPort(strings.Trim(host, "[]"), port) }
func (r Rule) Address() string {
	if r.Stdio() {
		return "stdio"
	}
	return endpoint(r.Bind, r.Local)
}

func (r Rule) Summary() string {
	left, right := r.Address(), endpoint(r.Target, r.Port)
	if r.Reverse {
		left = "R:" + left
	}
	if r.SOCKS() {
		right = "SOCKS5"
	}
	if r.Kind == "udpsocks" {
		right += " · TCP + UDP"
	}
	if r.Kind == "udp" {
		right += "/udp"
	}
	return left + " → " + right
}

type ClientOptions struct {
	KeepAlive        string            `json:"keepAlive"`
	MaxRetryCount    string            `json:"maxRetryCount"`
	MinRetryInterval string            `json:"minRetryInterval"`
	MaxRetryInterval string            `json:"maxRetryInterval"`
	Hostname         string            `json:"hostname"`
	SNI              string            `json:"sni"`
	CA               string            `json:"ca"`
	Cert             string            `json:"cert"`
	Key              string            `json:"key"`
	SkipVerify       bool              `json:"skipVerify"`
	PID              bool              `json:"pid"`
	Verbose          bool              `json:"verbose"`
	AllowUnpinned    bool              `json:"allowUnpinned"`
	Environment      map[string]string `json:"environment"`
}

type HTTPOptions struct {
	Proxy   string `json:"proxy"`
	Headers string `json:"headers"`
	Query   string `json:"query"`
}

type Profile struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Server      string        `json:"server"`
	Rules       []Rule        `json:"rules"`
	User        string        `json:"user"`
	Fingerprint string        `json:"fingerprint"`
	Login       bool          `json:"login"`
	Options     ClientOptions `json:"options"`
	HTTP        HTTPOptions   `json:"http"`
}

func (p Profile) Foreground() bool {
	for _, r := range p.Rules {
		if r.Stdio() {
			return true
		}
	}
	return false
}

type Snapshot struct {
	State, Latency, Note string
	Loaded               bool
}

type Item struct {
	Profile                           Profile
	Status                            Snapshot
	Command, Folder, LogPath, Summary string
}

var Kinds = []string{"tcp", "udp", "socks", "udpsocks", "stdio", "stdioSocks"}
var titles = []string{"TCP", "UDP", "SOCKS5", "SOCKS5 · TCP + UDP", "stdio → TCP", "stdio → SOCKS5"}
var Variables = []Variable{
	{"WS_TIMEOUT", "45s"}, {"SSH_TIMEOUT", "30s"}, {"SSH_WAIT", "35s"}, {"PING_TIMEOUT", ""},
	{"DIAL_TIMEOUT", "30s"}, {"UDP_DEADLINE", "15s"}, {"WS_READ_LIMIT", "524288"},
	{"WS_BUFF_SIZE", ""}, {"UDP_MAX_SIZE", "9012"}, {"UDP_MAX_CONNS", "100"},
}

type Variable struct{ Key, Hint string }

func KindTitle(kind string) string {
	if i := slices.Index(Kinds, kind); i >= 0 {
		return titles[i]
	}
	return kind
}
