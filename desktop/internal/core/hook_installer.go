package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"time"
)

var (
	ErrInvalidJSON = errors.New("settings.json is not valid JSON")
	ErrNotAnObject = errors.New("settings.json is not a JSON object")
)

// HookEvents are the Claude hook events burrow subscribes to.
var HookEvents = []string{"UserPromptSubmit", "PreToolUse", "Notification", "Stop", "SessionStart", "SessionEnd"}

const HookBinaryName = "burrow-hook"

var legacyHookNames = map[string]bool{"claudr-hook": true} // former app name; replaced on install

// HookInstaller edits Claude's settings.json to register burrow-hook. Unknown keys are preserved.
type HookInstaller struct {
	SettingsFile   string `json:"settingsFile"`
	HookCommand    string `json:"hookCommand"` // path to burrow-hook, double-quoted if it contains a space
	TimeoutSeconds int    `json:"timeoutSeconds"`
}

type InstallResult struct {
	Changed bool   `json:"changed"`
	Backup  string `json:"backup,omitempty"`
}

func NewHookInstaller(settingsFile, hookBinary string) HookInstaller {
	return HookInstaller{SettingsFile: settingsFile, HookCommand: hookCommand(hookBinary, runtime.GOOS), TimeoutSeconds: 5}
}

// hookCommand is the command string written to settings.json. On Windows the path uses forward
// slashes: Claude Code runs hooks through Git Bash there, which would eat unquoted backslashes,
// and cmd/PowerShell accept forward slashes too. A path with a space is double-quoted.
func hookCommand(path, goos string) string {
	if goos == "windows" {
		path = strings.ReplaceAll(path, `\`, "/")
	}
	if strings.Contains(path, " ") {
		return `"` + path + `"`
	}
	return path
}

func isOurHook(command string) bool {
	c := strings.Trim(command, `" '`)
	if i := strings.LastIndexAny(c, `/\`); i >= 0 {
		c = c[i+1:]
	}
	c = strings.TrimSuffix(c, ".exe")
	return c == HookBinaryName || legacyHookNames[c]
}

type obj = map[string]any

func asObjs(v any) []any { a, _ := v.([]any); return a }
func cmdOf(m any) string {
	mm, _ := m.(obj)
	s, _ := mm["command"].(string)
	return s
}

func (h HookInstaller) IsInstalled() bool {
	root, err := h.load()
	if err != nil {
		return false
	}
	hooks, _ := root["hooks"].(obj)
	if hooks == nil {
		return false
	}
	for _, ev := range HookEvents {
		found := false
		for _, g := range asObjs(hooks[ev]) {
			gm, _ := g.(obj)
			for _, hk := range asObjs(gm["hooks"]) {
				if isOurHook(cmdOf(hk)) {
					found = true
				}
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (h HookInstaller) Install() (InstallResult, error) {
	root, err := h.load()
	if err != nil {
		return InstallResult{}, err
	}
	hooks, _ := root["hooks"].(obj)
	if hooks == nil {
		hooks = obj{}
	}
	for _, ev := range HookEvents {
		groups := asObjs(hooks[ev])
		found := false
		for _, g := range groups {
			gm, ok := g.(obj)
			if !ok {
				continue
			}
			for _, hk := range asObjs(gm["hooks"]) {
				if hm, ok := hk.(obj); ok && isOurHook(cmdOf(hm)) {
					found = true
					hm["command"], hm["type"], hm["timeout"] = h.HookCommand, "command", h.TimeoutSeconds
				}
			}
		}
		if !found {
			groups = append(groups, obj{"hooks": []any{obj{"type": "command", "command": h.HookCommand, "timeout": h.TimeoutSeconds}}})
		}
		hooks[ev] = groups
	}
	root["hooks"] = hooks
	return h.save(root)
}

func (h HookInstaller) Uninstall() (InstallResult, error) {
	root, err := h.load()
	if err != nil {
		return InstallResult{}, err
	}
	hooks, _ := root["hooks"].(obj)
	if hooks == nil {
		return InstallResult{}, nil
	}
	for ev, v := range hooks {
		groups, ok := v.([]any)
		if !ok {
			continue
		}
		kept := []any{}
		for _, g := range groups {
			gm, ok := g.(obj)
			inner, ok2 := gm["hooks"].([]any)
			if !ok || !ok2 {
				kept = append(kept, g)
				continue
			}
			rest := []any{}
			for _, hk := range inner {
				if !isOurHook(cmdOf(hk)) {
					rest = append(rest, hk)
				}
			}
			if len(rest) == len(inner) {
				kept = append(kept, g)
			} else if len(rest) > 0 {
				gm["hooks"] = rest
				kept = append(kept, gm)
			}
		}
		if len(kept) == 0 {
			delete(hooks, ev)
		} else {
			hooks[ev] = kept
		}
	}
	if len(hooks) == 0 {
		delete(root, "hooks")
	} else {
		root["hooks"] = hooks
	}
	return h.save(root)
}

func decodeJSON(d []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(d))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, errors.New("trailing data")
	}
	return v, nil
}

func (h HookInstaller) load() (obj, error) {
	d, err := os.ReadFile(h.SettingsFile)
	if errors.Is(err, os.ErrNotExist) {
		return obj{}, nil
	}
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(d)) == 0 {
		return obj{}, nil
	}
	v, err := decodeJSON(d)
	if err != nil {
		return nil, ErrInvalidJSON
	}
	m, ok := v.(obj)
	if !ok {
		return nil, ErrNotAnObject
	}
	return m, nil
}

func (h HookInstaller) save(root obj) (InstallResult, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(root); err != nil {
		return InstallResult{}, err
	}
	newData := bytes.TrimRight(buf.Bytes(), "\n")
	old, oldErr := os.ReadFile(h.SettingsFile)
	// No-op if semantically identical.
	if oldErr == nil {
		if ov, err := decodeJSON(old); err == nil {
			if nv, _ := decodeJSON(newData); reflect.DeepEqual(ov, nv) {
				return InstallResult{}, nil
			}
		}
	}
	if oldErr != nil && len(root) == 0 {
		return InstallResult{}, nil
	}
	var res InstallResult
	res.Changed = true
	target := h.SettingsFile
	if r, err := filepath.EvalSymlinks(target); err == nil {
		target = r
	}
	perm := os.FileMode(0o600)
	if oldErr == nil {
		if st, err := os.Stat(target); err == nil {
			perm = st.Mode().Perm()
		}
		now := time.Now()
		b := fmt.Sprintf("%s.burrow-backup-%s-%03d", h.SettingsFile, now.Format("20060102-150405"), now.Nanosecond()/1e6)
		if err := os.WriteFile(b, old, perm); err != nil {
			return InstallResult{}, err
		}
		res.Backup = b
	}
	if err := writeFileAtomic(target, newData, perm); err != nil {
		return InstallResult{}, err
	}
	return res, nil
}
