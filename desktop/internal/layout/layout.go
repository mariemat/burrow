// Package layout is the pane split tree of one session (port of PaneLayout.swift's SessionLayout/LNode),
// with no UI or process dependencies: geometry is computed in the unit square so the frontend can place
// terminals and focus movement can be decided (and tested) in Go.
package layout

import (
	"encoding/json"
	"os"
)

type Kind string

const (
	Claude Kind = "claude"
	Shell  Kind = "shell"
)

type Direction string

const (
	Left  Direction = "left"
	Right Direction = "right"
	Up    Direction = "up"
	Down  Direction = "down"
)

type Pane struct {
	ID   string `json:"id"`
	Kind Kind   `json:"kind"`
	Cwd  string `json:"cwd"`
}

// Node is a leaf (Pane != "") or a split of First/Second.
type Node struct {
	ID         int
	Pane       string
	First      *Node
	Second     *Node
	SideBySide bool
	Ratio      float64
}

func (n *Node) isLeaf() bool { return n.Pane != "" }

func (n *Node) find(id string) *Node {
	if n == nil {
		return nil
	}
	if n.Pane == id {
		return n
	}
	if f := n.First.find(id); f != nil {
		return f
	}
	return n.Second.find(id)
}

func (n *Node) parent(id string) *Node {
	if n == nil || n.isLeaf() {
		return nil
	}
	if n.First.Pane == id || n.Second.Pane == id {
		return n
	}
	if p := n.First.parent(id); p != nil {
		return p
	}
	return n.Second.parent(id)
}

func (n *Node) leaves() []string {
	if n == nil {
		return nil
	}
	if n.isLeaf() {
		return []string{n.Pane}
	}
	return append(n.First.leaves(), n.Second.leaves()...)
}

func (n *Node) byID(id int) *Node {
	if n == nil {
		return nil
	}
	if n.ID == id {
		return n
	}
	if f := n.First.byID(id); f != nil {
		return f
	}
	return n.Second.byID(id)
}

// Layout: the claude terminal plus companion shells in a split tree.
type Layout struct {
	SessionID string
	Cwd       string
	Panes     map[string]*Pane
	Root      *Node
	Focused   string
	nextNode  int
}

func New(sessionID, cwd string) *Layout {
	return &Layout{SessionID: sessionID, Cwd: cwd, Panes: map[string]*Pane{}}
}

func (l *Layout) node() int { l.nextNode++; return l.nextNode }

func (l *Layout) leaf(id string) *Node { return &Node{ID: l.node(), Pane: id} }

func (l *Layout) splitNode(sbs bool, ratio float64, a, b *Node) *Node {
	return &Node{ID: l.node(), SideBySide: sbs, Ratio: ratio, First: a, Second: b}
}

func (l *Layout) ClaudePane() *Pane {
	for _, id := range l.Root.leaves() {
		if p := l.Panes[id]; p != nil && p.Kind == Claude {
			return p
		}
	}
	return nil
}

func (l *Layout) ShellCount() int {
	n := 0
	for _, p := range l.Panes {
		if p.Kind == Shell {
			n++
		}
	}
	return n
}

// FocusedPane falls back to the claude pane.
func (l *Layout) FocusedPane() *Pane {
	if p := l.Panes[l.Focused]; p != nil {
		return p
	}
	return l.ClaudePane()
}

func (l *Layout) add(p *Pane) { l.Panes[p.ID] = p }

// SetupSingle starts with only the claude pane.
func (l *Layout) SetupSingle(claudeID string) {
	l.add(&Pane{ID: claudeID, Kind: Claude, Cwd: l.Cwd})
	l.Root = l.leaf(claudeID)
	l.Focused = claudeID
}

// Saved is the persisted form: structure + pane kinds + shell cwds. Processes are not persisted.
type Saved struct {
	Leaf       bool    `json:"leaf"`
	Kind       Kind    `json:"kind,omitempty"`
	Cwd        string  `json:"cwd,omitempty"`
	SideBySide bool    `json:"sideBySide,omitempty"`
	Ratio      float64 `json:"ratio,omitempty"`
	First      *Saved  `json:"first,omitempty"`
	Second     *Saved  `json:"second,omitempty"`
}

