package release

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var api = &http.Client{Timeout: 40 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func post(ctx context.Context, endpoint, key string, body, output any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "ManiacHub/0.3 (Windows desktop modpack manager)")
	if key != "" {
		req.Header.Set("x-api-key", key)
	}
	res, err := api.Do(req)
	if err != nil {
		return fmt.Errorf("Ошибка сети. Проверьте подключение")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("API вернул HTTP %d", res.StatusCode)
	}
	if json.NewDecoder(io.LimitReader(res.Body, 64<<20)).Decode(output) != nil {
		return fmt.Errorf("Не удалось прочитать ответ API")
	}
	return nil
}

type mrVersion struct {
	Project string `json:"project_id"`
	ID      string
	Files   []struct {
		Hashes map[string]string
		URL    string
		Size   int64
	}
}

func modrinth(ctx context.Context, entries []*Entry) error {
	hashes := []string{}
	for _, e := range entries {
		hashes = append(hashes, e.five)
	}
	var versions map[string]mrVersion
	if err := post(ctx, "https://api.modrinth.com/v2/version_files", "", map[string]any{"algorithm": "sha512", "hashes": hashes}, &versions); err != nil {
		return err
	}
	for _, e := range entries {
		v := versions[e.five]
		for _, f := range v.Files {
			u, err := url.Parse(f.URL)
			if err == nil && u.Scheme == "https" && u.Host == "cdn.modrinth.com" && u.User == nil && f.Size == e.Size && f.Hashes["sha512"] == e.five && f.Hashes["sha1"] == e.one && v.Project != "" && v.ID != "" {
				e.Modrinth = v.Project + " / " + v.ID
				e.download = f.URL
				break
			}
		}
	}
	return nil
}
func curse(ctx context.Context, entries []*Entry, key string) error {
	ids := []uint32{}
	for _, e := range entries {
		ids = append(ids, e.fingerprint)
	}
	var result struct {
		Data struct {
			ExactMatches []struct {
				File struct {
					ID, ModId       int
					FileFingerprint uint32
					FileLength      int64
					Hashes          []struct {
						Algo  int
						Value string
					}
				}
			}
		}
	}
	if err := post(ctx, "https://api.curseforge.com/v1/fingerprints/432", key, map[string]any{"fingerprints": ids}, &result); err != nil {
		return err
	}
	for _, match := range result.Data.ExactMatches {
		f := match.File
		for _, e := range entries {
			if f.FileFingerprint != e.fingerprint || f.FileLength != e.Size || f.ID <= 0 || f.ModId <= 0 {
				continue
			}
			for _, h := range f.Hashes {
				if h.Algo == 1 && strings.EqualFold(h.Value, e.one) {
					e.project = f.ModId
					e.file = f.ID
					e.CurseForge = fmt.Sprintf("%d / %d", f.ModId, f.ID)
				}
			}
		}
	}
	return nil
}

func (p *Plan) Lookup(ctx context.Context, service, key string) error {
	var status *string
	switch service {
	case "mr":
		status = &p.MR
	case "cf":
		status = &p.CF
		if key == "" {
			return fmt.Errorf("Нужен ключ CurseForge")
		}
	default:
		return fmt.Errorf("Неизвестный каталог")
	}
	// Commit only after all batches succeed, leaving the last good result on errors.
	entries := append([]Entry(nil), p.Entries...)
	var files []*Entry
	for i := range entries {
		e := &entries[i]
		if service == "mr" {
			e.download = ""
			e.Modrinth = ""
		} else {
			e.CurseForge = ""
			e.project = 0
			e.file = 0
		}
		if e.one != "" {
			files = append(files, e)
		}
	}
	for start := 0; start < len(files); start += 50 {
		batch := files[start:min(start+50, len(files))]
		var err error
		if service == "mr" {
			err = modrinth(ctx, batch)
		} else {
			err = curse(ctx, batch, key)
		}
		if err != nil {
			*status = err.Error()
			return err
		}
	}
	p.Entries = entries
	count := 0
	for _, e := range files {
		if service == "mr" && e.download != "" || service == "cf" && e.file != 0 {
			count++
		}
	}
	*status = fmt.Sprintf("Найдено %d из %d", count, len(files))
	return nil
}
