package main

import (
	_ "embed"
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	updaternative "github.com/egoist/mygo/plugins/updater/native"
	"github.com/egoist/mygo/ui"
	"mattpocock-pm/internal/config"
	"mattpocock-pm/internal/uiapp"
)

//go:embed assets/AppIcon.png
var appIconPNG []byte

func main() {
	initialPath, showHelp, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "mattpocock-pm: %v\n", err)
		os.Exit(2)
	}
	if showHelp {
		fmt.Print("Usage: mattpocock-pm [project-dir]\n")
		return
	}

	mygo.App.SetName("Matt Pocock PM")
	mygo.Theme.SetSource(mygo.ThemeSystem)

	// The update window is native UI, like the rest of the app.
	mygo.Use(updaternative.New(updater.Options{Icon: appIconPNG}))
	setAppMenu()

	cfgPath, err := config.DefaultPath()
	if err != nil {
		cfgPath = ""
	}

	var win *mygo.Window
	application := uiapp.New(uiapp.Options{
		ConfigPath:  cfgPath,
		InitialPath: initialPath,
		Services: uiapp.Services{
			PickFolder: func(title string, onPicked func(dir string)) {
				go func() {
					paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
						Parent:    win,
						Title:     title,
						Directory: true,
					})
					if err != nil || len(paths) == 0 || paths[0] == "" {
						return
					}
					if win != nil {
						win.Update(func() { onPicked(paths[0]) })
					}
				}()
			},
			OpenExternal: func(url string) {
				go func() { _ = mygo.Shell.OpenExternal(url) }()
			},
			OnThemeChange: func(mode config.ThemeMode) {
				switch mode {
				case config.ThemeLight:
					mygo.Theme.SetSource(mygo.ThemeLight)
				case config.ThemeDark:
					mygo.Theme.SetSource(mygo.ThemeDark)
				default:
					mygo.Theme.SetSource(mygo.ThemeSystem)
				}
			},
			Invalidate: func() {
				if win != nil {
					win.Invalidate()
				}
			},
		},
	})

	mygo.App.WhenReady(func() {
		if err := mygo.App.Dock.SetIcon(appIconPNG); err != nil {
			log.Printf("mattpocock-pm: dock icon: %v", err)
		}

		win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "Matt Pocock PM",
			Width:           1240,
			Height:          800,
			MinWidth:        860,
			MinHeight:       540,
			BackgroundColor: "light-dark(#f8f8f8, #000000)",
			Content:         ui.View(application.View),
		})

		stopPoll := make(chan struct{})
		win.OnFocus(func() {
			if application.RefreshActiveIfChanged() {
				win.Invalidate()
			}
		})
		win.OnClosed(func() {
			close(stopPoll)
		})

		go func() {
			ticker := time.NewTicker(2 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-stopPoll:
					return
				case <-ticker.C:
					win.Update(func() {
						application.RefreshActiveIfChanged()
					})
				}
			}
		}()
	})

	if err := mygo.App.Run(); err != nil {
		log.Printf("mattpocock-pm: %v", err)
		os.Exit(1)
	}
}

// setAppMenu installs the macOS menu bar, which hosts "Check for Updates…"
// in the application menu.
func setAppMenu() {
	if runtime.GOOS != "darwin" {
		return
	}
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu, Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout},
			updater.MenuItem(),
			mygo.Separator(),
			{Role: mygo.RoleServices},
			mygo.Separator(),
			{Role: mygo.RoleHide},
			{Role: mygo.RoleHideOthers},
			{Role: mygo.RoleUnhide},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleFileMenu},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleViewMenu},
		{Role: mygo.RoleWindowMenu},
	}))
}

func parseArgs(args []string) (initialPath string, showHelp bool, err error) {
	for _, arg := range args {
		switch arg {
		case "-h", "--help":
			return "", true, nil
		default:
			if strings.HasPrefix(arg, "-") {
				return "", false, fmt.Errorf("unknown flag %q", arg)
			}
			if initialPath != "" {
				return "", false, fmt.Errorf("unexpected extra argument %q", arg)
			}
			initialPath = arg
		}
	}
	return initialPath, false, nil
}