func (l *Layout) Serialize() *Saved {
	if l.Root == nil {
		return nil
	}
	var s func(n *Node) *Saved
	s = func(n *Node) *Saved {
		if n.isLeaf() {
			if p := l.Panes[n.Pane]; p != nil {
				return &Saved{Leaf: true, Kind: p.Kind, Cwd: p.Cwd}
			}
			return &Saved{Leaf: true, Kind: Shell, Cwd: l.Cwd}
		}
		return &Saved{SideBySide: n.SideBySide, Ratio: n.Ratio, First: s(n.First), Second: s(n.Second)}
	}
	return s(l.Root)
}

// Restore rebuilds a saved tree. newID allocates ids for panes (the caller starts their processes).
// Shell leaves use their saved cwd when it still exists, else the session cwd. If the claude pane was
// closed before, a new one is put on the left. Returns ids of created panes in leaf order.
func (l *Layout) Restore(sv *Saved, newID func(Kind) string, dirExists func(string) bool) {
	if dirExists == nil {
		dirExists = func(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }
	}
	claude := false
	var build func(s *Saved) *Node
	build = func(s *Saved) *Node {
		if s == nil {
			return l.leaf(l.mk(newID, Shell, l.Cwd))
		}
		if s.Leaf {
			dir := l.Cwd
			if s.Kind != Claude && s.Cwd != "" && dirExists(s.Cwd) {
				dir = s.Cwd
			}
			if s.Kind == Claude {
				claude = true
			}
			return l.leaf(l.mk(newID, s.Kind, dir))
		}
		r := s.Ratio
		if r < 0.1 || r > 0.9 {
			r = 0.5
		}
		a := build(s.First)
		b := build(s.Second)
		return l.splitNode(s.SideBySide, r, a, b)
	}
	l.Root = build(sv)
	if !claude {
		id := l.mk(newID, Claude, l.Cwd)
		l.Root = l.splitNode(true, 0.6, l.leaf(id), l.Root)
	}
	if p := l.ClaudePane(); p != nil {
		l.Focused = p.ID
	}
}

func (l *Layout) mk(newID func(Kind) string, k Kind, cwd string) string {
	id := newID(k)
	l.add(&Pane{ID: id, Kind: k, Cwd: cwd})
	return id
}

// Split splits the focused pane; the new shell starts in the session cwd (focused is claude) or the pane's cwd.
func (l *Layout) Split(sideBySide bool, newPaneID string) *Pane {
	target := l.FocusedPane()
	if target == nil {
		return nil
	}
	node := l.Root.find(target.ID)
	if node == nil {
		return nil
	}
	cwd := target.Cwd
	if target.Kind == Claude {
		cwd = l.Cwd
	}
	p := &Pane{ID: newPaneID, Kind: Shell, Cwd: cwd}
	l.add(p)
	node.Pane = ""
	node.First = l.leaf(target.ID)
	node.Second = l.leaf(p.ID)
	node.SideBySide = sideBySide
	node.Ratio = 0.5
	l.Focused = p.ID
	return p
}

// RemovePane removes a pane (shell exit or close); returns true if the layout is now empty.
func (l *Layout) RemovePane(id string) bool {
	if l.Panes[id] == nil || l.Root == nil {
		return len(l.Panes) == 0
	}
	leaves := l.Root.leaves()
	idx := 0
	for i, x := range leaves {
		if x == id {
			idx = i
		}
	}
	if len(leaves) == 1 {
		delete(l.Panes, id)
		l.Root, l.Focused = nil, ""
		return true
	}
	if parent := l.Root.parent(id); parent != nil {
		sib := parent.Second
		if parent.Second.Pane == id {
			sib = parent.First
		}
		parent.Pane, parent.First, parent.Second = sib.Pane, sib.First, sib.Second
		parent.SideBySide, parent.Ratio = sib.SideBySide, sib.Ratio
	}
	delete(l.Panes, id)
	rem := l.Root.leaves()
	next := idx - 1
	if next < 0 {
		next = 0
	}
	if next > len(rem)-1 {
		next = len(rem) - 1
	}
	l.Focused = rem[next]
	return false
}

// CloseFocusedShell removes the focused pane when it is a shell; false otherwise.
func (l *Layout) CloseFocusedShell() (string, bool) {
	p := l.FocusedPane()
	if p == nil || p.Kind != Shell {
		return "", false
	}
	l.RemovePane(p.ID)
	return p.ID, true
}

