package tunnel

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/beyond5959/chisel-menu/internal/locale"
)

type socket struct{ network, Address, state string }

func (f socket) matches(l listener) bool {
	if !strings.EqualFold(f.network, l.network) || l.network == "tcp" && f.state != "LISTEN" || strings.Contains(f.Address, "->") {
		return false
	}
	host, ok := strings.CutSuffix(f.Address, ":"+l.port)
	if !ok {
		return false
	}
	if host == "*" {
		return wildcard(canonical(l.host))
	}
	if !strings.Contains(l.host, ":") && strings.IndexFunc(l.host, unicode.IsLetter) >= 0 {
		return true
	}
	return canonical(unbracket(host)) == canonical(l.host)
}

// lsof fields belong to the most recent file descriptor, never the whole process.
func sockets(pid string) (string, error) {
	b, err := exec.Command("/usr/sbin/lsof", "-nP", "-a", "-p", pid, "-i", "-FfpPnT").Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		err = nil
	}
	return string(b), err
}

func parseSockets(text string) []socket {
	var files []socket
	for line := range strings.SplitSeq(text, "\n") {
		if len(line) == 0 {
			continue
		}
		if line[0] == 'f' {
			files = append(files, socket{})
		}
		if len(files) == 0 {
			continue
		}
		f := &files[len(files)-1]
		switch line[0] {
		case 'P':
			f.network = line[1:]
		case 'n':
			f.Address = line[1:]
		case 'T':
			if v, ok := strings.CutPrefix(line, "TST="); ok {
				f.state = v
			}
		}
	}
	return files
}

var (
	connectionEvent = regexp.MustCompile(`Connected \(Latency|Retrying in|Connection error|Disconnected|Connecting to|Give up`)
	latencyPattern  = regexp.MustCompile(`Connected \(Latency ([^)]+)\)`)
	logAuth         = regexp.MustCompile(`(?i)\b((?:https?|wss?|socks5?h?)://)[^/\s@]+@`)
	logQuery        = regexp.MustCompile(`(?i)\b((?:https?|wss?)://[^?\s]+)\?\S+`)
)

func (p Profile) displayLog(raw string) string {
	raw = logAuth.ReplaceAllString(raw, "$1•••@")
	raw = logQuery.ReplaceAllString(raw, "$1?•••")
	for _, header := range p.HTTP.lines() {
		key, _, _ := strings.Cut(header, ":")
		pattern := regexp.MustCompile("(?i)" + regexp.QuoteMeta(header))
		raw = pattern.ReplaceAllStringFunc(raw, func(string) string { return key + ": •••" })
	}
	return raw
}

func readTail(path string, limit int64) string {
	f, err := openFile(path, false)
	if err != nil {
		return ""
	}
	defer f.Close()
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return ""
	}
	if _, err = f.Seek(max(0, size-limit), io.SeekStart); err != nil {
		return ""
	}
	b, _ := io.ReadAll(io.LimitReader(f, limit))
	text := strings.ToValidUTF8(string(b), "�")
	if size > limit {
		_, text, _ = strings.Cut(text, "\n")
	}
	return text
}

func running(p Profile, raw, log string) Snapshot {
	files := parseSockets(raw)
	var last, issue, latency string
	for line := range strings.SplitSeq(log, "\n") {
		if connectionEvent.MatchString(line) {
			last = line
		}
		if strings.Contains(strings.ToLower(line), "error") || strings.Contains(line, "failed") {
			issue = line
		}
	}
	if m := latencyPattern.FindStringSubmatch(last); m != nil {
		latency = m[1]
	}
	established := slices.ContainsFunc(files, func(f socket) bool {
		return f.network == "TCP" && f.state == "ESTABLISHED" && strings.Contains(f.Address, "->")
	})
	if established && (last == "" || latency != "") {
		for _, l := range p.listeners() {
			if !slices.ContainsFunc(files, func(f socket) bool { return f.matches(l) }) {
				return Snapshot{State: "error", Loaded: true, Note: locale.Text("state.listener", l)}
			}
		}
		if v, ok := strings.CutSuffix(latency, "ms"); ok {
			if ms, err := strconv.ParseFloat(v, 64); err == nil {
				latency = fmt.Sprintf("%.0f ms", max(ms, 1))
			}
		}
		return Snapshot{State: "connected", Latency: latency, Loaded: true}
	}
	if issue == "" {
		issue = locale.Text("state.opening")
	}
	note := []rune(p.displayLog(issue))
	return Snapshot{State: "retrying", Loaded: true, Note: string(note[max(0, len(note)-160):])}
}

func (s Store) snapshot(p Profile) Snapshot {
	if p.Foreground() {
		return Snapshot{State: "foreground", Note: locale.Text("rule.foreground")}
	}
	job, loaded, err := s.job(p)
	if err != nil {
		return Snapshot{State: "error", Note: locale.Text("state.unreadable")}
	}
	if !loaded {
		return Snapshot{State: "stopped"}
	}
	pid := jobPID.FindStringSubmatch(job)
	if pid == nil {
		if p.Options.limited() && strings.Contains(job, "last exit code") {
			return Snapshot{State: "error", Note: locale.Text("state.exited")}
		}
		return Snapshot{State: "retrying", Loaded: true, Note: locale.Text("state.waiting")}
	}
	raw, err := sockets(pid[1])
	if err != nil {
		return Snapshot{State: "error", Note: err.Error()}
	}
	return running(p, raw, readTail(s.file(p, "client.log"), 16384))
}
