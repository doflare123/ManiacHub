package release

import (
	"archive/zip"
	"fmt"
	"io"
	"maniachub/internal/library"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func fixture(t *testing.T) (*Plan, string) {
	t.Helper()
	dir := t.TempDir()
	write := func(name, value string) string {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	write("mods/a.jar", "abc")
	write("mods/b.jar", "skip")
	own := write("external/author.jar", "mine")
	write("saves/one/level.dat", "one")
	write("saves/one/region/r.0.0.mca", "terrain")
	write("saves/two/level.dat", "two")
	write("saves/one/playerdata/player.dat", "private")
	write("config/secret.txt", "private")
	write("config/safe.toml", "ok")
	write("logs/test.txt", "private")
	write("options.txt", "private")
	l, err := library.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	p, err := l.Save(library.Request{Path: dir, Kind: "world", World: "one", Game: "1.20.1", Loader: "Forge", Manual: []string{own}})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Prepare(p)
	if err != nil {
		t.Fatal(err)
	}
	return plan, dir
}
func options(p *Plan) Options {
	o := Options{Ticket: p.Ticket, Formats: []string{"zip", "mr", "cf"}, Version: "1.0", LoaderVersion: "47.4.17", Rights: true}
	for _, e := range p.Entries {
		if e.Path != "mods/b.jar" {
			o.Paths = append(o.Paths, e.Path)
		}
	}
	return o
}
func unzip(t *testing.T, a Artifact) map[string]string {
	t.Helper()
	if a.Error != "" {
		t.Fatal(a.Error)
	}
	z, err := zip.OpenReader(a.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	files := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = string(b)
	}
	return files
}
func TestExports(t *testing.T) {
	p, _ := fixture(t)
	if len(p.Entries) != 6 {
		t.Fatal(p.Entries)
	}
	var jar Entry
	for _, e := range p.Entries {
		if e.Path == "mods/a.jar" {
			jar = e
		}
	}
	if jar.fingerprint != fingerprint([]byte(" a\tb\nc\r")) {
		t.Fatal("whitespace")
	}
	original := api
	defer func() { api = original }()
	api = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		var data string
		switch r.URL.Host + r.URL.Path {
		case "api.modrinth.com/v2/version_files":
			if !strings.Contains(string(b), jar.five) || r.Header.Get("x-api-key") != "" {
				t.Fatal("incorrect Modrinth request")
			}
			data = fmt.Sprintf(`{"%s":{"id":"version","project_id":"project","files":[{"url":"https://cdn.modrinth.com/a.jar","size":3,"hashes":{"sha512":"%s","sha1":"%s"}}]}}`, jar.five, jar.five, jar.one)
		case "api.curseforge.com/v1/fingerprints/432":
			if !strings.Contains(string(b), fmt.Sprint(jar.fingerprint)) || r.Header.Get("x-api-key") != "fake" {
				t.Fatal("incorrect CurseForge request")
			}
			data = fmt.Sprintf(`{"data":{"exactMatches":[{"file":{"id":12,"modId":34,"fileLength":3,"fileFingerprint":%d,"hashes":[{"algo":1,"value":"%s"}]}}]}}`, jar.fingerprint, jar.one)
		default:
			t.Fatal("unexpected endpoint")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})}
	for _, k := range []string{"mr", "cf"} {
		if err := p.Lookup(t.Context(), k, "fake"); err != nil {
			t.Fatal(err)
		}
	}
	result, err := p.Export(options(p), t.TempDir())
	if err != nil || len(result) != 3 {
		t.Fatal(err)
	}
	for _, a := range result {
		f := unzip(t, a)
		prefix := "overrides/"
		switch a.Format {
		case "mr":
			if !strings.Contains(f["modrinth.index.json"], jar.five) || !strings.Contains(f["modrinth.index.json"], `"forge":"47.4.17"`) {
				t.Fatal(f)
			}
		case "cf":
			if !strings.Contains(f["manifest.json"], `"fileID":12`) || !strings.Contains(f["manifest.json"], `"projectID":34`) {
				t.Fatal(f)
			}
		case "zip":
			prefix = ""
			if f["mods/a.jar"] != "abc" {
				t.Fatal(f)
			}
		}
		if len(f) != 5 || f[prefix+"mods/author.jar"] != "mine" || f[prefix+"saves/one/level.dat"] != "one" || f[prefix+"saves/one/region/r.0.0.mca"] != "terrain" || f[prefix+"config/safe.toml"] != "ok" {
			t.Fatal(f)
		}
	}
}
func TestStaleOrUnsafe(t *testing.T) {
	p, dir := fixture(t)
	o := options(p)
	out := t.TempDir()
	o.Rights = false
	if _, err := p.Export(o, out); err == nil {
		t.Fatal("no permission")
	}
	o = options(p)
	o.Paths = append(o.Paths, "../unlisted")
	if _, err := p.Export(o, out); err == nil {
		t.Fatal("unlisted")
	}
	o = options(p)
	o.Paths = o.Paths[:len(o.Paths)-1]
	if _, err := p.Export(o, out); err == nil {
		t.Fatal("partial world")
	}
	if err := os.WriteFile(filepath.Join(dir, "mods", "a.jar"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	artifacts, err := p.Export(options(p), out)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range artifacts {
		if a.Error == "" || a.Path != "" {
			t.Fatal("stale artifact")
		}
	}
}
func TestSingle(t *testing.T) {
	p, dir := fixture(t)
	p.profile.Kind = "mod"
	p.profile.Mods = map[string]string{"author.jar": p.profile.Mods["author.jar"]}
	p.profile.Path = filepath.Join(dir, "external", "author.jar")
	plan, err := Prepare(p.profile)
	if err != nil {
		t.Fatal(err)
	}
	o := options(plan)
	o.Formats = []string{"jar", "zip"}
	result, err := plan.Export(o, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(result[0].Path)
	if err != nil || string(b) != "mine" || unzip(t, result[1])["author.jar"] != "mine" {
		t.Fatal("single mod export", err)
	}
}
