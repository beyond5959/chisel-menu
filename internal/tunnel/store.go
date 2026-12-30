package tunnel

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/beyond5959/chisel-menu/internal/client"
	"github.com/beyond5959/chisel-menu/internal/locale"
	"github.com/beyond5959/chisel-menu/internal/macos"
)

type Store struct {
	home, exe, id, namespace, agents, root string
}

func NewStore(home, exe, id string) Store {
	namespace, dir := id, id
	if id == macos.ProductionID {
		namespace, dir = "net.myones.chisel", "ChiselMenu"
	}
	return Store{home, exe, id, namespace, filepath.Join(home, "Library", "LaunchAgents"), filepath.Join(home, "Library", "Application Support", dir, "Tunnels")}
}

func (s Store) appLogin() string                   { return filepath.Join(s.agents, s.id+".plist") }
func (s Store) folder(p Profile) string            { return filepath.Join(s.root, p.ID) }
func (s Store) file(p Profile, name string) string { return filepath.Join(s.folder(p), name) }
func (s Store) label(p Profile) string             { return s.namespace + ".tunnel." + p.ID }
func (s Store) plist(p Profile) string {
	dir := s.folder(p)
	if p.Login {
		dir = s.agents
	}
	return filepath.Join(dir, s.label(p)+".plist")
}

func exists(path string) bool { _, err := os.Lstat(path); return !errors.Is(err, os.ErrNotExist) }
func removeFile(path string) error {
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func requireDirectory(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return locale.Error("error.symlink")
	}
	if !info.IsDir() {
		return locale.Error("error.directory")
	}
	return nil
}

func mkdir(path string) error {
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	return requireDirectory(path)
}

func writeFile(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".chisel-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Refuse symlinks, devices and shared credential files before reading data.
func openFile(path string, private bool) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if !info.Mode().IsRegular() || private && (info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid())) {
		f.Close()
		return nil, locale.Error("error.authPermissions")
	}
	return f, nil
}

func readFile(path string, private bool) ([]byte, error) {
	f, err := openFile(path, private)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

func (s Store) credential(p Profile) (string, error) {
	data, err := readFile(s.file(p, "client.auth"), true)
	if err != nil {
		return "", err
	}
	auth := strings.TrimSuffix(string(data), "\n")
	user, password, ok := strings.Cut(auth, ":")
	if !ok || user == "" || password == "" || controls(auth) || !utf8.ValidString(auth) {
		return "", locale.Error("error.authFormat")
	}
	if user != p.User {
		return "", locale.Error("error.authMismatch")
	}
	return auth, nil
}

type record struct {
	Profile
	HasHTTP bool `json:"hasHTTP"`
}

func encodeProfile(p Profile) ([]byte, error) {
	r := record{p, p.HTTP != (HTTPOptions{})}
	r.HTTP = HTTPOptions{}
	return json.Marshal(r)
}

// Missing fields in a saved record must not silently turn into zero values,
// especially for flags, forwarding direction and credential references.
func required(data []byte, keys string) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if !utf8.Valid(data) || json.Unmarshal(data, &fields) != nil {
		return nil, locale.Error("error.profile")
	}
	for key := range strings.FieldsSeq(keys) {
		if v := fields[key]; len(v) == 0 || string(v) == "null" {
			return nil, locale.Error("error.profile")
		}
	}
	return fields, nil
}

