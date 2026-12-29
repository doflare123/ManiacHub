package main

import (
	"context"
	"embed"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"log"
	"maniachub/internal/library"
	"maniachub/internal/notes"
	"os"
	"path/filepath"
)

//go:embed all:frontend/dist
var assets embed.FS

type App struct {
	out   exports
	login login
	ctx   context.Context
	lib   *library.Library
}

func (a *App) Choose() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Выберите папку профиля с каталогом mods"})
}
func (a *App) Profiles() ([]library.Profile, error)            { return a.lib.List() }
func (a *App) Save(r library.Request) (library.Profile, error) { return a.lib.Save(r) }
func (a *App) Worlds(path string) ([]string, error)            { return library.Worlds(path) }
func (a *App) Jar() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Выберите мод", Filters: []runtime.FileFilter{{DisplayName: "Мод Minecraft", Pattern: "*.jar"}}})
}
func (a *App) Models() ([]string, error) { return notes.Models(a.ctx) }
func (a *App) Translate(model, text string) (string, error) {
	return notes.Translate(a.ctx, model, text)
}
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	dir = filepath.Join(dir, "ManiacHub")
	if err = os.MkdirAll(dir, 0700); err != nil {
		log.Fatal(err)
	}
	lib, err := library.Open(filepath.Join(dir, "library.db"))
	if err != nil {
		log.Fatal(err)
	}
	a.lib = lib
	a.out.dir = filepath.Join(dir, "exports")
}
func main() {
	app := &App{}
	err := wails.Run(&options.App{Title: "ManiacHub", Width: 1170, Height: 780, MinWidth: 900, MinHeight: 620, BackgroundColour: options.NewRGB(16, 19, 22), AssetServer: &assetserver.Options{Assets: assets}, OnStartup: app.startup, OnShutdown: func(context.Context) {
		if app.lib != nil {
			app.lib.Close()
		}
	}, Bind: []interface{}{app}})
	if err != nil {
		log.Fatal(err)
	}
}

func (a *App) RemoveProfile(id string) error {
	a.out.mu.Lock()
	defer a.out.mu.Unlock()
	if err := a.lib.Remove(id); err != nil {
		return err
	}
	if a.out.plan != nil && a.out.plan.ProjectID() == id {
		a.out.plan = nil
	}
	for path, artifact := range a.out.artifacts {
		if artifact.Project == id {
			delete(a.out.artifacts, path)
		}
	}
	return nil
}
