package utils_test

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"highload-rest-service/services"
	"highload-rest-service/utils"

	"github.com/gorilla/mux"
)

// TestHTTPRequestLoggingMiddlewareLogsRequestAnd429Response проверяет журналирование HTTP-статуса, метода и пути ответа 429.
func TestHTTPRequestLoggingMiddlewareLogsRequestAnd429Response(t *testing.T) {
	t.Log("Проверяется запись HTTP-метода, пути и ответа 429 в стандартный журнал приложения")

	previousOutput := log.Writer()
	var capturedLogs bytes.Buffer
	log.SetOutput(&capturedLogs)
	defer log.SetOutput(previousOutput)

	handledErrors := make(chan services.HTTPErrorEvent, 1)
	router := mux.NewRouter()
	router.Use(utils.HTTPRequestLoggingMiddleware(func(event services.HTTPErrorEvent) { handledErrors <- event }))
	router.HandleFunc("/health", func(responseWriter http.ResponseWriter, _ *http.Request) {
		http.Error(responseWriter, "превышен лимит запросов", http.StatusTooManyRequests)
	})
	handler := utils.RequestIDMiddleware(router)
	request := httptest.NewRequest(http.MethodGet, "/health?token=secret", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("HTTP-статус ответа = %d, ожидался %d", response.Code, http.StatusTooManyRequests)
	}
	requestID := response.Header().Get("X-Request-ID")
	if requestID == "" {
		t.Fatal("ответ должен содержать идентификатор запроса")
	}
	select {
	case actualError := <-handledErrors:
		if actualError != (services.HTTPErrorEvent{Method: http.MethodGet, Path: "/health", StatusCode: http.StatusTooManyRequests, RequestID: requestID}) {
			t.Errorf("в асинхронную обработку передано событие %+v, ожидался GET /health со статусом 429", actualError)
		}
	default:
		t.Error("ответ HTTP 429 не передан в асинхронную обработку ошибок")
	}
	logEntry := capturedLogs.String()
	for _, expectedValue := range []string{"метод=GET", `путь="/health"`, "статус=429", "длительность=", "request_id=" + requestID} {
		if !strings.Contains(logEntry, expectedValue) {
			t.Errorf("в журнале отсутствует %q: %s", expectedValue, logEntry)
		}
	}
	if strings.Contains(logEntry, "token") {
		t.Errorf("query-параметры не должны попадать в журнал: %s", logEntry)
	}
	t.Logf("Ответ HTTP %d записан с методом и путём без query-параметров", response.Code)
}

func TestHTTPErrorLogsSafeDetailsAndServerRequestID(t *testing.T) {
	previousOutput := log.Writer()
	var capturedLogs bytes.Buffer
	log.SetOutput(&capturedLogs)
	defer log.SetOutput(previousOutput)

	router := mux.NewRouter()
	router.Use(utils.HTTPRequestLoggingMiddleware(utils.NewHTTPErrorLogger().LogHTTPError))
	router.HandleFunc("/users/{id}", func(w http.ResponseWriter, r *http.Request) {
		utils.RecordRequestError(r, "get_user", fmt.Errorf("private@example.com: %w", context.DeadlineExceeded))
		http.Error(w, "internal error", http.StatusInternalServerError)
	})
	handler := utils.RequestIDMiddleware(router)
	request := httptest.NewRequest(http.MethodGet, "/users/private@example.com?token=private-query", nil)
	request.Header.Set("X-Request-ID", "external-request-id")
	request.Header.Set("Authorization", "Bearer private-token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	requestID := response.Header().Get("X-Request-ID")
	if requestID == "" || requestID == "external-request-id" {
		t.Fatal("идентификатор должен присваиваться сервером")
	}
	logs := capturedLogs.String()
	for _, value := range []string{`путь="/users/{id}"`, "операция=get_user", "причина=deadline_exceeded"} {
		if !strings.Contains(logs, value) {
			t.Errorf("в журнале отсутствует %q", value)
		}
	}
	if strings.Count(logs, "request_id="+requestID) != 2 {
		t.Error("журнал запроса и журнал ошибки должны содержать один и тот же идентификатор")
	}
	for _, secret := range []string{"private@example.com", "private-query", "private-token", "external-request-id"} {
		if strings.Contains(logs, secret) || strings.Contains(response.Body.String(), secret) {
			t.Error("конфиденциальное значение попало в журнал или ответ")
		}
	}
}

// TestHTTPRequestLoggingMiddlewareLogsImplicitSuccess проверяет запись статуса 200 при неявном ответе.
func TestHTTPRequestLoggingMiddlewareLogsImplicitSuccess(t *testing.T) {
	t.Log("Проверяется, что ответ без явного WriteHeader записывается со статусом 200")

	previousOutput := log.Writer()
	var capturedLogs bytes.Buffer
	log.SetOutput(&capturedLogs)
	defer log.SetOutput(previousOutput)

	requestLoggingMiddleware := utils.HTTPRequestLoggingMiddleware(nil)
	handler := requestLoggingMiddleware(http.HandlerFunc(func(responseWriter http.ResponseWriter, _ *http.Request) {
		_, writeError := responseWriter.Write([]byte("ok"))
		if writeError != nil {
			t.Errorf("не удалось записать тестовый ответ: %v", writeError)
		}
	}))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health", nil))

	if !strings.Contains(capturedLogs.String(), "статус=200") {
		t.Errorf("в журнале не указан успешный статус 200: %s", capturedLogs.String())
	}
	t.Log("Неявный успешный ответ записан со статусом 200")
}
