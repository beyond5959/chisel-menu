package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"time"

	chclient "github.com/jpillora/chisel/client"
)

const (
	localAddr  = "127.0.0.1:19090"
	serverAddr = "127.0.0.1:18765"
	targetAddr = "127.0.0.1:9000"
)

// A session job, independent of the Swift app and its saved profiles.
var label = "net.myones.chisel-menu.mygo.demo"
var domain = "gui/" + strconv.Itoa(os.Getuid())

func worker() error {
	client, err := chclient.NewClient(&chclient.Config{
		Server:           "http://" + serverAddr,
		Remotes:          []string{localAddr + ":" + targetAddr},
		Auth:             "menu:demo", // Only the disposable Docker fixture accepts this.
		KeepAlive:        25 * time.Second,
		MaxRetryCount:    -1, // Match Chisel CLI defaults. A zero-value Config never retries.
		MaxRetryInterval: 5 * time.Second,
	})
	if err != nil {
		return err
	}
	return client.Run()
}

func launchctl(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "/bin/launchctl", args...).CombinedOutput()
}

func start() error {
	listener, err := net.Listen("tcp4", localAddr)
	if err != nil {
		return err
	}
	listener.Close()
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	// launchd reads the job once. Nothing is installed for subsequent logins.
	file, err := os.CreateTemp("", label+"-*.plist")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	var path bytes.Buffer
	if err := xml.EscapeText(&path, []byte(exe)); err != nil {
		file.Close()
		return err
	}
	_, err = fmt.Fprintf(file, `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>Label</key><string>%s</string>
<key>ProgramArguments</key><array><string>%s</string><string>--worker</string></array>
<key>RunAtLoad</key><true/>
<key>ProcessType</key><string>Background</string>
</dict></plist>`, label, path.String())
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		return errors.Join(err, closeErr)
	}
	if out, err := launchctl("bootstrap", domain, file.Name()); err != nil {
		return fmt.Errorf("启动失败 (%v) %s", err, out)
	}
	return nil
}

func stop() error {
	if out, err := launchctl("bootout", domain+"/"+label); err != nil {
		return fmt.Errorf("断开失败 (%v) %s", err, out)
	}
	return nil
}

// A listening port alone does not tell us whether SSH is connected or the
// target is reachable. Require a different reply over a fresh TCP connection.
func probe(addr string) (time.Duration, error) {
	nonce := rand.Text()
	client := &http.Client{
		Timeout:       1200 * time.Millisecond,
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	begin := time.Now()
	res, err := client.Get("http://" + addr + "/?nonce=" + nonce)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 128))
	if err != nil || res.StatusCode != http.StatusOK || string(data) != "Chisel Menu "+nonce+"\n" {
		return 0, errors.New("测试服务响应不匹配")
	}
	return time.Since(begin), nil
}

type status struct {
	loaded    bool
	pid       string
	reachable bool
	latency   time.Duration
}

var pidLine = regexp.MustCompile(`(?m)^\s*pid = ([0-9]+)$`)

func inspect() status {
	out, err := launchctl("print", domain+"/"+label)
	if err != nil {
		return status{}
	}
	state := status{loaded: true}
	if match := pidLine.FindSubmatch(out); match != nil {
		state.pid = string(match[1])
		state.latency, err = probe(localAddr)
		state.reachable = err == nil
	}
	return state
}
