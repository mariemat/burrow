package core

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// Extracts list metadata from one transcript without parsing the whole file:
//   - head (<= HeadLimit bytes): cwd, first timestamp, first user prompt
//   - tail (<= TailLimit bytes): last timestamp
//   - whole file via byte search: last custom-title / ai-title / permission-mode record (can be anywhere)
const (
	HeadLimit = 1 << 20
	TailLimit = 128 << 10
)

// ScanTranscript returns nil if the file cannot be read. Transcripts can be gigabytes, so only the head and
// tail windows are held in memory; the titles are found by streaming the file line by line.
func ScanTranscript(path string) *HistoryEntry {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil
	}
	size := info.Size()
	head := make([]byte, min(size, HeadLimit))
	if _, err := io.ReadFull(f, head); err != nil {
		return nil
	}
	tail := make([]byte, min(size, TailLimit))
	if _, err := f.ReadAt(tail, size-int64(len(tail))); err != nil {
		return nil
	}
	base := filepath.Base(path)
	e := &HistoryEntry{SessionID: strings.TrimSuffix(base, filepath.Ext(base)), Path: path, TitleSource: TitleNone}
	scanHead(head, e)
	scanTail(tail, e)
	t := scanTitles(f)
	e.CustomTitle, e.AITitle, e.PermissionMode = t["custom"], t["ai"], t["mode"]
	switch {
	case e.CustomTitle != "":
		e.Title, e.TitleSource = e.CustomTitle, TitleCustom
	case e.AITitle != "":
		e.Title, e.TitleSource = e.AITitle, TitleAI
	case e.FirstPrompt != "":
		e.Title, e.TitleSource = e.FirstPrompt, TitlePrompt
	}
	return e
}

func parseObj(line []byte) map[string]any {
	var o map[string]any
	if json.Unmarshal(line, &o) != nil {
		return nil
	}
	return o
}

func scanHead(buf []byte, e *HistoryEntry) {
	end := min(len(buf), HeadLimit)
	pos := 0
	for pos < end && (e.Cwd == "" || e.FirstTimestamp.IsZero() || e.FirstPrompt == "") {
		lineEnd := len(buf)
		if i := bytes.IndexByte(buf[pos:], '\n'); i >= 0 {
			lineEnd = pos + i
		}
		if lineEnd > end && pos > 0 { // partial/oversized line beyond the head window
			break
		}
		line := buf[pos:lineEnd]
		pos = lineEnd + 1
		if len(line) <= 2 {
			continue
		}
		o := parseObj(line)
		if o == nil {
			continue
		}
		if c, _ := o["cwd"].(string); e.Cwd == "" && c != "" {
			e.Cwd = c
		}
		if t, ok := o["timestamp"].(string); ok && e.FirstTimestamp.IsZero() {
			e.FirstTimestamp = parseTimeOrZero(t)
		}
		if typ, _ := o["type"].(string); e.FirstPrompt == "" && typ == "user" {
			if meta, _ := o["isMeta"].(bool); !meta {
				e.FirstPrompt = promptText(o)
			}
		}
	}
}

func promptText(o map[string]any) string {
	m, _ := o["message"].(map[string]any)
	if m == nil {
		return ""
	}
	var text string
	switch c := m["content"].(type) {
	case string:
		text = c
	case []any:
		for _, it := range c {
			if im, ok := it.(map[string]any); ok && im["type"] == "text" {
				text, _ = im["text"].(string)
				break
			}
		}
	}
	t := strings.TrimSpace(text)
	if t == "" || strings.HasPrefix(t, "<") || strings.HasPrefix(t, "[Request interrupted") || strings.HasPrefix(t, "Caveat:") {
		return ""
	}
	t = strings.Join(strings.FieldsFunc(t, unicode.IsSpace), " ")
	if r := []rune(t); len(r) > 140 {
		return string(r[:140]) + "…"
	}
	return t
}

func scanTail(buf []byte, e *HistoryEntry) {
	start := max(0, len(buf)-TailLimit)
	end := len(buf)
	for tries := 0; end > start && tries < 50; {
		if buf[end-1] == '\n' {
			end--
			continue
		}
		ls := end
		for ls > start && buf[ls-1] != '\n' {
			ls--
		}
		if ls == start && start > 0 { // partial first line of window
			return
		}
		tries++
		line := buf[ls:end]
		end = ls
		if o := parseObj(line); o != nil {
			if t, ok := o["timestamp"].(string); ok {
				if ts, ok := ParseTime(t); ok {
					e.LastTimestamp = ts
					return
				}
			}
		}
	}
}

var markers = []struct{ key, typ, field, needle string }{
	{"custom", "custom-title", "customTitle", `"type":"custom-title"`},
	{"ai", "ai-title", "aiTitle", `"type":"ai-title"`},
	{"mode", "permission-mode", "permissionMode", `"type":"permission-mode"`},
}

// scanTitles streams the file once (constant memory) and keeps the last record of each kind that parses.
// Lines over 64 KB are skipped, as they never hold these small records.
func scanTitles(f *os.File) map[string]string {
	res := map[string]string{}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return res
	}
	r := bufio.NewReaderSize(f, 256<<10)
	for {
		line, err := r.ReadSlice('\n')
		if err == bufio.ErrBufferFull { // oversized line: drop the rest of it
			for err == bufio.ErrBufferFull {
				_, err = r.ReadSlice('\n')
			}
			line = nil
		}
		if len(line) > 0 && len(line) < 64<<10 {
			for _, m := range markers {
				if !bytes.Contains(line, []byte(m.needle)) {
					continue
				}
				if o := parseObj(line); o != nil && o["type"] == m.typ {
					if t, ok := o[m.field].(string); ok {
						res[m.key] = t
					}
				}
			}
		}
		if err != nil {
			return res
		}
	}
}
