package library

import (
	"fmt"
	"time"
)

// Reserve before the outgoing request, including across simultaneous app instances.
func (l *Library) ReservePublication(key string, retryUnknown bool) (string, error) {
	_, err := l.db.Exec("CREATE TABLE IF NOT EXISTS publications (target TEXT PRIMARY KEY, status TEXT NOT NULL, remote_id TEXT NOT NULL, updated INTEGER NOT NULL)")
	if err != nil {
		return "", err
	}
	result, err := l.db.Exec("INSERT OR IGNORE INTO publications VALUES(?, 'pending','',?)", key, time.Now().Unix())
	if err != nil {
		return "", err
	}
	if n, err := result.RowsAffected(); err != nil || n == 1 {
		return "", err
	}
	var status, remote string
	var updated int64
	if err = l.db.QueryRow("SELECT status,remote_id,updated FROM publications WHERE target=?", key).Scan(&status, &remote, &updated); err != nil {
		return "", err
	}
	if status == "sent" {
		return remote, nil
	}
	if status == "pending" && time.Now().Unix()-updated < 46*60 {
		return "", fmt.Errorf("Отправка уже начата. Проверьте проект перед повтором")
	}
	if !retryUnknown {
		return "", fmt.Errorf("Неизвестен результат предыдущей отправки. Проверьте проект на сайте и подтвердите повтор")
	}
	res, err := l.db.Exec("UPDATE publications SET status='pending',updated=? WHERE target=? AND status=? AND updated=?", time.Now().Unix(), key, status, updated)
	if err != nil {
		return "", err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return "", fmt.Errorf("Состояние отправки изменилось")
	}
	return "", nil
}
func (l *Library) FinishPublication(key, remote string, unknown bool) error {
	if remote == "" && !unknown {
		_, err := l.db.Exec("DELETE FROM publications WHERE target=? AND status='pending'", key)
		return err
	}
	state := "sent"
	if unknown {
		state = "unknown"
	}
	_, err := l.db.Exec("UPDATE publications SET status=?,remote_id=?,updated=? WHERE target=? AND status='pending'", state, remote, time.Now().Unix(), key)
	return err
}
