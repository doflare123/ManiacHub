package publish

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maniachub/internal/library"
	"maniachub/internal/release"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

type Request struct {
	Platform, Target, Path, Title, Channel, Changelog, Auth string
	Confirmed, RetryUnknown                                 bool
}
type Result struct {
	ID, Message string
	Unknown     bool
}

var numeric = regexp.MustCompile("^[1-9][0-9]{0,15}$")

func (r Request) validate(a release.Artifact) error {
	if !r.Confirmed {
		return fmt.Errorf("Подтвердите публикацию после проверки состава и площадок")
	}
	if r.Platform != "mr" && r.Platform != "cf" || a.Path != r.Path || a.Format != "jar" && a.Format != r.Platform {
		return fmt.Errorf("Неверный файл для выбранной площадки")
	}
	if r.Platform == "mr" && !identifier.MatchString(r.Target) || r.Platform == "cf" && !numeric.MatchString(r.Target) {
		return fmt.Errorf("Проверьте ID проекта")
	}
	if r.Channel != "release" && r.Channel != "beta" && r.Channel != "alpha" {
		return fmt.Errorf("Выберите канал выпуска")
	}
	if strings.TrimSpace(r.Title) == "" || utf8.RuneCountInString(r.Title) > 64 || strings.TrimSpace(r.Changelog) == "" {
		return fmt.Errorf("Нужны название до 64 символов и текст изменений")
	}
	return nil
}
func resolve(ctx context.Context, target string, a release.Artifact, token string) (string, error) {
	var project struct {
		ID   string
		Kind string `json:"project_type"`
	}
	if err := readJSON(ctx, "GET", mrBase+"/project/"+target, token, nil, &project); err != nil {
		return "", err
	}
	want := "modpack"
	if a.Format == "jar" {
		want = "mod"
	}
	if project.Kind != want || !identifier.MatchString(project.ID) {
		return "", fmt.Errorf("Не совпадает тип проекта Modrinth. Нужен %s", want)
	}
	return project.ID, nil
}
func metadata(a release.Artifact, r Request) (string, string, map[string]any) {
	if r.Platform == "mr" {
		return mrBase + "/version", "data", map[string]any{
			"project_id": r.Target, "name": r.Title, "version_number": a.Version, "changelog": r.Changelog,
			"game_versions": []string{a.Game}, "loaders": []string{strings.ToLower(a.Loader)}, "version_type": r.Channel,
			"dependencies": []any{}, "featured": false, "status": "listed", "file_parts": []string{"file"}, "primary_file": "file"}
	}
	loader := map[string]string{"forge": "Forge", "fabric": "Fabric", "quilt": "Quilt", "neoforge": "NeoForge"}[strings.ToLower(a.Loader)]
	if loader == "" {
		loader = a.Loader
	}
	return cfBase + "/projects/" + r.Target + "/upload-file", "metadata", map[string]any{
		"displayName": r.Title, "changelog": r.Changelog, "changelogType": "markdown", "releaseType": r.Channel,
		"gameVersionNames": []string{a.Game, loader}, "isMarkedForManualRelease": false}
}

// Build only the multipart framing in memory, stream the large file from disk.
func uploadRequest(ctx context.Context, a release.Artifact, r Request, token string, file *os.File) (*http.Request, error) {
	endpoint, field, meta := metadata(a, r)
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	data, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}
	if err = writer.WriteField(field, string(data)); err != nil {
		return nil, err
	}
	if _, err = writer.CreateFormFile("file", filepath.Base(a.Path)); err != nil {
		return nil, err
	}
	split := buf.Len()
	if err = writer.Close(); err != nil {
		return nil, err
	}
	payload := buf.Bytes()
	stream := io.MultiReader(bytes.NewReader(payload[:split]), io.LimitReader(file, a.Size), bytes.NewReader(payload[split:]))
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, stream)
	if err != nil {
		return nil, err
	}
	req.ContentLength = int64(len(payload)) + a.Size
	req.Header.Set("Content-Type", writer.FormDataContentType())
	headers(req, token)
	return req, nil
}

func Send(ctx context.Context, lib *library.Library, a release.Artifact, r Request, token string) (Result, error) {
	if err := r.validate(a); err != nil {
		return Result{}, err
	}
	if token == "" {
		return Result{}, fmt.Errorf("Требуется авторизация")
	}
	f, err := a.OpenVerified()
	if err != nil {
		return Result{}, err
	}
	defer f.Close()
	if r.Platform == "mr" {
		r.Target, err = resolve(ctx, r.Target, a, token)
		if err != nil {
			return Result{}, err
		}
	}
	body, err := uploadRequest(ctx, a, r, token, f)
	if err != nil {
		return Result{}, err
	}
	keyBytes, _ := json.Marshal([]string{r.Platform, r.Target, a.Version, a.Game, strings.ToLower(a.Loader)})
	key := string(keyBytes)
	previous, err := lib.ReservePublication(key, r.RetryUnknown)
	if err != nil {
		return Result{}, err
	}
	if previous != "" {
		return Result{ID: previous, Message: "Уже отправлено ранее"}, nil
	}
	result := deliver(body, r.Platform)
	if err = lib.FinishPublication(key, result.ID, result.Unknown); err != nil {
		result.Message += ". Ошибка сохранения результата. Проверьте проект на сайте"
	}
	return result, nil
}
func deliver(req *http.Request, platform string) Result {
	unknown := Result{Unknown: true, Message: "Ответ не подтверждён. Перед повтором проверьте список файлов проекта"}
	res, err := client.Do(req)
	if err != nil {
		return unknown
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 && res.StatusCode < 500 && res.StatusCode != 408 {
		hint := "Проверьте метаданные и файл"
		switch res.StatusCode {
		case 401, 403:
			hint = "Проверьте права на проект и токен"
		case 404:
			hint = "Проверьте ID проекта"
		case 413:
			hint = "Файл слишком большой"
		case 429:
			hint = "Превышен лимит запросов, повторите позже"
		}
		return Result{Message: fmt.Sprintf("HTTP %d. %s", res.StatusCode, hint)}
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return unknown
	}
	var out struct{ ID json.RawMessage }
	if json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&out) != nil {
		return unknown
	}
	if platform == "cf" {
		if !numeric.Match(out.ID) {
			return unknown
		}
		return Result{ID: string(out.ID), Message: "Файл принят CurseForge. Возможна модерация"}
	}
	var id string
	if json.Unmarshal(out.ID, &id) != nil || !identifier.MatchString(id) {
		return unknown
	}
	return Result{ID: id, Message: "Версия создана на Modrinth"}
}
