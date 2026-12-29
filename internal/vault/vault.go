package vault

import (
	"encoding/binary"
	"fmt"
	"github.com/danieljoos/wincred"
	"strings"
	"unicode/utf16"
)

func Read(service string) (string, error) {
	target := "ManiacHub/" + service
	cred, err := wincred.GetGenericCredential(target)
	if err == nil && len(cred.CredentialBlob) > 0 {
		b := cred.CredentialBlob
		if len(b)%2 == 0 && b[1] == 0 {
			words := make([]uint16, len(b)/2)
			for i := range words {
				words[i] = binary.LittleEndian.Uint16(b[i*2:])
			}
			return strings.TrimSpace(strings.TrimRight(string(utf16.Decode(words)), "\x00")), nil
		}
		return strings.TrimSpace(string(b)), nil
	}
	return "", fmt.Errorf("Добавьте общие учётные данные %s в Windows", target)
}

func SaveOAuth(token string) error {
	c := wincred.NewGenericCredential("ManiacHub/ModrinthOAuth")
	c.UserName = "ManiacHub"
	c.CredentialBlob = []byte(token)
	if err := c.Write(); err != nil {
		return fmt.Errorf("Не удалось сохранить OAuth-токен в Windows")
	}
	return nil
}
