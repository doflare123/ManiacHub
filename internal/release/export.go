package release

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Options struct {
	Ticket, Version, LoaderVersion, Author string
	Paths, Formats                         []string
	Rights                                 bool
}
type Artifact struct {
	Format, Path, Error            string
	Version, Game, Loader, Project string
	Size                           int64
	digest                         string
}

var versionPattern = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._+~-]{0,99}$")

func (p *Plan) Export(o Options, output string) ([]Artifact, error) {
	if o.Ticket != p.Ticket {
		return nil, fmt.Errorf("Обновите список файлов")
	}
	if !o.Rights {
		return nil, fmt.Errorf("Подтвердите права на распространение выбранных файлов")
	}
	if !versionPattern.MatchString(o.Version) {
		return nil, fmt.Errorf("Версия релиза должна начинаться с буквы A–Z или цифры, без пробелов")
	}
	selected := map[string]bool{}
	for _, name := range o.Paths {
		selected[name] = true
	}
	var entries []Entry
	for _, e := range p.Entries {
		if selected[e.Path] {
			entries = append(entries, e)
			delete(selected, e.Path)
		} else if strings.HasPrefix(e.Path, "saves/") {
			return nil, fmt.Errorf("Карту нужно включить целиком")
		}
	}
	if len(selected) > 0 || len(entries) == 0 || len(o.Formats) == 0 {
		return nil, fmt.Errorf("Проверьте состав и форматы")
	}
	single := p.profile.Kind == "mod"
	formats := map[string]bool{}
	for _, format := range o.Formats {
		if format != "zip" && !(single && format == "jar") && !(!single && (format == "mr" || format == "cf")) || formats[format] {
			return nil, fmt.Errorf("Проверьте формат экспорта")
		}
		formats[format] = true
	}
	if err := os.MkdirAll(output, 0700); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(output, "release-")
	if err != nil {
		return nil, err
	}
	name := strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune("\\/:*?\"<>|", r) {
			return '_'
		}
		return r
	}, p.profile.Name)
	name = string([]rune(name)[:min(65, len([]rune(name)))])
	stem := "MH-" + name + "-" + o.Version
	result := []Artifact{}
	for _, format := range o.Formats {
		filename := stem + map[string]string{"mr": ".mrpack", "cf": "-curseforge.zip", "zip": ".zip", "jar": ".jar"}[format]
		a := Artifact{Version: o.Version, Game: p.profile.Game, Loader: p.profile.Loader, Project: p.profile.ID, Format: format, Path: filepath.Join(dir, filename)}
		if err := a.write(p.profile.Name, p.profile.Game, p.profile.Loader, single, entries, o); err != nil {
			a.Error = err.Error()
			a.Path = ""
		}
		result = append(result, a)
	}
	return result, nil
}
func copyChecked(w io.Writer, e Entry) error {
	f, err := e.open()
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, h), f)
	if err != nil {
		return err
	}
	if n != e.Size || fmt.Sprintf("%x", h.Sum(nil)) != e.digest {
		return fmt.Errorf("%s изменился. Обновите список файлов", e.Path)
	}
	return nil
}
func (a *Artifact) write(name, game, loader string, single bool, entries []Entry, o Options) (err error) {
	f, err := os.OpenFile(a.Path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			os.Remove(a.Path)
		}
	}()
	h := sha256.New()
	dest := io.MultiWriter(f, h)
	if a.Format == "jar" {
		err = copyChecked(dest, entries[0])
	} else {
		z := zip.NewWriter(dest)
		if err = archive(z, a.Format, name, game, loader, single, entries, o); err == nil {
			err = z.Close()
		}
	}
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		return err
	}
	a.Size = info.Size()
	a.digest = fmt.Sprintf("%x", h.Sum(nil))
	return nil
}
func archive(z *zip.Writer, format, name, game, loader string, single bool, entries []Entry, o Options) error {
	loader = strings.ToLower(strings.TrimSpace(loader))
	files := []any{}
	refs := map[int]bool{}
	manifest := ""
	var data map[string]any
	if format != "zip" {
		if !versionPattern.MatchString(o.LoaderVersion) || !versionPattern.MatchString(game) {
			return fmt.Errorf("Укажите версию Minecraft и точную версию загрузчика")
		}
		loaderKey := map[string]string{"forge": "forge", "neoforge": "neoforge", "fabric": "fabric-loader", "quilt": "quilt-loader"}[loader]
		if loaderKey == "" {
			return fmt.Errorf("Для этого загрузчика доступен только обычный ZIP")
		}
		if format == "mr" {
			manifest = "modrinth.index.json"
			data = map[string]any{"formatVersion": 1, "game": "minecraft", "versionId": o.Version, "name": name, "dependencies": map[string]string{"minecraft": game, loaderKey: o.LoaderVersion}}
		} else {
			manifest = "manifest.json"
			data = map[string]any{"manifestType": "minecraftModpack", "manifestVersion": 1, "name": name, "version": o.Version, "author": o.Author, "overrides": "overrides", "minecraft": map[string]any{"version": game, "modLoaders": []any{map[string]any{"id": loader + "-" + o.LoaderVersion, "primary": true}}}}
		}
	}
	for _, e := range entries {
		linkMR := format == "mr" && e.download != ""
		linkCF := format == "cf" && e.project != 0
		if linkMR || linkCF {
			if err := copyChecked(io.Discard, e); err != nil {
				return err
			}
			if linkMR {
				files = append(files, map[string]any{"path": e.Path, "hashes": map[string]string{"sha1": e.one, "sha512": e.five}, "downloads": []string{e.download}, "fileSize": e.Size})
			} else {
				if refs[e.project] {
					return fmt.Errorf("Несколько файлов одного проекта CurseForge: %d", e.project)
				}
				refs[e.project] = true
				files = append(files, map[string]any{"projectID": e.project, "fileID": e.file, "required": true})
			}
			continue
		}
		target := e.Path
		if single {
			target = strings.TrimPrefix(target, "mods/")
		}
		if format != "zip" {
			target = "overrides/" + target
		}
		w, err := z.Create(target)
		if err != nil {
			return err
		}
		if err = copyChecked(w, e); err != nil {
			return err
		}
	}
	if manifest != "" {
		data["files"] = files
		w, err := z.Create(manifest)
		if err != nil {
			return err
		}
		return json.NewEncoder(w).Encode(data)
	}
	return nil
}
func (a Artifact) OpenZIP() (*os.File, error) {
	if a.Error != "" || (a.Format != "zip" && a.Format != "cf") || a.digest == "" {
		return nil, fmt.Errorf("Выберите готовый ZIP")
	}
	return a.OpenVerified()
}
func (a Artifact) OpenVerified() (*os.File, error) {
	if a.Error != "" || a.digest == "" {
		return nil, fmt.Errorf("Сначала создайте файл выпуска")
	}
	f, err := os.Open(a.Path)
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil || n != a.Size || fmt.Sprintf("%x", h.Sum(nil)) != a.digest {
		f.Close()
		return nil, fmt.Errorf("Архив изменился. Повторите экспорт")
	}
	if _, err = f.Seek(0, 0); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
