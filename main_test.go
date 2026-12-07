package main

import (
	"net/http"
	"testing"
	"time"
)

func TestHTTPServerTimeouts(t *testing.T) {
	server := newHTTPServer("127.0.0.1:8080", http.NotFoundHandler())
	for _, testCase := range []struct {
		name string
		got  time.Duration
		want time.Duration
	}{
		{"чтение заголовков", server.ReadHeaderTimeout, 5 * time.Second},
		{"чтение всего запроса", server.ReadTimeout, 15 * time.Second},
		{"запись ответа", server.WriteTimeout, 30 * time.Second},
		{"ожидание следующего запроса", server.IdleTimeout, 60 * time.Second},
	} {
		if testCase.got != testCase.want {
			t.Errorf("%s: тайм-аут %s, ожидался %s", testCase.name, testCase.got, testCase.want)
		}
	}
}
