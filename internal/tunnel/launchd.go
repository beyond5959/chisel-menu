package tunnel

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/beyond5959/chisel-menu/internal/locale"
	"github.com/beyond5959/chisel-menu/internal/macos"
)

const plistHeader = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
`

func plistDocument(label string, args []string, entries string) []byte {
	var buf bytes.Buffer
	buf.WriteString(plistHeader + "<key>Label</key><string>")
	xml.EscapeText(&buf, []byte(label))
	buf.WriteString("</string><key>ProgramArguments</key><array>")
	for _, arg := range args {
		buf.WriteString("<string>")
		xml.EscapeText(&buf, []byte(arg))
		buf.WriteString("</string>")
	}
	buf.WriteString("</array><key>RunAtLoad</key><true/>" + entries + "</dict></plist>\n")
	return buf.Bytes()
}

func (s Store) jobData(p Profile) []byte {
	var log bytes.Buffer
	xml.EscapeText(&log, []byte(s.file(p, "client.log")))
	return plistDocument(s.label(p), []string{s.exe, "--worker", p.ID}, fmt.Sprintf(`
<key>KeepAlive</key><%t/>
<key>ProcessType</key><string>Background</string>
<key>ThrottleInterval</key><integer>12</integer>
<key>Umask</key><integer>63</integer>
<key>StandardOutPath</key><string>%s</string>
<key>StandardErrorPath</key><string>%s</string>
`, !p.Options.limited(), log.String(), log.String()))
}

func (s Store) Bundle() string { return filepath.Dir(filepath.Dir(filepath.Dir(s.exe))) }

// The previous menu login item is separate from the per-tunnel jobs.
func (s Store) HasLegacyAppLogin() bool     { return exists(s.appLogin()) }
func (s Store) RemoveLegacyAppLogin() error { return removeFile(s.appLogin()) }

func (s Store) foregroundCommand(p Profile) string {
	return "'" + strings.ReplaceAll(s.exe, "'", `'\''`) + "' --tunnel " + p.ID + " run"
}

func (s Store) checkExecutable(p Profile) error {
	if syscall.Access(s.exe, 1) != nil {
		return locale.Error("error.missing", s.exe)
	}
	for _, path := range []string{p.Options.CA, p.Options.Cert, p.Options.Key} {
		if path == "" {
			continue
		}
		if st, err := os.Stat(path); err != nil || !st.Mode().IsRegular() || syscall.Access(path, 4) != nil {
			return locale.Error("error.missing", path)
		}
	}
	return nil
}

var domain = "gui/" + strconv.Itoa(os.Getuid())
var jobPID = regexp.MustCompile(`(?m)^\s*pid = (\d+)$`)

func (s Store) service(p Profile) string { return domain + "/" + s.label(p) }
func (s Store) job(p Profile) (string, bool, error) {
	if s.home != macos.UserHome() {
		return "", false, nil
	}
	b, err := exec.Command("/bin/launchctl", "print", s.service(p)).CombinedOutput()
	if err == nil {
		return string(b), true, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && (exit.ExitCode() == 113 || bytes.Contains(b, []byte("Could not find service"))) {
		return "", false, nil
	}
	return "", false, locale.Error("error.process")
}

func (s Store) launch(args ...string) error {
	if s.home != macos.UserHome() {
		return locale.Error("error.sandbox")
	}
	b, err := exec.Command("/bin/launchctl", args...).CombinedOutput()
	if err != nil {
		return locale.Error("error.launchctl", args[0], fmt.Sprintf("%.300s", strings.TrimSpace(string(b))))
	}
	return nil
}

func (s Store) start(p Profile) error {
	if p.Foreground() {
		return locale.Error("rule.foreground")
	}
	if err := s.checkExecutable(p); err != nil {
		return err
	}
	_, loaded, err := s.job(p)
	if err != nil {
		return err
	}
	if loaded {
		if p.Options.limited() {
			return s.launch("kickstart", s.service(p))
		}
		return nil
	}
	for _, l := range p.listeners() {
		if !l.available() {
			return locale.Error("error.occupied", l)
		}
	}
	path := s.plist(p)
	current, err := readFile(path, false)
	if err != nil {
		return locale.Error("error.launchFile")
	}
	// Repair a stale executable path after the app has moved.
	if data := s.jobData(p); !bytes.Equal(data, current) {
		if err := writeFile(path, data); err != nil {
			return err
		}
	}
	return s.launch("bootstrap", domain, path)
}

func (s Store) stop(p Profile) error {
	if _, loaded, err := s.job(p); err != nil || !loaded {
		return err
	}
	if err := s.launch("bootout", s.service(p)); err != nil {
		return err
	}
	for range 35 {
		if _, loaded, err := s.job(p); err != nil || !loaded {
			return err
		}
		time.Sleep(80 * time.Millisecond)
	}
	return locale.Error("error.timeout")
}

func (s Store) startWhenFree(p Profile) error {
	listeners := p.listeners()
	for range 30 {
		if !slices.ContainsFunc(listeners, func(l listener) bool { return !l.available() }) {
			break
		}
		time.Sleep(80 * time.Millisecond)
	}
	return s.start(p)
}

func (s Store) restart(p Profile) error {
	if err := s.stop(p); err != nil {
		return err
	}
	return s.startWhenFree(p)
}
