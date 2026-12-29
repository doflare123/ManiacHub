package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshots(t *testing.T) {
	base := t.TempDir()
	mods := filepath.Join(base, ".minecraft", "mods")
	if err := os.MkdirAll(mods, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(mods, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.JAR", "one")
	write("b.jar", "b")
	write("x.zip", "ignored")
	write("z.jar.disabled", "ignored")
	path := filepath.Join(t.TempDir(), "test.db")
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := l.Save(Request{Path: base, Game: "1.20.1", Loader: "Forge", Kind: "pack"})
	if err != nil || len(p.Mods) != 2 || len(p.Added) != 0 {
		t.Fatal(p, err)
	}
	if err = l.Close(); err != nil {
		t.Fatal(err)
	}
	l, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	write("a.JAR", "two")
	write("c.jar", "c")
	if err = os.Remove(filepath.Join(mods, "b.jar")); err != nil {
		t.Fatal(err)
	}
	p, err = l.Save(Request{ID: p.ID, Path: p.Path, Game: "1.20.1", Loader: "Forge", Kind: "pack"})
	if err != nil || len(p.Added) != 1 || len(p.Changed) != 1 || len(p.Removed) != 1 {
		t.Fatal(p, err)
	}
	if err = os.Rename(mods, mods+"-offline"); err != nil {
		t.Fatal(err)
	}
	if _, err = l.Save(Request{ID: p.ID, Path: base, Game: "1", Loader: "Forge", Kind: "pack"}); err == nil {
		t.Fatal("missing mods accepted")
	}
	all, err := l.List()
	if err != nil || len(all) != 1 || all[0].Changed[0] != "a.JAR" {
		t.Fatal(all, err)
	}
}

func TestLocalProfile(t *testing.T) {
	path := os.Getenv("MANIACHUB_TEST_PROFILE")
	if path == "" {
		t.Skip("no local profile selected")
	}
	l, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	p, err := l.Save(Request{Path: path, Game: "1.20.1", Loader: "Forge", Kind: "pack"})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("JAR files: %d", len(p.Mods))
	if world := os.Getenv("MANIACHUB_TEST_WORLD"); world != "" {
		w, e := l.Save(Request{Path: path, Kind: "world", World: world, Game: p.Game, Loader: p.Loader})
		if e != nil || w.WorldHash == "" || len(w.Mods) != len(p.Mods) {
			t.Fatal("world scan failed", e)
		}
		t.Log("World scanned:", w.World)
	}
}
