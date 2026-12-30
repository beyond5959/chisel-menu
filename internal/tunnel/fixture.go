//go:build fixture

package tunnel

import (
	"bufio"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/beyond5959/chisel-menu/internal/locale"
	"github.com/beyond5959/chisel-menu/internal/macos"
)

// Only the loopback test executable can override the worker's home directory.
func RunFixture(args []string) error {
	if len(args) == 6 && strings.HasSuffix(args[0], "/Contents/MacOS/ChiselMenu") {
		return exerciseJob(args)
	}
	if len(args) < 3 {
		return errors.New("missing loopback fixture arguments")
	}
	return exerciseClient(args)
}

func exerciseClient(args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	s := NewStore(args[0], exe, macos.ProductionID)
	if !filepath.IsAbs(s.home) || filepath.Clean(s.home) == macos.UserHome() {
		return errors.New("expected isolated home")
	}
	mode := args[1]
	switch mode {
	case "--worker", "--tunnel":
		os.Exit(s.CLI(args[1:]))
	case "status":
		profiles, warnings := s.load()
		if len(profiles) != 1 {
			return fmt.Errorf("missing test profile: %v", warnings)
		}
		raw, err := sockets(args[2])
		if err != nil {
			return err
		}
		state := running(profiles[0], raw, readTail(filepath.Join(s.home, "test.log"), 65536))
		fmt.Println(state.State, state.Note)
		return nil
	}
	p := NewProfile(nil)
	p.Name, p.Server, p.Login = "Loopback", args[2], false
	p.Options = ClientOptions{MaxRetryCount: "1", MinRetryInterval: "100ms", MaxRetryInterval: "1s", KeepAlive: "2s", Verbose: true, PID: true,
		Environment: map[string]string{"CHISEL_WS_TIMEOUT": "5s", "CHISEL_SSH_TIMEOUT": "5s"}}
	p.HTTP.Headers = "X-Chisel-Menu: test\nX-Client: mac"
	ports := args[4:]
	r := p.Rules[0]
	r.Port = ports[0]
	switch mode {
	case "stdio":
		r.Kind = "stdio"
	case "ipv6":
		r.Local, r.Bind, r.Target = ports[1], "::1", "[::1]"
	case "proxy":
		r.Local = ports[1]
		p.HTTP.Proxy, p.HTTP.Query = "http://127.0.0.1:"+ports[2], "client=mac"
		p.Options.Hostname = "gateway.example"
	case "tls":
		r.Local = ports[1]
		p.Options.CA = filepath.Join(s.home, "ca.pem")
		p.Options.Cert = filepath.Join(s.home, "client.pem")
		p.Options.Key = filepath.Join(s.home, "client.key")
		p.Options.SNI, p.Options.Hostname = "localhost", "localhost"
	default:
		r.Local, r.Reverse = ports[2], mode == "reverse"
		add := func(kind, local, port string, reverse bool) {
			next := r
			next.ID, next.Kind, next.Local, next.Port, next.Reverse = uuid(), kind, local, port, reverse
			p.Rules = append(p.Rules, next)
		}
		add("udp", ports[2], ports[1], r.Reverse)
		add("socks", ports[3], "", r.Reverse)
		add("udpsocks", ports[4], "", r.Reverse)
		if mode == "mixed" {
			add("tcp", ports[5], ports[0], true)
			add("udp", ports[5], ports[1], true)
		}
	}
	p.Rules[0] = r
	endpoint, err := url.Parse(p.Server)
	if err != nil {
		return err
	}
	plan := ServerPlan{p.Rules, "systemd", "127.0.0.1", endpoint.Port()}
	if args[3] == "plan" {
		script, err := plan.Command(locale.Current())
		if err != nil {
			return err
		}
		fmt.Println(script)
		return nil
	}
	token, err := os.ReadFile(filepath.Join(s.home, "setup-token"))
	if err != nil {
		return err
	}
	c, err := plan.Parse(string(token))
	if err != nil {
		return err
	}
	p.User, p.Fingerprint = c.User, c.Fingerprint
	if err := s.save(p, c.Password, false, nil); err != nil {
		return err
	}
	run := []string{exe, s.home, "--worker", p.ID}
	if p.Foreground() {
		run = []string{exe, s.home, "--tunnel", p.ID, "run"}
	}
	return syscall.Exec(exe, run, os.Environ())
}

func exerciseJob(args []string) error {
	s := NewStore(macos.UserHome(), args[0], macos.ProductionID+".mygo.jobs")
	if macos.BundleAt(s.Bundle()).ID != s.id {
		return errors.New("expected isolated jobs bundle")
	}
	p := NewProfile(nil)
	p.Name, p.Server, p.Login = "Loopback "+p.ID[:6], args[1], false
	p.Rules[0].Local, p.Rules[0].Port = args[2], args[3]
	plan := ServerPlan{p.Rules, "systemd", "127.0.0.1", args[4]}
	token, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return err
	}
	c, err := plan.Parse(token)
	if err != nil {
		return err
	}
	p.User, p.Fingerprint = c.User, c.Fingerprint
	defer func() {
		if current, err := s.profile(p.ID); err == nil {
			s.Delete(current)
		}
	}()
	check := func() error {
		for range 50 {
			state := s.snapshot(p)
			if state.State == "connected" {
				addr := p.Rules[0].Address()
				b, err := exec.Command("/usr/bin/curl", "--noproxy", "*", "--max-time", "3", "-fsS", "http://"+addr+"/health").Output()
				if err == nil && string(b) == "loopback-ok" {
					fmt.Println("Forwarded", addr, state.State, state.Latency)
					return nil
				}
			}
			time.Sleep(120 * time.Millisecond)
		}
		return fmt.Errorf("unexpected job status: %+v", s.snapshot(p))
	}
	if err := s.save(p, c.Password, true, nil); err != nil {
		return err
	}
	if err := check(); err != nil {
		return err
	}
	job, _, err := s.job(p)
	if err != nil {
		return err
	}
	pid := jobPID.FindString(job)
	old := p
	p.Name += " updated"
	if err := s.save(p, "", false, &old); err != nil {
		return err
	}
	old = p
	p.Login = true
	if err := s.save(p, "", false, &old); err != nil {
		return err
	}
	after, _, err := s.job(p)
	if err != nil {
		return err
	}
	if pid == "" || pid != jobPID.FindString(after) || !exists(s.plist(p)) {
		return errors.New("name/login edit disrupted an existing connection")
	}
	if err := check(); err != nil {
		return err
	}
	old = p
	p.Rules = []Rule{old.Rules[0]}
	p.Rules[0].Local = args[5]
	if err := s.save(p, "", false, &old); err != nil {
		return err
	}
	if !old.listeners()[0].available() || !exists(s.plist(p)) {
		return errors.New("port or job not updated")
	}
	if err := check(); err != nil {
		return err
	}
	if err := s.stop(p); err != nil {
		return err
	}
	if s.snapshot(p).State != "stopped" || !p.listeners()[0].available() {
		return errors.New("could not stop")
	}
	if err := s.start(p); err != nil {
		return err
	}
	if err := check(); err != nil {
		return err
	}
	if err := s.restart(p); err != nil {
		return err
	}
	if err := check(); err != nil {
		return err
	}
	if err := s.Delete(p); err != nil {
		return err
	}
	if exists(s.folder(p)) || exists(s.plist(p)) || !p.listeners()[0].available() {
		return errors.New("cleanup failed")
	}
	fmt.Println("PASS: installer credential import, authenticated TCP, fingerprint, live edit, autostart, start/stop/restart, delete")
	return nil
}
