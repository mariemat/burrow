package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// perSessionDirs are top-level dirs whose entries are named after the session id (<id>, <id>.txt, <id>-agent-….json).
var perSessionDirs = []string{"file-history", "session-env", "debug", "todos", "tasks"}

var uuidRE = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// PurgeSession deletes everything Claude keeps for one session under claudeDir: transcript, subagent/tool
// files, file-history checkpoints, session env, debug log, todos, and its prompt-history lines.
// Returns the paths removed (plus history.jsonl if rewritten); never nil. Non-UUID ids are refused (empty result).
func PurgeSession(sessionID, claudeDir string) ([]string, error) {
	removed := []string{}
	if !uuidRE.MatchString(sessionID) {
		return removed, nil // never prefix-match on anything looser
	}
	sweep := func(dir string) error {
		ents, err := os.ReadDir(dir)
		if err != nil {
			return nil
		}
		for _, e := range ents {
			if strings.HasPrefix(e.Name(), sessionID) {
				p := filepath.Join(dir, e.Name())
				if err := os.RemoveAll(p); err != nil {
					return err
				}
				removed = append(removed, p)
			}
		}
		return nil
	}
	projects := filepath.Join(claudeDir, "projects")
	pents, _ := os.ReadDir(projects)
	for _, p := range pents {
		if err := sweep(filepath.Join(projects, p.Name())); err != nil {
			return removed, err
		}
	}
	for _, d := range perSessionDirs {
		if err := sweep(filepath.Join(claudeDir, d)); err != nil {
			return removed, err
		}
	}
	hist := filepath.Join(claudeDir, "history.jsonl")
	changed, err := dropHistoryLines(sessionID, hist)
	if err != nil {
		return removed, err
	}
	if changed {
		removed = append(removed, hist)
	}
	return removed, nil
}

// dropHistoryLines rewrites history.jsonl (shared by all sessions) without this session's prompts.
// Unparseable lines are kept.
func dropHistoryLines(id, file string) (bool, error) {
	data, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(data), id) {
		return false, nil
	}
	kept := []string{}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, id) {
			var o map[string]any
			if json.Unmarshal([]byte(line), &o) == nil && o["sessionId"] == id {
				continue
			}
		}
		kept = append(kept, line)
	}
	st, _ := os.Stat(file)
	perm := os.FileMode(0o600)
	if st != nil {
		perm = st.Mode().Perm()
	}
	return true, writeFileAtomic(file, []byte(strings.Join(kept, "\n")), perm)
}
