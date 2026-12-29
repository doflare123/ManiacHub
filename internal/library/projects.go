package library

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type Request struct {
	ID, Name, Kind, Path, Game, Loader, World string
	Manual                                    []string
}

func Worlds(path string) ([]string, error) {
	dir, err := location(path)
	if err != nil {
		return nil, err
	}
	saves := filepath.Join(dir, "saves")
	info, err := os.Lstat(saves)
	if os.IsNotExist(err) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("Нужна обычная папка saves")
	}
	entries, err := os.ReadDir(saves)
	if err != nil {
		return nil, err
	}
	worlds := []string{}
	for _, e := range entries {
		if !e.IsDir() || e.Type()&os.ModeSymlink != 0 {
			continue
		}
		level, err := os.Lstat(filepath.Join(saves, e.Name(), "level.dat"))
		if err == nil && level.Mode().IsRegular() {
			worlds = append(worlds, e.Name())
		}
	}
	return worlds, nil
}

func worldHash(dir, world string) (string, error) {
	names, err := Worlds(dir)
	if err != nil {
		return "", err
	}
	found := false
	for _, n := range names {
		if n == world {
			found = true
		}
	}
	if !found {
		return "", fmt.Errorf("Выберите доступную карту из saves с файлом level.dat")
	}
	root, err := os.OpenRoot(filepath.Join(dir, "saves", world))
	if err != nil {
		return "", err
	}
	defer root.Close()
	h := sha256.New()
	err = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch strings.ToLower(path) {
			case "playerdata", "stats", "advancements":
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || path == "session.lock" || path == "level.dat_old" {
			return nil
		}
		sum, err := digest(root, filepath.FromSlash(path))
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%q:%s\n", path, sum)
		return nil
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func jarPath(path string) (string, error) {
	if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Ext(path), ".jar") {
		return "", fmt.Errorf("Выберите JAR-файл")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("Нужен обычный JAR-файл")
	}
	return filepath.EvalSymlinks(path)
}

func scanFiles(p *Profile, manual []string) error {
	p.Mods = map[string]string{}
	p.Manual = []string{}
	sources := map[string]string{}
	add := func(path string, own bool) error {
		resolved, err := jarPath(path)
		if err != nil {
			return err
		}
		name := filepath.Base(resolved)
		key := strings.ToLower(name)
		if prev, ok := sources[key]; ok {
			if !strings.EqualFold(prev, resolved) {
				return fmt.Errorf("Два разных файла с именем %s", name)
			}
		} else {
			root, err := os.OpenRoot(filepath.Dir(resolved))
			if err != nil {
				return err
			}
			defer root.Close()
			sum, err := digest(root, name)
			if err != nil {
				return err
			}
			sources[key] = resolved
			p.Mods[name] = sum
		}
		if own {
			for _, prev := range p.Manual {
				if strings.EqualFold(prev, resolved) {
					return nil
				}
			}
			p.Manual = append(p.Manual, resolved)
		}
		return nil
	}
	if p.Kind == "mod" {
		return add(p.Path, true)
	}
	dir := filepath.Join(p.Path, "mods")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.EqualFold(filepath.Ext(entry.Name()), ".jar") {
			if err = add(filepath.Join(dir, entry.Name()), false); err != nil {
				return err
			}
		}
	}
	for _, path := range manual {
		if err = add(path, true); err != nil {
			return err
		}
	}
	return nil
}
