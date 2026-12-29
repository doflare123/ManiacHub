package cloud

import (
	"bytes"
	"fmt"
	"io"
	"maniachub/internal/library"
	"maniachub/internal/release"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestDrives(t *testing.T) {
	file := filepath.Join(t.TempDir(), "mine.jar")
	if err := os.WriteFile(file, []byte("dummy"), 0600); err != nil {
		t.Fatal(err)
	}
	lib, err := library.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	p, err := lib.Save(library.Request{Path: file, Game: "1.20.1", Kind: "mod", Loader: "Forge"})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := release.Prepare(p)
	if err != nil {
		t.Fatal(err)
	}
	a, err := plan.Export(release.Options{Ticket: plan.Ticket, Paths: []string{"mods/mine.jar"}, Rights: true, Formats: []string{"zip"}, Version: "1"}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(a[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	original := client
	defer func() { client = original }()
	puts := 0
	hostile := false
	client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		res := &http.Response{StatusCode: 200, Header: make(http.Header)}
		data := ""
		switch r.Method {
		case "POST":
			if r.URL.Host != "www.googleapis.com" || r.Header.Get("Authorization") != "Bearer fake" {
				t.Fatal("Google setup")
			}
			res.Header.Set("Location", "https://www.googleapis.com/session")
			if hostile {
				res.Header.Set("Location", "https://example.org/blocked")
			}
		case "GET":
			if r.URL.Host != "cloud-api.yandex.net" || r.Header.Get("Authorization") != "OAuth fake" || r.URL.Query().Get("overwrite") != "false" || !strings.HasPrefix(r.URL.Query().Get("path"), "/Мир/") {
				t.Fatal("Yandex setup")
			}
			data = `{"href":"https://uploader.disk.yandex.net/upload","method":"PUT"}`
		case "PUT":
			puts++
			got, err := io.ReadAll(r.Body)
			if err != nil || !bytes.Equal(got, want) || r.Header.Get("Authorization") != "" {
				t.Fatal("bad upload")
			}
			if r.URL.Host == "www.googleapis.com" {
				data = fmt.Sprintf(`{"size":"%d","id":"abc"}`, len(want))
			} else {
				res.StatusCode = 201
			}
		default:
			t.Fatal("unexpected method")
		}
		res.Body = io.NopCloser(strings.NewReader(data))
		return res, nil
	})}
	for _, disk := range []string{"Google", "Yandex"} {
		if _, err = Upload(t.Context(), a[0], disk, "Мир", "fake"); err != nil {
			t.Fatal(err)
		}
	}
	hostile = true
	if _, err = Upload(t.Context(), a[0], "Google", "", "fake"); err == nil {
		t.Fatal("unexpected host accepted")
	}
	if err = os.WriteFile(a[0].Path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = Upload(t.Context(), a[0], "Yandex", "Мир", "fake"); err == nil || puts != 2 {
		t.Fatal("modified file uploaded")
	}
}
