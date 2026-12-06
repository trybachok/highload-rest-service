package models

import (
	"errors"
	"strings"
)

var ErrInvalidUser = errors.New("user name and email are required")

// User is the user resource exposed by the REST API.
type User struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// Validate checks user data without modifying it or accessing external state.
func (u User) Validate() error {
	if strings.TrimSpace(u.Name) == "" || strings.TrimSpace(u.Email) == "" {
		return ErrInvalidUser
	}

	return nil
}
