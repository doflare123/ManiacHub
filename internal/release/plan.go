package release

import (
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"maniachub/internal/library"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

type Entry struct {
	Path                                   string
	Size                                   int64
	Own                                    bool
	Modrinth, CurseForge                   string
	base, rel, digest, one, five, download string
	fingerprint                            uint32
	project, file                          int
}
type Plan struct {
	Ticket  string
	Entries []Entry
	MR, CF  string
	profile library.Profile
}

var folders = []string{"config", "defaultconfigs", "kubejs", "scripts", "resourcepacks", "shaderpacks", "datapacks", "global_packs", "patchouli_books", "openloader", "maniacrev"}

func allowed(name string) bool {
	for _, part := range strings.Split(strings.ToLower(name), "/") {
		if strings.HasPrefix(part, ".") {
			return false
		}
		switch part {
		case "logs", "crash-reports", "cache", "backups", "screenshots", "playerdata", "advancements", "stats", "session.lock", "level.dat_old", "options.txt", "servers.dat", "usercache.json", "usernamecache.json", "local", "saves", "skinrestorer":
			return false
		}
		for _, s := range []string{"password", "credential", "secret", "apikey", "api_key", "api-key", "access_token", "token", "account", "oauth", "sessionid", "webhook"} {
			if strings.Contains(part, s) {
				return false
			}
		}
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".jar", ".exe", ".dll", ".bat", ".cmd", ".ps1", ".lnk", ".log", ".bak", ".old", ".key", ".pem", ".pfx", ".db", ".sqlite", ".env":
		return false
	}
	return true
}

// CurseForge uses MurmurHash2 with seed 1 after removing four ASCII whitespace bytes.
func fingerprint(b []byte) uint32 {
	n := 0
	for _, c := range b {
		if c != 9 && c != 10 && c != 13 && c != 32 {
			b[n] = c
			n++
		}
	}
	b = b[:n]
	const m uint32 = 0x5bd1e995
	h := uint32(n) ^ 1
	for len(b) >= 4 {
		k := binary.LittleEndian.Uint32(b)
		k *= m
		k ^= k >> 24
		k *= m
		h = h*m ^ k
		b = b[4:]
	}
	if len(b) > 0 {
		for i, c := range b {
			h ^= uint32(c) << (8 * i)
		}
		h *= m
	}
	h ^= h >> 13
	h *= m
	return h ^ (h >> 15)
}
func (e Entry) open() (*os.File, error) {
	root, err := os.OpenRoot(e.base)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.Open(filepath.FromSlash(e.rel))
}
func (e *Entry) inspect(expected string) error {
	f, err := e.open()
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("Недопустимый файл %s", e.Path)
	}
	e.Size = info.Size()
	h := sha256.New()
	if expected != "" {
		const limit = 512 << 20
		if e.Size > limit {
			return fmt.Errorf("JAR больше 512 МБ: %s", e.Path)
		}
		data, err := io.ReadAll(io.LimitReader(f, limit+1))
		if err != nil {
			return err
		}
		h.Write(data)
		e.one = fmt.Sprintf("%x", sha1.Sum(data))
		e.five = fmt.Sprintf("%x", sha512.Sum512(data))
		e.fingerprint = fingerprint(data)
	} else if _, err = io.Copy(h, f); err != nil {
		return err
	}
	e.digest = fmt.Sprintf("%x", h.Sum(nil))
	if expected != "" && expected != e.digest {
		return fmt.Errorf("%s изменился. Повторите сканирование", e.Path)
	}
	return nil
}
func Prepare(p library.Profile) (*Plan, error) {
	plan := &Plan{Ticket: rand.Text(), profile: p, MR: "Не проверено", CF: "Не проверено"}
	manual := map[string]string{}
	for _, f := range p.Manual {
		manual[strings.ToLower(filepath.Base(f))] = f
	}
	for name, hash := range p.Mods {
		if !filepath.IsLocal(name) || filepath.Base(name) != name || hash == "" {
			return nil, fmt.Errorf("Некорректный JAR")
		}
		e := Entry{Path: "mods/" + name, base: p.Path, rel: "mods/" + name}
		if src, ok := manual[strings.ToLower(name)]; ok {
			e.Own = true
			e.base = filepath.Dir(src)
			e.rel = filepath.Base(src)
		}
		if err := e.inspect(hash); err != nil {
			return nil, err
		}
		plan.Entries = append(plan.Entries, e)
	}
	if p.Kind != "mod" {
		root, err := os.OpenRoot(p.Path)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		dirs := append([]string{}, folders...)
		if p.Kind == "world" {
			if !filepath.IsLocal(p.World) || filepath.Base(p.World) != p.World || p.World == "." {
				return nil, fmt.Errorf("Неверное имя карты")
			}
			dirs = append(dirs, "saves/"+p.World)
		}
		for _, dir := range dirs {
			world := strings.HasPrefix(dir, "saves/")
			hasLevel := false
			if world {
				info, err := root.Lstat("saves")
				if err != nil || !info.IsDir() {
					return nil, fmt.Errorf("Нет папки saves")
				}
			}
			info, err := root.Lstat(filepath.FromSlash(dir))
			if os.IsNotExist(err) && !world {
				continue
			}
			if err != nil {
				return nil, err
			}
			if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return nil, fmt.Errorf("Ожидалась обычная папка %s", dir)
			}
			err = fs.WalkDir(root.FS(), dir, func(name string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if name == dir {
					return nil
				}
				if !allowed(strings.TrimPrefix(name, dir+"/")) {
					if d.IsDir() {
						return fs.SkipDir
					}
					return nil
				}
				if !d.Type().IsRegular() {
					return nil
				}
				if name == dir+"/level.dat" {
					hasLevel = true
				}
				e := Entry{Path: name, rel: name, base: p.Path}
				if err = e.inspect(""); err != nil {
					return err
				}
				plan.Entries = append(plan.Entries, e)
				return nil
			})
			if err != nil {
				return nil, err
			}
			if world && !hasLevel {
				return nil, fmt.Errorf("Нет level.dat выбранной карты")
			}
		}
	}
	sort.Slice(plan.Entries, func(i, j int) bool { return plan.Entries[i].Path < plan.Entries[j].Path })
	return plan, nil
}

func (p *Plan) ProjectID() string { return p.profile.ID }
