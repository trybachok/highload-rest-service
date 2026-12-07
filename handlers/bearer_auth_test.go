package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBearerAuthRejectsInvalidConfiguration(t *testing.T) {
	for _, token := range []string{"", " ", "token with spaces", "token,second"} {
		if _, err := CreateBearerAuthMiddleware(token); err == nil {
			t.Error("ожидалась ошибка для недействительной настройки токена")
		}
	}
}

func TestBearerAuthMiddleware(t *testing.T) {
	const token = "test-token"
	middleware, err := CreateBearerAuthMiddleware(token)
	if err != nil {
		t.Fatal(err)
	}

	for _, testCase := range []struct {
		name       string
		headers    []string
		wantStatus int
	}{
		{name: "верный токен", headers: []string{"Bearer " + token}, wantStatus: http.StatusNoContent},
		{name: "регистр схемы и несколько пробелов", headers: []string{"bEaReR  " + token}, wantStatus: http.StatusNoContent},
		{name: "заголовок отсутствует", wantStatus: http.StatusUnauthorized},
		{name: "токен отсутствует", headers: []string{"Bearer"}, wantStatus: http.StatusUnauthorized},
		{name: "неверный токен", headers: []string{"Bearer fake-token"}, wantStatus: http.StatusUnauthorized},
		{name: "неверная схема", headers: []string{"Basic " + token}, wantStatus: http.StatusUnauthorized},
		{name: "два заголовка", headers: []string{"Bearer " + token, "Bearer " + token}, wantStatus: http.StatusUnauthorized},
		{name: "два значения", headers: []string{"Bearer " + token + ", Bearer " + token}, wantStatus: http.StatusUnauthorized},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			handlerCalled := false
			handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				handlerCalled = true
				w.WriteHeader(http.StatusNoContent)
			}))
			request := httptest.NewRequest(http.MethodGet, "/api/users", nil)
			for _, header := range testCase.headers {
				request.Header.Add("Authorization", header)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != testCase.wantStatus {
				t.Fatalf("HTTP-статус = %d, ожидался %d", response.Code, testCase.wantStatus)
			}
			if handlerCalled != (testCase.wantStatus == http.StatusNoContent) {
				t.Fatal("обработчик должен вызываться только с верным токеном")
			}
			if response.Code == http.StatusUnauthorized {
				if got := response.Header().Get("WWW-Authenticate"); got != "Bearer" {
					t.Errorf("WWW-Authenticate = %q, ожидался Bearer", got)
				}
				if got := response.Header().Get("Content-Type"); got != "application/json" {
					t.Errorf("Content-Type = %q, ожидался application/json", got)
				}
				var body apiError
				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.Message == "" {
					t.Error("ожидалось сообщение об ошибке в JSON")
				}
			}
		})
	}
}
