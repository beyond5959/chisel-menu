package update

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/beyond5959/chisel-menu/internal/locale"
)

const releases = "https://github.com/beyond5959/chisel-menu/releases"

type Status struct {
	State, Version, Notes, Error string
	Ready                        bool
}

// Session keeps the candidate URL private until installation.
type Session struct {
	installer updater
	mu        sync.Mutex
	status    Status
	asset     string
}

func New(target, current string, launch func(string, string) error) *Session {
	return &Session{status: Status{State: "idle"}, installer: updater{target: target, current: current, download: downloadAsset, launch: launch}}
}

func (u *Session) set(status Status, asset string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.status, u.asset = status, asset
}

func (u *Session) Perform(op string) Status {
	u.mu.Lock()
	defer u.mu.Unlock()
	switch u.status.State {
	case "idle", "available", "current", "failed":
	default:
		return u.status
	}
	switch op {
	case "check":
		u.status, u.asset = Status{State: "checking"}, ""
		go func() { u.set(checkRelease(u.installer.current, headRelease)) }()
	case "install":
		if u.asset == "" || !u.status.Ready {
			return u.status
		}
		// Only the most recent successful check can provide an installer URL.
		version, asset := u.status.Version, u.asset
		u.status, u.asset = Status{State: "downloading"}, ""
		go func() {
			installer := u.installer
			err := installer.install(version, asset, func(phase string) { u.set(Status{State: phase}, "") })
			if err != nil {
				u.set(Status{State: "failed", Error: err.Error()}, "")
				return
			}
			u.set(Status{State: "finished"}, "")
		}()
	}
	return u.status
}

func components(v string) []int {
	parts := strings.Split(v, ".")
	if len(parts) > 3 {
		return nil
	}
	result := make([]int, 3)
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 63)
		if err != nil {
			return nil
		}
		result[i] = int(n)
	}
	return result
}

func newer(old, next string) bool {
	a, b := components(old), components(next)
	return a != nil && b != nil && slices.Compare(a, b) < 0
}

func assetURL(version, tag string) string {
	if components(version) == nil || !slices.Contains([]string{version, "v" + version, "V" + version}, tag) {
		return ""
	}
	return releases + "/download/" + tag + "/ChiselMenu-" + version + "-macOS-arm64.dmg"
}

func assetHost(u *url.URL) bool {
	return u != nil && u.Scheme == "https" && u.Host == "release-assets.githubusercontent.com" && u.User == nil
}

func headRelease(address string) (int, *url.URL) {
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Head(address)
	if err != nil {
		return 0, nil
	}
	defer resp.Body.Close()
	location, _ := resp.Location()
	return resp.StatusCode, location
}

func checkRelease(current string, head func(string) (int, *url.URL)) (Status, string) {
	failed := Status{State: "failed"}
	if components(current) == nil {
		return failed, ""
	}
	code, location := head(releases + "/latest")
	if code < 300 || code >= 400 || location == nil {
		return failed, ""
	}
	tag := path.Base(location.Path)
	version := strings.TrimPrefix(strings.TrimPrefix(tag, "v"), "V")
	asset := assetURL(version, tag)
	if location.String() != releases+"/tag/"+tag || asset == "" {
		return failed, ""
	}
	if !newer(current, version) {
		return Status{State: "current"}, ""
	}
	available := Status{State: "available", Version: version, Notes: location.String()}
	for _, address := range []string{asset, asset + ".sha256"} {
		if code, redirect := head(address); code != 302 || !assetHost(redirect) {
			return available, ""
		}
	}
	available.Ready = true
	return available, asset
}

func downloadAsset(address string, limit int64) ([]byte, error) {
	client := http.Client{Timeout: 120 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 3 || !assetHost(req.URL) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	for attempt := range 2 {
		resp, err := client.Get(address)
		var data []byte
		if err == nil {
			if resp.StatusCode != 200 || !assetHost(resp.Request.URL) || resp.ContentLength > limit {
				resp.Body.Close()
				return nil, locale.Error("updates.downloadFailed")
			}
			data, err = io.ReadAll(io.LimitReader(resp.Body, limit+1))
			resp.Body.Close()
			if err == nil && len(data) > 0 && int64(len(data)) <= limit {
				return data, nil
			}
		}
		var network net.Error
		if attempt > 0 || !(errors.Is(err, io.ErrUnexpectedEOF) || errors.As(err, &network) && network.Timeout()) {
			break
		}
	}
	return nil, locale.Error("updates.downloadFailed")
}
