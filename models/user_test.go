package models_test

import (
	"strings"
	"testing"

	"highload-rest-service/models"
)

// TestUserValidateEnforcesNameLength проверяет минимальную и максимальную длину имени.
func TestUserValidateEnforcesNameLength(t *testing.T) {
	testCases := []struct {
		name      string
		userName  string
		wantError bool
	}{
		{name: "минимальная длина", userName: "Аа"},
		{name: "максимальная длина", userName: strings.Repeat("а", 100)},
		{name: "короче минимальной длины", userName: "А", wantError: true},
		{name: "длиннее максимальной длины", userName: strings.Repeat("а", 101), wantError: true},
		{name: "два пробела", userName: "  ", wantError: true},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Logf("Проверяется имя длиной %d символов; ожидается ошибка: %t", len([]rune(testCase.userName)), testCase.wantError)
			user := models.User{Name: testCase.userName, Email: "anna@example.com"}
			err := user.Validate()
			if (err != nil) != testCase.wantError {
				t.Fatalf("ошибка проверки имени = %v, ожидалась ошибка: %t", err, testCase.wantError)
			}
			if err != nil {
				t.Logf("Имя отклонено ожидаемой ошибкой: %v", err)
			} else {
				t.Log("Имя принято")
			}
		})
	}
}

// TestUserValidateEnforcesEmailLength проверяет длину email и соответствие заданному формату.
func TestUserValidateEnforcesEmailLength(t *testing.T) {
	testCases := []struct {
		name      string
		email     string
		wantError bool
	}{
		{name: "минимальная длина по схеме", email: "a@b.cc"},
		{name: "максимальная длина", email: strings.Repeat("a", 88) + "@example.com"},
		{name: "однобуквенный домен верхнего уровня", email: "a@b.c", wantError: true},
		{name: "длиннее максимальной длины", email: strings.Repeat("a", 89) + "@example.com", wantError: true},
		{name: "недопустимый формат", email: "не адрес", wantError: true},
		{name: "дефис внутри поддомена", email: "a@my-domain.example.com"},
		{name: "дефис в начале домена", email: "a@-example.com", wantError: true},
		{name: "дефис в конце вложенного домена", email: "a@sub.example-.com", wantError: true},
		{name: "пустая часть домена", email: "a@sub..example.com", wantError: true},
		{name: "максимальная длина части домена", email: "a@" + strings.Repeat("b", 63) + ".com"},
		{name: "слишком длинная часть домена", email: "a@" + strings.Repeat("b", 64) + ".com", wantError: true},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Logf("Проверяется email длиной %d символов; ожидается ошибка: %t", len([]rune(testCase.email)), testCase.wantError)
			user := models.User{Name: "Анна", Email: testCase.email}
			err := user.Validate()
			if (err != nil) != testCase.wantError {
				t.Fatalf("ошибка проверки email = %v, ожидалась ошибка: %t", err, testCase.wantError)
			}
			if err != nil {
				t.Logf("Email отклонён ожидаемой ошибкой: %v", err)
			} else {
				t.Log("Email принят")
			}
		})
	}
}
