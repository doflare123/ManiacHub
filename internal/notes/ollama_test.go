package notes

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestTranslate(t *testing.T) {
	original := client
	defer func() { client = original }()
	calls := 0
	client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "127.0.0.1:11434" {
			t.Fatal(r.URL)
		}
		data := `{"models":[{"name":"test","size":123456789},{"name":"remote","size":123456789,"remote_host":"remote"}]}`
		if r.URL.Path == "/api/generate" {
			calls++
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), "Карта") {
				t.Fatal(string(body))
			}
			data = `{"done":true,"response":"Map"}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})}
	if _, err := Translate(t.Context(), "remote", "Карта"); err == nil {
		t.Fatal("remote allowed")
	}
	if text, err := Translate(t.Context(), "test", "Карта"); err != nil || text != "Map" || calls != 1 {
		t.Fatal(text, err, calls)
	}
}
