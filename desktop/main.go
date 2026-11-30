package main

import (
	"embed"
	"flag"
	"runtime"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var aboutIconBytes []byte

// Version is overridden via -ldflags "-X main.Version=x.y.z".
var Version = "dev"

const AppName = "Burrow"

// logName is the lowercase log dir/file stem ($TMPDIR/burrow/burrow.log).
const logName = "burrow"

func main() {
	debug := flag.Bool("debug", false, "Enable DEBUG-level file logging")
	flag.Parse()

	logger := InitLogging(logName, *debug)
	logger.Info("starting", "app", AppName, "version", Version, "debug", *debug, "logfile", LogFilePath(logName),
		"os", runtime.GOOS, "arch", runtime.GOARCH, "go", runtime.Version())
	captureCrashes(logger)

	forceDarkChrome()
	app := NewApp()
	err := wails.Run(&options.App{
		Title:            AppName,
		Width:            1400,
		Height:           900,
		MinWidth:         700,
		MinHeight:        400,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: &options.RGBA{R: 30, G: 30, B: 30, A: 255},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		Menu:             app.buildAppMenu(),
		Bind:             []interface{}{app},
		// Linux has no bundle: the window icon is set here, and ProgramName is the WM_CLASS /
		// Wayland app id that the launcher's burrow.desktop (StartupWMClass) matches for the dock icon.
		Windows: &windows.Options{Theme: windows.Dark},
		Linux:   &linux.Options{Icon: aboutIconBytes, ProgramName: "burrow"},
		Mac: &mac.Options{
			TitleBar:   mac.TitleBarDefault(),
			Appearance: mac.NSAppearanceNameDarkAqua,
			About:      &mac.AboutInfo{Title: AppName, Message: "Version " + Version, Icon: aboutIconBytes},
		},
	})
	if err != nil {
		logger.Error("wails.Run returned an error", "err", err)
	}
}
