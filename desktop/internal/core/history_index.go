package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

const historyCacheVersion = 2 // 2: permissionMode

type cachedHistory struct {
	MtimeNs int64        `json:"mtimeNs"`
	Size    int64        `json:"size"`
	Entry   HistoryEntry `json:"entry"`
}

type historyCacheFile struct {
	Version int                      `json:"version"`
	Files   map[string]cachedHistory `json:"files"`
}

type RefreshStats struct {
	Total    int `json:"total"`
	Reparsed int `json:"reparsed"`
	Reused   int `json:"reused"`
	Removed  int `json:"removed"`
}

// HistoryIndex is an incremental index of <projects>/*/*.jsonl, persisted keyed by path+mtime+size.
type HistoryIndex struct {
	projectsDir string
	cachePath   string // "" disables persistence
	mu          sync.Mutex
	files       map[string]cachedHistory
	loaded      bool
}

func NewHistoryIndex(projectsDir, cachePath string) *HistoryIndex {
	return &HistoryIndex{projectsDir: projectsDir, cachePath: cachePath, files: map[string]cachedHistory{}}
}

// Entries returns a non-nil snapshot.
func (h *HistoryIndex) Entries() []HistoryEntry {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]HistoryEntry, 0, len(h.files))
	for _, c := range h.files {
		out = append(out, c.Entry)
	}
	return out
}

func (h *HistoryIndex) Entry(sessionID string) (HistoryEntry, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, c := range h.files {
		if c.Entry.SessionID == sessionID {
			return c.Entry, true
		}
	}
	return HistoryEntry{}, false
}

// Refresh rescans changed transcripts (parallel) and persists the cache when something changed.
func (h *HistoryIndex) Refresh() RefreshStats {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.loadCache()
	type fp struct{ mtime, size int64 }
	current := map[string]fp{}
	dirs, _ := os.ReadDir(h.projectsDir)
	for _, d := range dirs {
		dir := filepath.Join(h.projectsDir, d.Name())
		items, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, it := range items {
			if filepath.Ext(it.Name()) != ".jsonl" || it.IsDir() {
				continue
			}
			info, err := it.Info()
			if err != nil {
				continue
			}
			current[filepath.Join(dir, it.Name())] = fp{info.ModTime().UnixNano(), info.Size()}
		}
	}
	st := RefreshStats{Total: len(current)}
	var todo []string
	for p, f := range current {
		if c, ok := h.files[p]; ok && c.MtimeNs == f.mtime && c.Size == f.size {
			st.Reused++
		} else {
			todo = append(todo, p)
		}
	}
	for p := range h.files {
		if _, ok := current[p]; !ok {
			delete(h.files, p)
			st.Removed++
		}
	}
	type res struct {
		p string
		e *HistoryEntry
	}
	jobs, out := make(chan string), make(chan res)
	var wg sync.WaitGroup
	for i := 0; i < max(2, runtime.NumCPU()); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range jobs {
				out <- res{p, ScanTranscript(p)}
			}
		}()
	}
	go func() {
		for _, p := range todo {
			jobs <- p
		}
		close(jobs)
		wg.Wait()
		close(out)
	}()
	for r := range out {
		if r.e == nil {
			continue
		}
		f := current[r.p]
		h.files[r.p] = cachedHistory{f.mtime, f.size, *r.e}
		st.Reparsed++
	}
	if st.Reparsed > 0 || st.Removed > 0 {
		h.saveCache()
	}
	return st
}

// NoteRenamed drops the cached entry so the next Refresh reparses it.
func (h *HistoryIndex) NoteRenamed(path string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.files, path)
}

func (h *HistoryIndex) loadCache() {
	if h.loaded {
		return
	}
	h.loaded = true
	if h.cachePath == "" {
		return
	}
	d, err := os.ReadFile(h.cachePath)
	if err != nil {
		return
	}
	var c historyCacheFile
	if json.Unmarshal(d, &c) != nil || c.Version != historyCacheVersion || c.Files == nil {
		return
	}
	h.files = c.Files
}

func (h *HistoryIndex) saveCache() {
	if h.cachePath == "" {
		return
	}
	d, err := json.Marshal(historyCacheFile{historyCacheVersion, h.files})
	if err != nil {
		return
	}
	_ = writeFileAtomic(h.cachePath, d, 0o644)
}
