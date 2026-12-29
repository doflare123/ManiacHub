package main

import (
	"maniachub/internal/library"
	"maniachub/internal/release"
	"os"
	"path/filepath"
	"testing"
)

func TestRemoveProfile(t *testing.T) {
	dir := t.TempDir()
	write := func(rel string) string {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("unchanged"), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	jar := write("mods/mine.jar")
	world := write("saves/one/level.dat")
	db := filepath.Join(t.TempDir(), "library.db")
	l, err := library.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	app := App{lib: l, out: exports{dir: t.TempDir()}}
	r := library.Request{Path: dir, Kind: "pack", Game: "1.20.1", Loader: "Forge"}
	pack, err := app.Save(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Kind = "world"
	r.World = "one"
	mapped, err := app.Save(r)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := app.Inspect(pack.ID)
	if err != nil {
		t.Fatal(err)
	}
	o := release.Options{Ticket: plan.Ticket, Paths: []string{"mods/mine.jar"}, Formats: []string{"zip"}, Version: "1", Rights: true}
	files, err := app.Export(o)
	if err != nil || len(files) != 1 || files[0].Error != "" {
		t.Fatal(files, err)
	}
	if err = app.RemoveProfile(pack.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = app.Export(o); err == nil || len(app.out.artifacts) != 0 {
		t.Fatal("stale export")
	}
	if _, err = os.Stat(files[0].Path); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{jar, world} {
		if data, err := os.ReadFile(path); err != nil || string(data) != "unchanged" {
			t.Fatal(path, err)
		}
	}
	all, err := app.Profiles()
	if err != nil || len(all) != 1 || all[0].ID != mapped.ID {
		t.Fatal(all, err)
	}
	r.Kind = "pack"
	r.World = ""
	again, err := app.Save(r)
	if err != nil || again.ID != pack.ID {
		t.Fatal(again, err)
	}
	if err = os.Rename(jar, jar+".offline"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []library.Profile{again, mapped} {
		if err = app.RemoveProfile(p.ID); err != nil {
			t.Fatal(err)
		}
	}
	other, err := library.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if all, err = other.List(); err != nil || len(all) != 0 {
		t.Fatal(all, err)
	}
}
