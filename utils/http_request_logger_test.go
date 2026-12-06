package utils_test

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"highload-rest-service/utils"
)

type handledHTTPError struct {
	method     string
	path       string
	statusCode int
}

// TestHTTPRequestLoggingMiddlewareLogsRequestAnd429Response проверяет журналирование HTTP-статуса, метода и пути ответа 429.
func TestHTTPRequestLoggingMiddlewareLogsRequestAnd429Response(t *testing.T) {
	t.Log("Проверяется запись HTTP-метода, пути и ответа 429 в стандартный журнал приложения")

	previousOutput := log.Writer()
	var capturedLogs bytes.Buffer
	log.SetOutput(&capturedLogs)
	defer log.SetOutput(previousOutput)

	handledErrors := make(chan handledHTTPError, 1)
	requestLoggingMiddleware := utils.HTTPRequestLoggingMiddleware(func(method string, path string, statusCode int) {
		handledErrors <- handledHTTPError{method: method, path: path, statusCode: statusCode}
	})
	handler := requestLoggingMiddleware(http.HandlerFunc(func(responseWriter http.ResponseWriter, _ *http.Request) {
		http.Error(responseWriter, "превышен лимит запросов", http.StatusTooManyRequests)
	}))
	request := httptest.NewRequest(http.MethodGet, "/health?token=secret", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("HTTP-статус ответа = %d, ожидался %d", response.Code, http.StatusTooManyRequests)
	}
	select {
	case actualError := <-handledErrors:
		if actualError != (handledHTTPError{method: http.MethodGet, path: "/health", statusCode: http.StatusTooManyRequests}) {
			t.Errorf("в асинхронную обработку передано событие %+v, ожидался GET /health со статусом 429", actualError)
		}
	default:
		t.Error("ответ HTTP 429 не передан в асинхронную обработку ошибок")
	}
	logEntry := capturedLogs.String()
	for _, expectedValue := range []string{"метод=GET", `путь="/health"`, "статус=429", "длительность="} {
		if !strings.Contains(logEntry, expectedValue) {
			t.Errorf("в журнале отсутствует %q: %s", expectedValue, logEntry)
		}
	}
	if strings.Contains(logEntry, "token") {
		t.Errorf("query-параметры не должны попадать в журнал: %s", logEntry)
	}
	t.Logf("Ответ HTTP %d записан с методом и путём без query-параметров", response.Code)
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
