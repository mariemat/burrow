package main

import (
	"runtime"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	menuEventNewPane   = "menu:new-pane"
	menuEventClosePane = "menu:close-pane"
)

// buildAppMenu runs BEFORE OnStartup, so a.ctx is read inside the closures.
func (a *App) buildAppMenu() *menu.Menu {
	m := menu.NewMenu()
	if runtime.GOOS == "darwin" {
		m.Append(menu.AppMenu())
	}
	emit := func(name string) func(*menu.CallbackData) {
		return func(_ *menu.CallbackData) {
			if a.ctx != nil {
				wailsruntime.EventsEmit(a.ctx, name)
			}
		}
	}
	file := m.AddSubmenu("File")
	file.AddText("New Shell Pane", keys.CmdOrCtrl("t"), emit(menuEventNewPane))
	file.AddText("Close Pane", keys.CmdOrCtrl("w"), emit(menuEventClosePane))
	if runtime.GOOS == "darwin" {
		m.Append(menu.EditMenu())
	}
	win := m.AddSubmenu("Window")
	win.AddText("Minimize", keys.CmdOrCtrl("m"), func(_ *menu.CallbackData) {
		if a.ctx != nil {
			wailsruntime.WindowMinimise(a.ctx)
		}
	})
	win.AddText("Zoom", nil, func(_ *menu.CallbackData) {
		if a.ctx != nil {
			wailsruntime.WindowToggleMaximise(a.ctx)
		}
	})
	return m
}
