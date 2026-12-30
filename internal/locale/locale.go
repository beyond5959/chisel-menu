// Package locale holds the embedded translations shared by the UI and workers.
package locale

import (
	"embed"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
)

//go:embed *.lproj/Localizable.strings
var files embed.FS

type Table map[string]string

func Resolve(language string, tags ...string) string {
	if language == "en" || language == "zh-Hans" {
		return language
	}
	for _, tag := range tags {
		prefix, _, _ := strings.Cut(strings.ReplaceAll(tag, "_", "-"), "-")
		switch strings.ToLower(prefix) {
		case "zh":
			return "zh-Hans"
		case "en":
			return "en"
		}
	}
	return "en"
}

func Load(locale string) (Table, error) {
	data, err := files.ReadFile(locale + ".lproj/Localizable.strings")
	if err != nil {
		return nil, err
	}
	values := make(map[string]string)
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "/*") {
			continue
		}
		k, v, ok := strings.Cut(strings.TrimSuffix(line, ";"), " = ")
		key, e1 := strconv.Unquote(k)
		value, e2 := strconv.Unquote(v)
		if !ok || e1 != nil || e2 != nil || values[key] != "" {
			return nil, errors.New("invalid localization: " + k)
		}
		values[key] = value
	}
	return values, nil
}

func (p Table) Text(key string, args ...any) string {
	s, ok := p[key]
	if !ok {
		return key
	}
	var b strings.Builder
	for _, arg := range args {
		left, right, found := strings.Cut(s, "%@")
		if !found {
			break
		}
		b.WriteString(left)
		fmt.Fprint(&b, arg)
		s = right
	}
	b.WriteString(s)
	return b.String()
}

// A new language replaces the whole immutable table. Background workers and
// the menu can report messages concurrently without sharing mutable maps.
var active atomic.Pointer[Table]

func Use(table Table) { active.Store(&table) }

func Current() Table {
	if table := active.Load(); table != nil {
		return *table
	}
	fallback, _ := Load("en")
	active.CompareAndSwap(nil, &fallback)
	return *active.Load()
}

func Text(key string, args ...any) string { return Current().Text(key, args...) }
func Error(key string, args ...any) error { return errors.New(Text(key, args...)) }
