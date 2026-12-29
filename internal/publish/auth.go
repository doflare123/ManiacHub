package publish

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const Callback = "http://127.0.0.1:49173/modrinth/callback"
const mrBase = "https://api.modrinth.com/v2"
const cfBase = "https://minecraft.curseforge.com/api"

var client = &http.Client{Timeout: 45 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
var identifier = regexp.MustCompile("^[a-zA-Z0-9_-]{1,128}$")

func headers(r *http.Request, token string) {
	r.Header.Set("User-Agent", "ManiacHub/0.4 (Windows desktop release manager)")
	if r.URL.Host == "api.modrinth.com" {
		r.Header.Set("Authorization", token)
	} else {
		r.Header.Set("X-Api-Token", token)
	}
}
func readJSON(ctx context.Context, method, endpoint, token string, form url.Values, dst any) error {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	r, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return fmt.Errorf("Ошибка адреса API")
	}
	headers(r, token)
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, err := client.Do(r)
	if err != nil {
		return fmt.Errorf("Нет ответа API, проверьте соединение")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("API вернул HTTP %d. Проверьте проект, токен и права", res.StatusCode)
	}
	if json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(dst) != nil {
		return fmt.Errorf("Ошибка ответа API")
	}
	return nil
}
func Username(ctx context.Context, token string) (string, error) {
	var user struct{ Username string }
	if err := readJSON(ctx, "GET", mrBase+"/user", token, nil, &user); err != nil {
		return "", err
	}
	if user.Username == "" {
		return "", fmt.Errorf("Modrinth не вернул имя пользователя")
	}
	return user.Username, nil
}
func exchange(ctx context.Context, id, secret, code string) (string, error) {
	form := url.Values{"client_id": {id}, "code": {code}, "redirect_uri": {Callback}, "grant_type": {"authorization_code"}}
	var result struct {
		Token string `json:"access_token"`
	}
	if err := readJSON(ctx, "POST", "https://api.modrinth.com/_internal/oauth/token", secret, form, &result); err != nil {
		return "", err
	}
	if result.Token == "" {
		return "", fmt.Errorf("Modrinth не выдал токен")
	}
	return result.Token, nil
}
func callback(state string, codes chan<- string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /modrinth/callback", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		q := r.URL.Query()
		if r.Host != "127.0.0.1:49173" || q.Get("state") != state || r.Method != "GET" {
			http.Error(w, "Недействительный запрос", 400)
			return
		}
		code := q.Get("code")
		if q.Get("error") != "" {
			code = ""
		}
		select {
		case codes <- code:
			fmt.Fprint(w, "Вернитесь в ManiacHub, чтобы проверить результат входа. Это окно можно закрыть.")
		default:
			http.Error(w, "Ответ уже принят", 409)
		}
	})
	return mux
}
func OAuth(ctx context.Context, id, secret string, open func(string)) (string, error) {
	if !identifier.MatchString(id) {
		return "", fmt.Errorf("Укажите Client ID приложения Modrinth")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:49173")
	if err != nil {
		return "", fmt.Errorf("Порт 49173 занят. Завершите предыдущий вход и повторите")
	}
	state := rand.Text()
	codes := make(chan string, 1)
	server := &http.Server{Handler: callback(state, codes), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, MaxHeaderBytes: 16384}
	defer server.Close()
	go server.Serve(ln)
	q := url.Values{"client_id": {id}, "response_type": {"code"}, "state": {state}, "scope": {"USER_READ PROJECT_READ VERSION_CREATE"}, "redirect_uri": {Callback}}
	open("https://modrinth.com/auth/authorize?" + q.Encode())
	select {
	case <-ctx.Done():
		return "", fmt.Errorf("Вход отменён")
	case <-time.After(3 * time.Minute):
		return "", fmt.Errorf("Время ожидания входа истекло")
	case code := <-codes:
		if code == "" {
			return "", fmt.Errorf("Доступ не предоставлен")
		}
		return exchange(ctx, id, secret, code)
	}
}
