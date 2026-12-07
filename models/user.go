package models

import (
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	minimumUserNameLength = 2
	maximumUserNameLength = 100
	minimumEmailLength    = 5
	maximumEmailLength    = 100
)

var ErrInvalidUser = errors.New("имя должно содержать от 2 до 100 символов и хотя бы один непробельный символ")
var ErrInvalidEmail = errors.New("адрес электронной почты должен содержать от 5 до 100 символов и иметь корректный формат")
var ErrUserNotFound = errors.New("пользователь не найден")

var userEmailPattern = regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@([a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]{2,63}$`)

// User содержит данные пользователя, передаваемые через REST API
type User struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// Validate проверяет обязательные поля пользователя
func (u User) Validate() error {
	nameLength := utf8.RuneCountInString(u.Name)
	if nameLength < minimumUserNameLength || nameLength > maximumUserNameLength || strings.TrimSpace(u.Name) == "" {
		return ErrInvalidUser
	}
	emailLength := utf8.RuneCountInString(u.Email)
	if emailLength < minimumEmailLength || emailLength > maximumEmailLength {
		return ErrInvalidEmail
	}
	if !userEmailPattern.MatchString(u.Email) {
		return ErrInvalidEmail
	}
	parsedEmail, err := mail.ParseAddress(u.Email)
	if err != nil || parsedEmail.Address != u.Email || parsedEmail.Name != "" {
		return ErrInvalidEmail
	}

	return nil
}
