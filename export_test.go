package main

import (
	"maniachub/internal/library"
	"maniachub/internal/release"
	"os"
	"path/filepath"
	"testing"
)

func TestSyncCopy(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "mods"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mods", "demo.jar"), []byte("demo"), 0600); err != nil {
		t.Fatal(err)
	}
	lib, err := library.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	app := App{lib: lib, out: exports{dir: t.TempDir()}}
	p, err := lib.Save(library.Request{Path: dir, Kind: "pack", Game: "1.20.1", Loader: "Forge"})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := app.Inspect(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	a, err := app.Export(release.Options{Ticket: plan.Ticket, Paths: []string{"mods/demo.jar"}, Formats: []string{"zip"}, Version: "1", Rights: true})
	if err != nil || len(a) != 1 || a[0].Error != "" {
		t.Fatal(a, err)
	}
	profiles := []library.Profile{p}
	if _, err = copyZIP(a[0], dir, profiles); err == nil {
		t.Fatal("wrote to profile")
	}
	dest := t.TempDir()
	filename, err := copyZIP(a[0], dest, profiles)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filename)
	if err != nil || info.Size() != a[0].Size {
		t.Fatal("copy incomplete")
	}
	if _, err = copyZIP(a[0], dest, profiles); err == nil {
		t.Fatal("overwritten")
	}
}
