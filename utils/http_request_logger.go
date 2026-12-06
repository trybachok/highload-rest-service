package utils

import (
	"log"
	"net/http"
	"time"
)

// HTTPRequestLoggingMiddleware записывает HTTP-запрос и передаёт ответы 429 и 5xx в фоновую обработку.
func HTTPRequestLoggingMiddleware(handleHTTPError func(method string, path string, statusCode int)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
			startedAt := time.Now()
			loggedResponseWriter := &httpResponseStatusWriter{ResponseWriter: responseWriter}
			next.ServeHTTP(loggedResponseWriter, request)

			statusCode := loggedResponseWriter.statusCode
			if statusCode == 0 {
				statusCode = http.StatusOK
			}
			log.Printf("HTTP-запрос: метод=%s путь=%q статус=%d длительность=%s",
				request.Method,
				request.URL.Path,
				statusCode,
				time.Since(startedAt),
			)
			if handleHTTPError != nil && (statusCode == http.StatusTooManyRequests || statusCode >= http.StatusInternalServerError) {
				handleHTTPError(request.Method, request.URL.Path, statusCode)
			}
		})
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