func decodeProfile(data []byte) (record, error) {
	fields, err := required(data, "id name server user fingerprint login")
	if err != nil {
		return record{}, err
	}
	if _, ok := fields["rules"]; !ok {
		// Original single-forward records retain the ID, job and files until edited.
		if _, err := required(data, "local target port"); err != nil {
			return record{}, err
		}
		var legacy struct {
			ID, Name, Server, Local, Target, Port, User, Fingerprint string
			Login                                                    bool
		}
		if err := json.Unmarshal(data, &legacy); err != nil {
			return record{}, err
		}
		p := NewProfile(nil)
		p.ID, p.Name, p.Server, p.Login, p.User, p.Fingerprint = legacy.ID, legacy.Name, legacy.Server, legacy.Login, legacy.User, legacy.Fingerprint
		p.Rules[0] = Rule{ID: p.ID, Kind: "tcp", Bind: "127.0.0.1", Local: legacy.Local, Target: legacy.Target, Port: legacy.Port}
		return record{Profile: p}, nil
	}
	if _, err := required(data, "rules hasHTTP options http"); err != nil {
		return record{}, err
	}
	if _, err := required(fields["options"], "keepAlive maxRetryCount minRetryInterval maxRetryInterval hostname sni ca cert key skipVerify pid verbose allowUnpinned environment"); err != nil {
		return record{}, err
	}
	if _, err := required(fields["http"], "proxy headers query"); err != nil {
		return record{}, err
	}
	var rules []json.RawMessage
	if err := json.Unmarshal(fields["rules"], &rules); err != nil {
		return record{}, err
	}
	for _, r := range rules {
		if _, err := required(r, "id kind reverse bind local target port"); err != nil {
			return record{}, err
		}
	}
	var r record
	err = json.Unmarshal(data, &r)
	return r, err
}

func (s Store) profile(id string) (Profile, error) {
	if !uuidPattern.MatchString(id) {
		return Profile{}, locale.Error("error.directory")
	}
	ref := Profile{ID: id}
	if err := requireDirectory(s.root); err != nil {
		return Profile{}, err
	}
	if err := requireDirectory(s.folder(ref)); err != nil {
		return Profile{}, err
	}
	data, err := readFile(s.file(ref, "profile.json"), false)
	if err != nil {
		return Profile{}, err
	}
	r, err := decodeProfile(data)
	if err != nil {
		return Profile{}, err
	}
	if r.ID != id {
		return Profile{}, locale.Error("error.profile")
	}
	if r.HasHTTP {
		b, err := readFile(s.file(ref, "client.http"), true)
		if err != nil {
			return Profile{}, err
		}
		if _, err := required(b, "proxy headers query"); err != nil {
			return Profile{}, err
		}
		if json.Unmarshal(b, &r.HTTP) != nil {
			return Profile{}, locale.Error("error.profile")
		}
	}
	return r.checked(nil, "", &r.Profile)
}

func (s Store) load() ([]Profile, []string) {
	if !exists(s.root) {
		return nil, nil
	}
	if err := requireDirectory(s.root); err != nil {
		return nil, []string{err.Error()}
	}
	entries, err := os.ReadDir(s.root)
	if err != nil {
		return nil, []string{err.Error()}
	}
	var items []Profile
	var warnings []string
	for _, entry := range entries {
		id := entry.Name()
		if !uuidPattern.MatchString(strings.ToLower(id)) {
			continue
		}
		p, err := s.profile(id)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%.8s · %s", id, err))
			continue
		}
		items = append(items, p)
	}
	macos.SortByName(items, func(p Profile) string { return p.Name })
	return items, warnings
}

// A change set touches only the named files. A nil value removes a file.
// Keep prior contents until launchd accepts the new job.
type changes map[string][]byte

func (c changes) backup() (changes, error) {
	before := changes{}
	for path := range c {
		data, err := readFile(path, false)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		before[path] = data
	}
	return before, nil
}

