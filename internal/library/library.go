package library

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	_ "github.com/glebarez/go-sqlite"
)

type Profile struct {
	ID, Name, Path, Game, Loader, Kind, World, WorldHash string
	WorldChanged                                         bool
	Manual                                               []string
	Scanned                                              int64
	Mods                                                 map[string]string
	Added, Changed, Removed                              []string
}
type Library struct {
	db *sql.DB
	mu sync.Mutex
}

func Open(path string) (*Library, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec("CREATE TABLE IF NOT EXISTS profiles (id TEXT PRIMARY KEY, snapshot TEXT NOT NULL)")
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Library{db: db}, nil
}
func (l *Library) Close() error { return l.db.Close() }
func (l *Library) List() ([]Profile, error) {
	rows, err := l.db.Query("SELECT id,snapshot FROM profiles ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := []Profile{}
	for rows.Next() {
		var raw string
		var p Profile
		if err = rows.Scan(&p.ID, &raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(raw), &p); err != nil {
			return nil, err
		}
		if p.Kind == "" {
			p.Kind = "pack"
		}
		all = append(all, p)
	}
	return all, rows.Err()
}
func location(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("Выберите полный путь к профилю")
	}
	base, err := filepath.EvalSymlinks(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	for _, sub := range []string{"", ".minecraft", "minecraft"} {
		dir := filepath.Join(base, sub)
		if sub != "" {
			info, e := os.Lstat(dir)
			if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				continue
			}
		}
		info, e := os.Lstat(filepath.Join(dir, "mods"))
		if e == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
			return dir, nil
		}
	}
	return "", fmt.Errorf("Нет папки mods. Выберите игровой профиль или папку .minecraft")
}
func digest(root *os.Root, name string) (string, error) {
	f, err := root.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
func (l *Library) Save(r Request) (Profile, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var p, old Profile
	var err error
	p.Kind = r.Kind
	switch p.Kind {
	case "mod":
		p.Path, err = jarPath(r.Path)
	case "pack", "world":
		p.Path, err = location(r.Path)
	default:
		return p, fmt.Errorf("Неизвестный тип проекта")
	}
	if err != nil {
		return p, err
	}
	id := strings.ToLower(p.Path)
	if p.Kind == "world" {
		id = "world:" + id
	}
	var raw string
	if p.Kind == "mod" {
		projects, e := l.List()
		if e != nil {
			return p, e
		}
		for _, item := range projects {
			if item.Kind == "mod" && item.ID != r.ID && strings.EqualFold(item.Path, p.Path) {
				return p, fmt.Errorf("Этот JAR уже добавлен как отдельный мод")
			}
		}
		id = "mod:" + rand.Text()
	}
	if r.ID != "" {
		id = r.ID
	}
	err = l.db.QueryRow("SELECT snapshot FROM profiles WHERE id=?", id).Scan(&raw)
	existing := err == nil
	if existing {
		if err = json.Unmarshal([]byte(raw), &old); err != nil {
			return p, err
		}
		if old.Kind == "" {
			old.Kind = "pack"
		}
		if old.Kind != p.Kind {
			return p, fmt.Errorf("Создайте отдельный проект для другого типа")
		}
		if r.ID == "" {
			return p, fmt.Errorf("Проект уже в библиотеке. Откройте его настройки")
		}
	} else if err != sql.ErrNoRows {
		return p, err
	} else if r.ID != "" {
		return p, fmt.Errorf("Проект не найден")
	}
	p.ID = id
	p.Game, p.Loader = strings.TrimSpace(r.Game), strings.TrimSpace(r.Loader)
	if p.Game == "" || p.Loader == "" {
		return p, fmt.Errorf("Укажите версию Minecraft и загрузчик")
	}
	p.Name = strings.TrimSpace(r.Name)
	if p.Name == "" {
		p.Name = filepath.Base(p.Path)
		if p.Kind == "mod" {
			p.Name = strings.TrimSuffix(p.Name, filepath.Ext(p.Name))
		} else if p.Name == ".minecraft" || p.Name == "minecraft" {
			p.Name = filepath.Base(filepath.Dir(p.Path))
		}
	}
	if p.Kind == "world" {
		p.World = r.World
		p.WorldHash, err = worldHash(p.Path, p.World)
		if err != nil {
			return p, err
		}
		p.WorldChanged = existing && (old.World != p.World || old.WorldHash != p.WorldHash)
	}
	if err = scanFiles(&p, r.Manual); err != nil {
		return p, err
	}
	if existing {
		for name, sum := range p.Mods {
			if prev, ok := old.Mods[name]; !ok {
				p.Added = append(p.Added, name)
			} else if prev != sum {
				p.Changed = append(p.Changed, name)
			}
		}
		for name := range old.Mods {
			if _, ok := p.Mods[name]; !ok {
				p.Removed = append(p.Removed, name)
			}
		}
		sort.Strings(p.Added)
		sort.Strings(p.Changed)
		sort.Strings(p.Removed)
	}
	p.Scanned = time.Now().UnixMilli()
	data, err := json.Marshal(p)
	if err != nil {
		return p, err
	}
	_, err = l.db.Exec("INSERT OR REPLACE INTO profiles(id,snapshot) VALUES(?,?)", id, string(data))
	return p, err
}

// Remove forgets one library entry even when its source is offline.
func (l *Library) Remove(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err := l.db.Exec("DELETE FROM profiles WHERE id = ?", id)
	return err
}
