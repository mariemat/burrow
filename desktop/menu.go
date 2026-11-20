package main

import (
	"context"
	"fmt"
	"runtime"

	"burrow/desktop/internal/model"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// appMenu keeps handles to the stateful items so sync() can reflect model state (checks, radios, disabled).
type appMenu struct {
	root      *menu.Menu
	group     *menu.MenuItem
	needsMe   *menu.MenuItem
	closeSess *menu.MenuItem
	destroy   *menu.MenuItem
	starred   [9]*menu.MenuItem
	modes     map[string]*menu.MenuItem
	scopes    map[string]*menu.MenuItem
	sorts     map[string]*menu.MenuItem
	filters   map[string]*menu.MenuItem
	hooks     *menu.MenuItem
	last      string
}

// buildAppMenu runs BEFORE OnStartup, so a.ctx is read inside the closures.
func (a *App) buildAppMenu() *menu.Menu {
	am := &appMenu{modes: map[string]*menu.MenuItem{}, scopes: map[string]*menu.MenuItem{},
		sorts: map[string]*menu.MenuItem{}, filters: map[string]*menu.MenuItem{}}
	a.menu = am
	m := menu.NewMenu()
	am.root = m
	if runtime.GOOS == "darwin" {
		m.Append(menu.AppMenu())
	}
	// run executes an action off the UI thread (some block on process termination).
	run := func(f func()) func(*menu.CallbackData) {
		return func(_ *menu.CallbackData) {
			if a.model == nil {
				return
			}
			go f()
		}
	}
	ev := func(name string, data ...any) func(*menu.CallbackData) {
		return func(_ *menu.CallbackData) { a.uiEvent(name, data...) }
	}
	cmd := keys.CmdOrCtrl
	shift := func(k string) *keys.Accelerator { return keys.Combo(k, keys.CmdOrCtrlKey, keys.ShiftKey) }

	file := m.AddSubmenu("File")
	file.AddText("New Session…", cmd("n"), ev("ui:new-session"))
	file.AddText("Open Session", nil, ev("ui:open-selected"))
	file.AddSeparator()
	file.AddText("Rename Session…", cmd("r"), ev("ui:rename"))
	file.AddText("Toggle Star", cmd("s"), run(func() { a.model.ToggleStarSelected() }))
	file.AddSeparator()
	am.closeSess = file.AddText("Close Session", nil, ev("ui:close-session"))
	am.destroy = file.AddText("Destroy Session…", nil, ev("ui:destroy"))
	file.AddSeparator()
	file.AddText("Close Shell", cmd("w"), run(func() { a.model.CloseShell() }))
	if runtime.GOOS != "darwin" {
		file.AddSeparator()
		file.AddText("Quit", cmd("q"), func(_ *menu.CallbackData) { a.quitApp() })
	}

	if runtime.GOOS == "darwin" {
		m.Append(menu.EditMenu())
	}

	find := m.AddSubmenu("Find")
	find.AddText("Find Session", cmd("p"), ev("ui:focus", "search"))
	find.AddText("Focus Session List", cmd("l"), ev("ui:focus", "list"))
	find.AddText("Focus Terminal", keys.CmdOrCtrl("escape"), ev("ui:focus", "terminal"))

	view := m.AddSubmenu("View")
	view.AddText("Toggle Sidebar", keys.Combo("s", keys.ControlKey, keys.CmdOrCtrlKey), ev("ui:toggle-sidebar"))
	view.AddSeparator()
	am.group = view.AddCheckbox("Group by Directory", false, shift("g"), run(func() {
		a.model.SetGroupByCwd(!a.model.State().Query.GroupByCwd)
	}))
	am.needsMe = view.AddCheckbox("Needs Me First", false, shift("u"), run(func() {
		a.model.SetNeedsMeFirst(!a.model.State().Query.NeedsMeFirst)
	}))
	scope := view.AddSubmenu("Scope")
	for _, s := range [][2]string{{"live", "Live"}, {"history", "History"}, {"all", "All"}} {
		v := s[0]
		am.scopes[v] = scope.AddRadio(s[1], false, nil, run(func() { a.model.SetScope(v) }))
	}
	sort := view.AddSubmenu("Sort by")
	for _, s := range [][2]string{{"name", "Name A to Z"}, {"createdNewest", "Created, newest first"},
		{"createdOldest", "Created, oldest first"}, {"lastActivity", "Last activity"}} {
		v := s[0]
		am.sorts[v] = sort.AddRadio(s[1], false, nil, run(func() { a.model.SetSort(v) }))
	}
	filt := view.AddSubmenu("Show")
	for _, s := range [][2]string{{"all", "All sessions"}, {"starred", "Starred"}, {"working", "Working"},
		{"needsApproval", "Needs approval"}, {"done", "Done"}} {
		v := s[0]
		am.filters[v] = filt.AddRadio(s[1], false, nil, run(func() { a.model.SetFilter(v) }))
	}

	sess := m.AddSubmenu("Session")
	for i := 0; i < 9; i++ {
		n := i + 1
		am.starred[i] = sess.AddText(fmt.Sprintf("Starred Session %d", n), cmd(fmt.Sprint(n)), run(func() { _ = a.model.OpenStarred(n) }))
		am.starred[i].Disabled = true
	}

	pane := m.AddSubmenu("Pane")
	pane.AddText("Split Right", cmd("d"), run(func() { _ = a.model.SplitRight() }))
	pane.AddText("Split Down", shift("d"), run(func() { _ = a.model.SplitDown() }))
	pane.AddSeparator()
	for _, d := range [][2]string{{"left", "Focus Pane Left"}, {"right", "Focus Pane Right"}, {"up", "Focus Pane Up"}, {"down", "Focus Pane Down"}} {
		dir := d[0]
		pane.AddText(d[1], keys.Combo(dir, keys.CmdOrCtrlKey, keys.OptionOrAltKey), run(func() { a.model.MoveFocus(dir) }))
	}

	set := m.AddSubmenu("Settings")
	mode := set.AddSubmenu("Default Claude Mode")
	for _, s := range [][2]string{{"manual", "Manual"}, {"plan", "Plan"}, {"auto", "Auto"}, {"acceptEdits", "Accept Edits"}} {
		v := s[0]
		am.modes[v] = mode.AddRadio(s[1], false, nil, run(func() { a.model.SetPermissionMode(v) }))
	}
	am.hooks = set.AddText("Install Claude Code Hooks…", nil, ev("ui:hooks"))

	win := m.AddSubmenu("Window")
	win.AddText("Minimize", cmd("m"), func(_ *menu.CallbackData) {
		if a.ctx != nil {
			wailsruntime.WindowMinimise(a.ctx)
		}
	})
	win.AddText("Zoom", nil, func(_ *menu.CallbackData) {
		if a.ctx != nil {
			wailsruntime.WindowToggleMaximise(a.ctx)
		}
	})

	help := m.AddSubmenu("Help")
	help.AddText("About Burrow", nil, ev("ui:about"))
	return m
}

// sync reflects the model state into item checks/disabled; the native menu is only rebuilt when something changed.
func (am *appMenu) sync(ctx context.Context, st model.UIState) {
	if am == nil || am.root == nil {
		return
	}
	radio := func(items map[string]*menu.MenuItem, cur string) {
		for k, it := range items {
			it.Checked = k == cur
		}
	}
	am.group.Checked = st.Query.GroupByCwd
	am.needsMe.Checked = st.Query.NeedsMeFirst
	radio(am.scopes, string(st.Query.Scope))
	radio(am.sorts, string(st.Query.Sort))
	radio(am.filters, string(st.Query.Filter))
	mode := st.PermissionMode
	if mode == "" {
		mode = "auto"
	}
	radio(am.modes, mode)
	for i, it := range am.starred {
		it.Disabled = i+1 > st.StarredCount
	}
	am.closeSess.Disabled = st.SelectedID == "" || !contains(st.Owned, st.SelectedID)
	am.destroy.Disabled = st.SelectedID == ""
	if st.HooksInstalled {
		am.hooks.Label = "Remove Claude Code Hooks…"
	} else {
		am.hooks.Label = "Install Claude Code Hooks…"
	}
	sig := fmt.Sprint(st.Query.GroupByCwd, st.Query.NeedsMeFirst, st.Query.Scope, st.Query.Sort, st.Query.Filter, mode,
		st.StarredCount, am.closeSess.Disabled, am.destroy.Disabled, st.HooksInstalled)
	if sig == am.last {
		return
	}
	am.last = sig
	wailsruntime.MenuUpdateApplicationMenu(ctx)
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
