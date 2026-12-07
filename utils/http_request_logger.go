package utils

import (
	"context"
	"crypto/rand"
	"log"
	"net/http"
	"time"

	"highload-rest-service/services"

	"github.com/gorilla/mux"
)

type requestLogKey struct{}

// RequestIDMiddleware присваивает запросу идентификатор и отдаёт его в заголовке X-Request-ID.
func RequestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		details := &services.HTTPErrorEvent{RequestID: rand.Text()}
		w.Header().Set("X-Request-ID", details.RequestID)
		ctx := context.WithValue(r.Context(), requestLogKey{}, details)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RecordRequestError сохраняет операцию и безопасную причину сбоя до окончания запроса.
func RecordRequestError(r *http.Request, operation string, err error) {
	if details, ok := r.Context().Value(requestLogKey{}).(*services.HTTPErrorEvent); ok {
		details.Operation = operation
		details.Reason, details.SQLiteCode = classifyRequestError(err)
	}
}

// HTTPRequestLoggingMiddleware записывает HTTP-запрос и передаёт ответы 429 и 5xx в фоновую обработку.
func HTTPRequestLoggingMiddleware(handleHTTPError func(services.HTTPErrorEvent)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
			startedAt := time.Now()
			loggedResponseWriter := &httpResponseStatusWriter{ResponseWriter: responseWriter}
			next.ServeHTTP(loggedResponseWriter, request)

			var event services.HTTPErrorEvent
			if details, ok := request.Context().Value(requestLogKey{}).(*services.HTTPErrorEvent); ok {
				event = *details
			}
			event.Method = HTTPMethodLabel(request.Method)
			event.Path = "unmatched"
			if route := mux.CurrentRoute(request); route != nil {
				if template, err := route.GetPathTemplate(); err == nil {
					event.Path = template
				}
			}
			event.StatusCode = loggedResponseWriter.statusCode
			if event.StatusCode == 0 {
				event.StatusCode = http.StatusOK
			}
			log.Printf("HTTP-запрос: метод=%s путь=%q статус=%d длительность=%s request_id=%s",
				event.Method,
				event.Path,
				event.StatusCode,
				time.Since(startedAt),
				event.RequestID,
			)
			if handleHTTPError != nil && (event.StatusCode == http.StatusTooManyRequests || event.StatusCode >= http.StatusInternalServerError) {
				handleHTTPError(event)
			}
		})
	}
}

// HTTPMethodLabel ограничивает набор значений метода в журналах и метриках.
func HTTPMethodLabel(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace:
		return method
	default:
		return "OTHER"
	}
}

type httpResponseStatusWriter struct {
	http.ResponseWriter
	statusCode int
}

func (responseWriter *httpResponseStatusWriter) WriteHeader(statusCode int) {
	if responseWriter.statusCode != 0 {
		return
	}
	responseWriter.statusCode = statusCode
	responseWriter.ResponseWriter.WriteHeader(statusCode)
}

func (responseWriter *httpResponseStatusWriter) Write(body []byte) (int, error) {
	if responseWriter.statusCode == 0 {
		responseWriter.WriteHeader(http.StatusOK)
	}
	return responseWriter.ResponseWriter.Write(body)
}

// Unwrap возвращает исходный ResponseWriter для http.ResponseController.
func (responseWriter *httpResponseStatusWriter) Unwrap() http.ResponseWriter {
	return responseWriter.ResponseWriter
}
