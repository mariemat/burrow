package core

import (
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strings"
	"sync"
)

// StarStore holds starred session ids, persisted as a JSON array.
type StarStore struct {
	mu   sync.Mutex
	ids  map[string]bool
	path string
}

func NewStarStore(path string) *StarStore {
	s := &StarStore{ids: map[string]bool{}, path: path}
	if d, err := os.ReadFile(path); err == nil {
		var a []string
		if json.Unmarshal(d, &a) == nil {
			for _, id := range a {
				s.ids[id] = true
			}
		}
	}
	return s
}

func (s *StarStore) Contains(id string) bool { s.mu.Lock(); defer s.mu.Unlock(); return s.ids[id] }

// IDs returns the sorted starred ids (never nil).
func (s *StarStore) IDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sortedLocked()
}

func (s *StarStore) sortedLocked() []string {
	out := make([]string, 0, len(s.ids))
	for id := range s.ids {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// Set returns the persistence error, if any (in-memory state is updated regardless).
func (s *StarStore) Set(id string, starred bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if starred {
		s.ids[id] = true
	} else {
		delete(s.ids, id)
	}
	return s.saveLocked()
}

// Toggle flips the star and returns the new state.
func (s *StarStore) Toggle(id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ids[id] {
		delete(s.ids, id)
	} else {
		s.ids[id] = true
	}
	return s.ids[id], s.saveLocked()
}

func (s *StarStore) saveLocked() error {
	d, err := json.Marshal(s.sortedLocked())
	if err != nil {
		return err
	}
	return writeFileAtomic(s.path, d, 0o644)
}

var (
	ErrEmptyName         = errors.New("name is empty")
	ErrTranscriptMissing = errors.New("transcript is missing")
)

func isNewline(r rune) bool {
	return r == '\n' || r == '\r' || r == '\v' || r == '\f' || r == '\u0085' || r == '\u2028' || r == '\u2029'
}

func cleanName(s string) string {
	return strings.Trim(strings.Join(strings.FieldsFunc(s, isNewline), " "), " \t")
}

// LiveRenameCommand is the text the UI types into a *live* session's terminal (followed by Enter).
func LiveRenameCommand(name string) (string, error) {
	n := cleanName(name)
	if n == "" {
		return "", ErrEmptyName
	}
	return "/rename " + n, nil
}

func jsonString(s string) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}

// AppendCustomTitle (past session) appends the record `/rename` writes, keeping Claude's key order:
// {"type":"custom-title","customTitle":"...","sessionId":"..."}
func AppendCustomTitle(transcript, sessionID, name string) error {
	n := cleanName(name)
	if n == "" {
		return ErrEmptyName
	}
	st, err := os.Stat(transcript)
	if err != nil {
		return ErrTranscriptMissing
	}
	rec := `{"type":"custom-title","customTitle":` + jsonString(n) + `,"sessionId":` + jsonString(sessionID) + "}\n"
	f, err := os.OpenFile(transcript, os.O_RDWR|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	prefix := ""
	if st.Size() > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, st.Size()-1); err == nil && last[0] != '\n' {
			prefix = "\n" // don't glue onto a partial line
		}
	}
	_, err = f.WriteString(prefix + rec)
	return err
}
