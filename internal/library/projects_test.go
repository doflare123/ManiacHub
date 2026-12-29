package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProjectKinds(t *testing.T) {
	base := t.TempDir()
	write := func(name, value string) string {
		t.Helper()
		path := filepath.Join(base, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	jar := write("mods/maniacrev.jar", "1")
	extra := write("build/extra.jar", "2")
	write("saves/one/level.dat", "one")
	write("saves/two/level.dat", "two")
	write("saves/invalid/a", "x")
	l, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	names, err := Worlds(base)
	if err != nil || len(names) != 2 {
		t.Fatal(names, err)
	}
	r := Request{Kind: "pack", Game: "1.20.1", Loader: "Forge", Path: base, World: "one", Manual: []string{jar, jar, extra}}
	save := func(r Request) Profile {
		t.Helper()
		p, e := l.Save(r)
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	reject := func(r Request) {
		t.Helper()
		if _, e := l.Save(r); e == nil {
			t.Fatal("unexpected success", r)
		}
	}
	pack := save(r)
	if len(pack.Mods) != 2 || len(pack.Manual) != 2 || pack.World != "" {
		t.Fatal(pack)
	}
	r.Kind = "world"
	r.World = "../two"
	reject(r)
	r.World = "one"
	world := save(r)
	r.ID = world.ID
	write("saves/two/level.dat", "modified")
	write("saves/one/playerdata/ignore.dat", "private")
	if save(r).WorldChanged {
		t.Fatal("other world affected snapshot")
	}
	write("saves/one/region/r.mca", "block")
	if !save(r).WorldChanged {
		t.Fatal("missed map change")
	}
	r.World = "two"
	if !save(r).WorldChanged {
		t.Fatal("missed switch")
	}
	r.Manual = []string{write("build/maniacrev.jar", "conflict")}
	reject(r)
	r.Manual = []string{filepath.Join(base, "missing.jar")}
	reject(r)
	r.Manual = nil
	if err = os.Remove(filepath.Join(base, "saves/two/level.dat")); err != nil {
		t.Fatal(err)
	}
	reject(r)
	r = Request{Kind: "mod", Path: jar, Name: "ManiacRev", Game: "1.20.1", Loader: "Forge"}
	mod := save(r)
	reject(r)
	r.ID = mod.ID
	r.Path = extra
	updated := save(r)
	if updated.ID != mod.ID || len(updated.Mods) != 1 || len(updated.Removed) != 1 {
		t.Fatal(updated)
	}
	r.ID = ""
	reject(r)
	all, err := l.List()
	if err != nil || len(all) != 3 {
		t.Fatal(all, err)
	}
	for _, item := range all {
		if item.ID == world.ID && (item.World != "two" || len(item.Mods) != 2) {
			t.Fatal(item)
		}
	}
	if data, err := os.ReadFile(jar); err != nil || string(data) != "1" {
		t.Fatal("source changed")
	}
}

func TestOldProfile(t *testing.T) {
	l, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if _, err = l.db.Exec(`INSERT INTO profiles VALUES('old','{"Name":"first"}')`); err != nil {
		t.Fatal(err)
	}
	all, err := l.List()
	if err != nil || len(all) != 1 || all[0].ID != "old" || all[0].Kind != "pack" {
		t.Fatal(all, err)
	}
}
