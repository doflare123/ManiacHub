package main

import (
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"io"
	"maniachub/internal/cloud"
	"maniachub/internal/library"
	"maniachub/internal/release"
	"maniachub/internal/vault"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

type exports struct {
	mu        sync.Mutex
	dir       string
	plan      *release.Plan
	artifacts map[string]release.Artifact
}

func (a *App) Inspect(id string) (release.Plan, error) {
	a.out.mu.Lock()
	defer a.out.mu.Unlock()
	all, err := a.lib.List()
	if err != nil {
		return release.Plan{}, err
	}
	for _, p := range all {
		if p.ID == id {
			plan, err := release.Prepare(p)
			if err != nil {
				return release.Plan{}, err
			}
			a.out.plan = plan
			return *plan, nil
		}
	}
	return release.Plan{}, fmt.Errorf("Проект не найден")
}
func (a *App) Recognize(ticket, service string) (release.Plan, error) {
	a.out.mu.Lock()
	defer a.out.mu.Unlock()
	p := a.out.plan
	if p == nil || ticket != p.Ticket {
		return release.Plan{}, fmt.Errorf("Обновите список файлов")
	}
	key := ""
	if service == "cf" {
		var err error
		key, err = vault.Read("CurseForge")
		if err != nil {
			return release.Plan{}, err
		}
	}
	if err := p.Lookup(a.ctx, service, key); err != nil {
		return release.Plan{}, err
	}
	return *p, nil
}
func (a *App) Export(o release.Options) ([]release.Artifact, error) {
	a.out.mu.Lock()
	defer a.out.mu.Unlock()
	if a.out.plan == nil {
		return nil, fmt.Errorf("Обновите список файлов")
	}
	result, err := a.out.plan.Export(o, a.out.dir)
	if err != nil {
		return nil, err
	}
	if a.out.artifacts == nil {
		a.out.artifacts = map[string]release.Artifact{}
	}
	for _, artifact := range result {
		if artifact.Error == "" {
			a.out.artifacts[artifact.Path] = artifact
		}
	}
	return result, nil
}
func (a *App) Upload(path, disk, folder string) (string, error) {
	a.out.mu.Lock()
	artifact, ok := a.out.artifacts[path]
	a.out.mu.Unlock()
	if !ok {
		return "", fmt.Errorf("Сначала создайте архив")
	}
	if disk != "Google" && disk != "Yandex" {
		return "", fmt.Errorf("Неизвестный диск")
	}
	token, err := vault.Read(disk)
	if err != nil {
		return "", err
	}
	return cloud.Upload(a.ctx, artifact, disk, folder, token)
}
func (a *App) Credentials() map[string]bool {
	m := map[string]bool{}
	for _, name := range []string{"Google", "Yandex", "CurseForge", "Modrinth", "ModrinthOAuth", "ModrinthClientSecret", "CurseForgeUpload"} {
		s, err := vault.Read(name)
		m[name] = err == nil && strings.TrimSpace(s) != ""
	}
	return m
}
func (a *App) OpenExports() error {
	if err := os.MkdirAll(a.out.dir, 0700); err != nil {
		return err
	}
	return exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), a.out.dir).Start()
}
func (a *App) OpenCredentials() error {
	return exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "control.exe"), "/name", "Microsoft.CredentialManager").Start()
}

// CopyZIP only writes to a directory selected in the native dialog.
func (a *App) CopyZIP(path string) (string, error) {
	a.out.mu.Lock()
	artifact, ok := a.out.artifacts[path]
	a.out.mu.Unlock()
	if !ok {
		return "", fmt.Errorf("Сначала создайте архив")
	}
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Выберите папку синхронизации Google Drive или Яндекс Диска"})
	if err != nil || dir == "" {
		return "", err
	}
	projects, err := a.lib.List()
	if err != nil {
		return "", err
	}
	return copyZIP(artifact, dir, projects)
}
func copyZIP(artifact release.Artifact, dir string, projects []library.Profile) (string, error) {
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	for _, p := range projects {
		if p.Kind == "mod" {
			continue
		}
		rel, err := filepath.Rel(p.Path, dir)
		if err == nil && filepath.IsLocal(rel) {
			return "", fmt.Errorf("Выберите папку вне игровых профилей")
		}
	}
	src, err := artifact.OpenZIP()
	if err != nil {
		return "", err
	}
	defer src.Close()
	dest := filepath.Join(dir, filepath.Base(artifact.Path))
	dst, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(dst, src)
	if closeErr := dst.Close(); err == nil {
		err = closeErr
	}
	if err != nil || n != artifact.Size {
		os.Remove(dest)
		return "", fmt.Errorf("Не удалось скопировать ZIP")
	}
	return dest, nil
}