func (c changes) apply() error {
	paths := make([]string, 0, len(c))
	for path := range c {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	var failures []error
	for _, path := range paths {
		var err error
		if c[path] == nil {
			err = removeFile(path)
		} else {
			err = writeFile(path, c[path])
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (s Store) save(draft Profile, password string, connect bool, old *Profile) error {
	if old != nil && draft.ID != old.ID {
		return locale.Error("error.profile")
	}
	items, _ := s.load()
	index := slices.IndexFunc(items, func(p Profile) bool { return p.ID == draft.ID })
	if (index < 0) != (old == nil) || index >= 0 && !reflect.DeepEqual(*old, items[index]) {
		return locale.Error("error.reopen")
	}
	p, err := draft.checked(items, password, old)
	if err != nil {
		return err
	}
	if p.Foreground() && connect {
		return locale.Error("rule.foreground")
	}
	var live, replace bool
	var previous []listener
	if old != nil {
		_, loaded, err := s.job(*old)
		if err != nil {
			return err
		}
		live = loaded && (!old.Options.limited() || s.snapshot(*old).Loaded)
		replace = loaded && p.reconnect(*old, password)
		previous = old.listeners()
	}
	for _, l := range p.listeners() {
		if !(live && slices.ContainsFunc(previous, l.overlaps)) && !l.available() {
			return locale.Error("error.busy", l)
		}
	}
	dir := s.folder(p)
	if old == nil && (exists(dir) || exists(s.plist(p))) {
		return locale.Error("error.exists")
	}
	if p.User != "" && password == "" {
		if _, err := s.credential(p); err != nil {
			return err
		}
	}
	if old != nil && password == "" && reflect.DeepEqual(*old, p) {
		return nil
	}
	data, err := encodeProfile(p)
	if err != nil {
		return err
	}
	metadata := s.file(p, "profile.json")
	if old != nil && !p.reconnect(*old, password) && old.Login == p.Login && old.HTTP == p.HTTP {
		return writeFile(metadata, data)
	}
	files := changes{metadata: data, s.plist(p): nil}
	if !p.Foreground() {
		files[s.plist(p)] = s.jobData(p)
	}
	if old != nil && s.plist(*old) != s.plist(p) {
		files[s.plist(*old)] = nil
	}
	if p.User == "" {
		files[s.file(p, "client.auth")] = nil
	} else if password != "" {
		files[s.file(p, "client.auth")] = []byte(p.User + ":" + password)
	}
	var httpData []byte
	if p.HTTP != (HTTPOptions{}) {
		httpData, err = json.Marshal(p.HTTP)
		if err != nil {
			return err
		}
	}
	files[s.file(p, "client.http")] = httpData
	if log := s.file(p, "client.log"); !exists(log) {
		files[log] = []byte{}
	}
	if err := mkdir(s.root); err != nil {
		return err
	}
	if err := mkdir(s.agents); err != nil {
		return err
	}
	before, err := files.backup()
	if err != nil {
		return err
	}
	if old == nil {
		if err := os.Mkdir(dir, 0700); err != nil {
			return err
		}
	}
	if replace {
		if err := s.stop(*old); err != nil {
			return err
		}
	}
	err = files.apply()
	if err == nil && !p.Foreground() && (replace && live || connect && !live) {
		err = s.startWhenFree(p)
	}
	if err == nil {
		return nil
	}
	restore := before.apply()
	if old == nil {
		restore = errors.Join(restore, os.Remove(dir))
	}
	if replace && live && restore == nil {
		restore = s.startWhenFree(*old)
	}
	if restore != nil {
		return locale.Error("error.rollback", err, restore)
	}
	return err
}

func (s Store) Delete(p Profile) error {
	current, err := s.profile(p.ID)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(current, p) {
		return locale.Error("error.changed")
	}
	if err := s.stop(p); err != nil {
		return err
	}
	if err := removeFile(s.plist(p)); err != nil {
		return err
	}
	for _, name := range []string{"client.auth", "client.http", "chisel.pid", "client.log", "profile.json"} {
		if err := removeFile(s.file(p, name)); err != nil {
			return err
		}
	}
	err = os.Remove(s.folder(p))
	if errors.Is(err, syscall.ENOTEMPTY) {
		return nil
	}
	return err
}

func (s Store) worker(id string, foreground bool) (client.Config, error) {
	p, err := s.profile(id)
	if err != nil {
		return client.Config{}, err
	}
	if !foreground && p.Foreground() {
		return client.Config{}, locale.Error("rule.foreground")
	}
	if err := s.checkExecutable(p); err != nil {
		return client.Config{}, err
	}
	if p.Options.PID {
		if path := s.file(p, "chisel.pid"); exists(path) {
			f, err := openFile(path, true)
			if err != nil {
				return client.Config{}, err
			}
			f.Close()
		}
		if err := os.Chdir(s.folder(p)); err != nil {
			return client.Config{}, err
		}
	}
	w := client.Config{Arguments: p.arguments(), Environment: p.Options.Environment}
	if p.User != "" {
		w.Auth, err = s.credential(p)
	}
	return w, err
}
