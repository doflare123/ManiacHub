package cloud

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"maniachub/internal/release"
)

var client = &http.Client{Timeout: 60 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func send(req *http.Request) (*http.Response, error) {
	r, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Соединение прервано. Проверьте содержимое диска перед повтором")
	}
	if r.StatusCode < 200 || r.StatusCode >= 300 {
		r.Body.Close()
		return nil, fmt.Errorf("Диск вернул HTTP %d. Проверьте токен, папку и доступное место", r.StatusCode)
	}
	return r, nil
}
func google(ctx context.Context, token, name, folder string, size int64) (string, error) {
	meta := map[string]any{"name": name}
	if folder != "" {
		meta["parents"] = []string{folder}
	}
	b, _ := json.Marshal(meta)
	req, err := http.NewRequestWithContext(ctx, "POST", "https://www.googleapis.com/upload/drive/v3/files?uploadType=resumable&fields=id,size", bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	req.Header.Set("X-Upload-Content-Type", "application/zip")
	req.Header.Set("X-Upload-Content-Length", fmt.Sprint(size))
	res, err := send(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	return res.Header.Get("Location"), nil
}
func yandex(ctx context.Context, token, name, folder string) (string, error) {
	remote := "/" + name
	if folder = strings.Trim(folder, "/"); folder != "" {
		remote = "/" + folder + remote
	}
	q := url.Values{"path": {remote}, "overwrite": {"false"}}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://cloud-api.yandex.net/v1/disk/resources/upload?"+q.Encode(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "OAuth "+token)
	res, err := send(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var link struct {
		Href   string
		Method string
	}
	if json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&link) != nil || link.Method != "PUT" {
		return "", fmt.Errorf("Яндекс не вернул адрес загрузки")
	}
	return link.Href, nil
}
func Upload(ctx context.Context, a release.Artifact, disk, folder, token string) (string, error) {
	f, err := a.OpenZIP()
	if err != nil {
		return "", err
	}
	defer f.Close()
	name := filepath.Base(a.Path)
	var link string
	folder = strings.TrimSpace(folder)
	switch disk {
	case "Google":
		link, err = google(ctx, token, name, folder, a.Size)
	case "Yandex":
		link, err = yandex(ctx, token, name, folder)
	default:
		return "", fmt.Errorf("Неизвестный диск")
	}
	if err != nil {
		return "", err
	}
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return "", fmt.Errorf("Недопустимый адрес загрузки")
	}
	host := u.Hostname()
	allowed := disk == "Google" && (host == "www.googleapis.com" || host == "content.googleapis.com") || disk == "Yandex" && (strings.HasSuffix(host, ".yandex.net") || strings.HasSuffix(host, ".yandex.ru"))
	if !allowed {
		return "", fmt.Errorf("Неизвестный сервер загрузки")
	}
	req, err := http.NewRequestWithContext(ctx, "PUT", link, f)
	if err != nil {
		return "", fmt.Errorf("Неверный адрес загрузки")
	}
	req.ContentLength = a.Size
	req.Header.Set("Content-Type", "application/zip")
	res, err := send(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if disk == "Google" {
		var obj struct{ ID, Size string }
		if json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&obj) != nil || obj.ID == "" || obj.Size != fmt.Sprint(a.Size) {
			return "", fmt.Errorf("Не удалось подтвердить размер файла. Проверьте Google Drive")
		}
		return "https://drive.google.com/open?id=" + url.QueryEscape(obj.ID), nil
	}
	if res.StatusCode != 201 {
		return "", fmt.Errorf("Запрос принят, проверьте файл на Яндекс Диске")
	}
	return "Загружено · /" + strings.TrimPrefix(strings.Trim(folder, "/")+"/"+name, "/"), nil
}
