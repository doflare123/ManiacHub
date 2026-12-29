package publish

import (
	"encoding/json"
	"fmt"
	"io"
	"maniachub/internal/library"
	"maniachub/internal/release"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type mock func(*http.Request) (*http.Response, error)

func (m mock) RoundTrip(r *http.Request) (*http.Response, error) { return m(r) }
func response(code int, data string) (*http.Response, error) {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(data))}, nil
}
func stub(t *testing.T, m mock) {
	original := client
	client = &http.Client{Transport: m}
	t.Cleanup(func() { client = original })
}
func TestOAuth(t *testing.T) {
	codes := make(chan string, 1)
	h := callback("expected", codes)
	for _, state := range []string{"wrong", "expected"} {
		req := httptest.NewRequest("GET", Callback+"?code=test&state="+state, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if state == "wrong" && (w.Code != 400 || len(codes) > 0) {
			t.Fatal("invalid state accepted")
		}
	}
	if len(codes) != 1 {
		t.Fatal("callback failed")
	}
	stub(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/_internal/oauth/token":
			if r.Method != "POST" || r.Header.Get("Authorization") != "secret" || r.FormValue("code") != "test" || r.FormValue("redirect_uri") != Callback || r.FormValue("grant_type") != "authorization_code" {
				t.Fatal("OAuth request")
			}
			return response(200, `{"access_token":"fake"}`)
		case "/v2/user":
			if r.Header.Get("Authorization") != "fake" {
				t.Fatal("wrong auth")
			}
			return response(200, `{"username":"Tester"}`)
		}
		t.Fatal("unexpected request")
		return nil, nil
	})
	token, err := exchange(t.Context(), "app", "secret", <-codes)
	if err != nil {
		t.Fatal(err)
	}
	if name, err := Username(t.Context(), token); err != nil || name != "Tester" {
		t.Fatal(name, err)
	}
}
func prepare(t *testing.T, kind string) (*library.Library, []release.Artifact) {
	t.Helper()
	l, err := library.Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	dir := t.TempDir()
	if err = os.Mkdir(filepath.Join(dir, "mods"), 0700); err != nil {
		t.Fatal(err)
	}
	jar := filepath.Join(dir, "mods", "mine.jar")
	if err = os.WriteFile(jar, []byte("dummy jar"), 0600); err != nil {
		t.Fatal(err)
	}
	formats := []string{"mr", "cf"}
	if kind == "mod" {
		dir = jar
		formats = []string{"jar"}
	}
	p, err := l.Save(library.Request{Path: dir, Kind: kind, Game: "1.20.1", Loader: "Forge"})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := release.Prepare(p)
	if err != nil {
		t.Fatal(err)
	}
	files, err := plan.Export(release.Options{Ticket: plan.Ticket, Paths: []string{"mods/mine.jar"}, Formats: formats, Rights: true, Version: "1.2", LoaderVersion: "47.4.17"}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return l, files
}
func submission(site string, a release.Artifact) Request {
	return Request{Platform: site, Target: "123", Path: a.Path, Channel: "beta", Title: "Demo 1.2", Changelog: "Изменения / Changes", Confirmed: true}
}
func TestPublishFormats(t *testing.T) {
	for _, kind := range []string{"mod", "pack"} {
		t.Run(kind, func(t *testing.T) {
			l, files := prepare(t, kind)
			posts := 0
			stub(t, func(r *http.Request) (*http.Response, error) {
				if r.Method == "GET" && r.URL.Path == "/v2/project/123" {
					project := "mod"
					if kind == "pack" {
						project = "modpack"
					}
					return response(200, fmt.Sprintf(`{"id":"abc","project_type":"%s"}`, project))
				}
				if r.Method != "POST" {
					t.Fatal("unexpected request")
				}
				posts++
				if err := r.ParseMultipartForm(1 << 20); err != nil {
					t.Fatal(err)
				}
				defer r.MultipartForm.RemoveAll()
				file, h, err := r.FormFile("file")
				if err != nil {
					t.Fatal(err)
				}
				defer file.Close()
				bytes, err := io.ReadAll(file)
				if err != nil || len(bytes) == 0 || kind == "mod" && string(bytes) != "dummy jar" {
					t.Fatal("wrong file")
				}
				mr := r.URL.Path == "/v2/version"
				field, ext := "metadata", ".zip"
				if mr {
					field, ext = "data", ".mrpack"
				}
				if kind == "mod" {
					ext = ".jar"
				}
				if !strings.HasSuffix(h.Filename, ext) {
					t.Fatal(h.Filename)
				}
				var meta map[string]any
				if json.Unmarshal([]byte(r.FormValue(field)), &meta) != nil || meta["changelog"] != "Изменения / Changes" {
					t.Fatal(meta)
				}
				if mr {
					if r.Header.Get("Authorization") != "fake" || meta["project_id"] != "abc" || meta["version_number"] != "1.2" || meta["version_type"] != "beta" || meta["loaders"].([]any)[0] != "forge" {
						t.Fatal(meta)
					}
					return response(200, `{"id":"okMR"}`)
				}
				if r.URL.Path != "/api/projects/123/upload-file" || r.Header.Get("X-Api-Token") != "fake" || meta["releaseType"] != "beta" || meta["gameVersionNames"].([]any)[0] != "1.20.1" {
					t.Fatal(meta)
				}
				return response(200, `{"id":321}`)
			})
			for i, site := range []string{"mr", "cf"} {
				a := files[min(i, len(files)-1)]
				r := submission(site, a)
				for range 2 {
					res, err := Send(t.Context(), l, a, r, "fake")
					if err != nil || res.ID == "" {
						t.Fatal(res, err)
					}
				}
			}
			if posts != 2 {
				t.Fatalf("expected 2 uploads, got %d", posts)
			}
		})
	}
}
func TestRetryAndTampering(t *testing.T) {
	l, files := prepare(t, "mod")
	a := files[0]
	r := submission("cf", a)
	attempts := 0
	stub(t, func(req *http.Request) (*http.Response, error) {
		attempts++
		switch attempts {
		case 1:
			return response(403, "redacted")
		case 2:
			return nil, io.ErrUnexpectedEOF
		default:
			return response(200, `{"id":321}`)
		}
	})
	r.Confirmed = false
	if _, err := Send(t.Context(), l, a, r, "fake"); err == nil {
		t.Fatal("missing confirmation")
	}
	r.Confirmed = true
	if res, err := Send(t.Context(), l, a, r, "fake"); err != nil || res.Unknown || res.ID != "" {
		t.Fatal(res, err)
	}
	if res, err := Send(t.Context(), l, a, r, "fake"); err != nil || !res.Unknown {
		t.Fatal(res, err)
	}
	if _, err := Send(t.Context(), l, a, r, "fake"); err == nil || attempts != 2 {
		t.Fatal("silent retry")
	}
	r.RetryUnknown = true
	if res, err := Send(t.Context(), l, a, r, "fake"); err != nil || res.ID != "321" {
		t.Fatal(res, err)
	}
	if err := os.WriteFile(a.Path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	r.Target = "888"
	if _, err := Send(t.Context(), l, a, r, "fake"); err == nil || attempts != 3 {
		t.Fatal("modified artifact sent")
	}
}