func (l *Layout) Focus(id string) bool {
	if l.Panes[id] == nil {
		return false
	}
	l.Focused = id
	return true
}

// SetRatio sets a split's divider position (clamped like the Swift 10%..90%).
func (l *Layout) SetRatio(nodeID int, r float64) bool {
	n := l.Root.byID(nodeID)
	if n == nil || n.isLeaf() {
		return false
	}
	if r < 0.1 {
		r = 0.1
	}
	if r > 0.9 {
		r = 0.9
	}
	n.Ratio = r
	return true
}

type Rect struct{ X, Y, W, H float64 }

// PaneRect and Divider describe the layout geometry in the unit square (y down).
type PaneRect struct {
	ID string
	Rect
}
type Divider struct {
	Node       int  `json:"node"`
	SideBySide bool `json:"sideBySide"`
	Ratio      float64
	Rect       // the whole split's rect; the divider sits at Ratio along its axis
}

func (l *Layout) Geometry() (panes []PaneRect, dividers []Divider) {
	panes, dividers = []PaneRect{}, []Divider{}
	var walk func(n *Node, r Rect)
	walk = func(n *Node, r Rect) {
		if n.isLeaf() {
			panes = append(panes, PaneRect{n.Pane, r})
			return
		}
		dividers = append(dividers, Divider{Node: n.ID, SideBySide: n.SideBySide, Ratio: n.Ratio, Rect: r})
		if n.SideBySide {
			w := r.W * n.Ratio
			walk(n.First, Rect{r.X, r.Y, w, r.H})
			walk(n.Second, Rect{r.X + w, r.Y, r.W - w, r.H})
		} else {
			h := r.H * n.Ratio
			walk(n.First, Rect{r.X, r.Y, r.W, h})
			walk(n.Second, Rect{r.X, r.Y + h, r.W, r.H - h})
		}
	}
	if l.Root != nil {
		walk(l.Root, Rect{0, 0, 1, 1})
	}
	return
}

// MoveFocus is the geometric neighbour search of SessionLayout.moveFocus over the pane rects.
func (l *Layout) MoveFocus(d Direction) (string, bool) {
	cur := l.FocusedPane()
	if cur == nil {
		return "", false
	}
	rects := map[string]Rect{}
	panes, _ := l.Geometry()
	for _, p := range panes {
		rects[p.ID] = p.Rect
	}
	c := rects[cur.ID]
	const eps = 1e-9
	best, bestDist := "", 0.0
	for _, p := range panes {
		if p.ID == cur.ID {
			continue
		}
		r := p.Rect
		overlapH := min(c.Y+c.H, r.Y+r.H) - max(c.Y, r.Y)
		overlapW := min(c.X+c.W, r.X+r.W) - max(c.X, r.X)
		midX, midY, cmx, cmy := r.X+r.W/2, r.Y+r.H/2, c.X+c.W/2, c.Y+c.H/2
		var dist float64
		ok := false
		switch d {
		case Left:
			if overlapH > eps && midX < cmx {
				dist, ok = c.X-(r.X+r.W), true
			}
		case Right:
			if overlapH > eps && midX > cmx {
				dist, ok = r.X-(c.X+c.W), true
			}
		case Up:
			if overlapW > eps && midY < cmy {
				dist, ok = c.Y-(r.Y+r.H), true
			}
		case Down:
			if overlapW > eps && midY > cmy {
				dist, ok = r.Y-(c.Y+c.H), true
			}
		}
		if ok && (best == "" || dist < bestDist) {
			best, bestDist = p.ID, dist
		}
	}
	if best == "" {
		return "", false
	}
	l.Focused = best
	return best, true
}

// Leaves returns pane ids in tree order.
func (l *Layout) Leaves() []string { return l.Root.leaves() }

// MarshalSaved / UnmarshalSaved are the on-disk helpers for layouts.json (session id -> Saved).
func MarshalSaved(m map[string]*Saved) ([]byte, error) { return json.Marshal(m) }
func UnmarshalSaved(d []byte) (map[string]*Saved, error) {
	m := map[string]*Saved{}
	err := json.Unmarshal(d, &m)
	return m, err
}
