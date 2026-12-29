package main

import (
	"context"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"maniachub/internal/publish"
	"maniachub/internal/vault"
	"strings"
	"sync"
)

type login struct {
	mu     sync.Mutex
	cancel context.CancelFunc
}

func (a *App) CancelLogin() {
	a.login.mu.Lock()
	defer a.login.mu.Unlock()
	if a.login.cancel != nil {
		a.login.cancel()
	}
}
func (a *App) LoginModrinth(id string) (string, error) {
	secret, err := vault.Read("ModrinthClientSecret")
	if err != nil {
		return "", err
	}
	a.login.mu.Lock()
	if a.login.cancel != nil {
		a.login.mu.Unlock()
		return "", fmt.Errorf("Вход уже выполняется")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.login.cancel = cancel
	a.login.mu.Unlock()
	defer func() { cancel(); a.login.mu.Lock(); a.login.cancel = nil; a.login.mu.Unlock() }()
	token, err := publish.OAuth(ctx, strings.TrimSpace(id), secret, func(address string) { runtime.BrowserOpenURL(ctx, address) })
	if err != nil {
		return "", err
	}
	name, err := publish.Username(ctx, token)
	if err != nil {
		return "", err
	}
	if err = vault.SaveOAuth(token); err != nil {
		return "", err
	}
	return name, nil
}
func modrinthToken(mode string) (string, error) {
	switch mode {
	case "pat":
		return vault.Read("Modrinth")
	case "oauth":
		return vault.Read("ModrinthOAuth")
	}
	return "", fmt.Errorf("Выберите способ входа в Modrinth")
}
func (a *App) CheckModrinth(mode string) (string, error) {
	token, err := modrinthToken(mode)
	if err != nil {
		return "", err
	}
	return publish.Username(a.ctx, token)
}
func (a *App) Publish(r publish.Request) (publish.Result, error) {
	a.out.mu.Lock()
	artifact, ok := a.out.artifacts[r.Path]
	a.out.mu.Unlock()
	if !ok {
		return publish.Result{}, fmt.Errorf("Сначала создайте файл выпуска")
	}
	var token string
	var err error
	switch r.Platform {
	case "mr":
		token, err = modrinthToken(r.Auth)
	case "cf":
		token, err = vault.Read("CurseForgeUpload")
	default:
		return publish.Result{}, fmt.Errorf("Неизвестная площадка")
	}
	if err != nil {
		return publish.Result{}, err
	}
	return publish.Send(a.ctx, a.lib, artifact, r, token)
}
