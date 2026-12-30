package tunnel

import (
	"strings"

	"github.com/beyond5959/chisel-menu/internal/locale"
)

// Edit captures a single editor submission before it enters the operation queue.
type Edit struct {
	Draft               Profile
	Original            *Profile
	Password            string
	Connect, RemoveAuth bool
}

func (s Store) Save(edit Edit) error {
	if edit.Original != nil && edit.Original.User != "" && strings.TrimSpace(edit.Draft.User) == "" && !edit.RemoveAuth {
		return locale.Error("auth.remove")
	}
	return s.save(edit.Draft, edit.Password, edit.Connect, edit.Original)
}

type Review struct {
	Scope                    string
	NeedsPassword, Reconnect bool
}

func (p Profile) Review(original *Profile, password string) Review {
	review := Review{Scope: ServerPlan{Rules: p.Rules}.Scope()}
	if original != nil {
		review.NeedsPassword = p.needsPassword(*original)
		review.Reconnect = p.reconnect(*original, password)
	}
	return review
}

func (s Store) List() ([]Item, []string) {
	profiles, warnings := s.load()
	items := make([]Item, 0, len(profiles))
	for _, p := range profiles {
		items = append(items, Item{Profile: p, Status: s.snapshot(p), Command: s.foregroundCommand(p),
			Folder: s.folder(p), LogPath: s.file(p, "client.log"), Summary: p.Summary()})
	}
	return items, warnings
}

func (s Store) Log(id string) (string, error) {
	p, err := s.profile(id)
	if err != nil {
		return "", err
	}
	return p.displayLog(readTail(s.file(p, "client.log"), 65536)), nil
}

func (s Store) Control(id, action string) error {
	p, err := s.profile(id)
	if err != nil {
		return err
	}
	switch action {
	case "start":
		return s.start(p)
	case "stop":
		return s.stop(p)
	case "restart":
		return s.restart(p)
	case "retry":
		return s.launch("kill", "SIGHUP", s.service(p))
	case "stats":
		return s.launch("kill", "SIGUSR2", s.service(p))
	default:
		return locale.Error("cli.invalid")
	}
}
