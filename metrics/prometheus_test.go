package metrics_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"highload-rest-service/metrics"

	"github.com/gorilla/mux"
)

// TestPrometheusEndpointExposesRequestRateAndLatency проверяет счётчик запросов и гистограмму задержки.
func TestPrometheusEndpointExposesRequestRateAndLatency(t *testing.T) {
	t.Log("Проверяется учёт HTTP-запроса по шаблону маршрута и выдача метрик Prometheus")
	router := mux.NewRouter()
	router.HandleFunc("/api/users/{id}", func(responseWriter http.ResponseWriter, request *http.Request) {
		switch mux.Vars(request)["id"] {
		case "429":
			responseWriter.WriteHeader(http.StatusTooManyRequests)
			return
		case "500":
			responseWriter.WriteHeader(http.StatusInternalServerError)
			return
		}
		responseWriter.WriteHeader(http.StatusOK)
	}).Methods(http.MethodGet)
	metrics.RegisterRoutes(router)

	userRequest := httptest.NewRequest(http.MethodGet, "/api/users/42", nil)
	userResponse := httptest.NewRecorder()
	router.ServeHTTP(userResponse, userRequest)
	if userResponse.Code != http.StatusOK {
		t.Fatalf("HTTP-статус пользовательского маршрута = %d, ожидался %d", userResponse.Code, http.StatusOK)
	}
	internalErrorRequest := httptest.NewRequest(http.MethodGet, "/api/users/500", nil)
	internalErrorResponse := httptest.NewRecorder()
	router.ServeHTTP(internalErrorResponse, internalErrorRequest)
	if internalErrorResponse.Code != http.StatusInternalServerError {
		t.Fatalf("HTTP-статус ошибки = %d, ожидался %d", internalErrorResponse.Code, http.StatusInternalServerError)
	}
	rateLimitRequest := httptest.NewRequest(http.MethodGet, "/api/users/429", nil)
	rateLimitResponse := httptest.NewRecorder()
	router.ServeHTTP(rateLimitResponse, rateLimitRequest)
	if rateLimitResponse.Code != http.StatusTooManyRequests {
		t.Fatalf("HTTP-статус ограничения = %d, ожидался %d", rateLimitResponse.Code, http.StatusTooManyRequests)
	}
	metrics.RecordAsyncErrorDropped()
	metrics.RecordAuditEventDropped()

	metricsRequest := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	metricsResponse := httptest.NewRecorder()
	router.ServeHTTP(metricsResponse, metricsRequest)
	if metricsResponse.Code != http.StatusOK {
		t.Fatalf("HTTP-статус /metrics = %d, ожидался %d", metricsResponse.Code, http.StatusOK)
	}
	if contentType := metricsResponse.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "text/plain") {
		t.Fatalf("Content-Type метрик = %q, ожидался text/plain", contentType)
	}

	metricsBody := metricsResponse.Body.String()
	if !strings.Contains(metricsBody, `http_requests_total{endpoint="/api/users/{id}",method="GET"}`) {
		t.Error("в выдаче отсутствует счётчик запросов с шаблоном маршрута")
	}
	if !strings.Contains(metricsBody, `http_request_duration_seconds_count{endpoint="/api/users/{id}",method="GET"}`) {
		t.Error("в выдаче отсутствует наблюдение задержки для шаблона маршрута")
	}
	if !strings.Contains(metricsBody, `http_errors_total{endpoint="/api/users/{id}",method="GET",status_code="500"} 1`) {
		t.Error("в выдаче отсутствует счётчик ответов HTTP 500")
	}
	if !strings.Contains(metricsBody, `http_errors_total{endpoint="/api/users/{id}",method="GET",status_code="429"} 1`) {
		t.Error("в выдаче отсутствует счётчик ответов HTTP 429")
	}
	if !strings.Contains(metricsBody, "async_error_events_dropped_total 1") {
		t.Error("в выдаче отсутствует счётчик событий ошибок, не помещённых в очередь")
	}
	if !strings.Contains(metricsBody, "audit_events_dropped_total 1") {
		t.Error("в выдаче отсутствует счётчик пропущенных событий аудита")
	}
	if strings.Contains(metricsBody, `endpoint="/metrics",method="GET"`) {
		t.Error("запрос к /metrics не должен учитываться в собственном счётчике")
	}
	t.Log("/metrics вернул счётчик запросов, гистограмму задержки и метрики ошибок; запрос сбора метрик не учтён")
}
