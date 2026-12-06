package models

import (
	"errors"
	"strings"
)

var ErrInvalidUser = errors.New("имя и адрес электронной почты пользователя обязательны")
var ErrUserNotFound = errors.New("пользователь не найден")

// User содержит данные пользователя, передаваемые через REST API
type User struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// Validate проверяет обязательные поля пользователя
func (u User) Validate() error {
	if strings.TrimSpace(u.Name) == "" || strings.TrimSpace(u.Email) == "" {
		return ErrInvalidUser
	}

	return nil
}
