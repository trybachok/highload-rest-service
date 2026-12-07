package metrics

import (
	"net/http"
	"strconv"
	"time"

	"highload-rest-service/utils"

	"github.com/gorilla/mux"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	httpRequestsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "Общее количество обработанных HTTP-запросов.",
	}, []string{"method", "endpoint"})

	httpRequestDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "Длительность обработки HTTP-запросов в секундах.",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "endpoint"})

	httpErrorsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "http_errors_total",
		Help: "Количество HTTP-ответов с кодом 4xx или 5xx.",
	}, []string{"method", "endpoint", "status_code"})

	asyncErrorEventsDroppedTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "async_error_events_dropped_total",
		Help: "Количество HTTP-ошибок, не помещённых в очередь фоновой обработки.",
	})

	auditEventsDroppedTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "audit_events_dropped_total",
		Help: "Количество событий аудита, пропущенных при переполнении очереди.",
	})
)

func init() {
	prometheus.MustRegister(httpRequestsTotal, httpRequestDuration, httpErrorsTotal, asyncErrorEventsDroppedTotal, auditEventsDroppedTotal)
}

// RegisterRoutes подключает сбор метрик и HTTP-эндпоинт Prometheus.
func RegisterRoutes(router *mux.Router) {
	router.Use(RequestMiddleware)
	router.Handle("/metrics", promhttp.Handler()).Methods(http.MethodGet)
}

// RecordAsyncErrorDropped увеличивает счётчик переполнения очереди фоновой обработки.
func RecordAsyncErrorDropped() {
	asyncErrorEventsDroppedTotal.Inc()
}

// RecordAuditEventDropped увеличивает счётчик переполнения очереди аудита.
func RecordAuditEventDropped() {
	auditEventsDroppedTotal.Inc()
}

// RequestMiddleware учитывает HTTP-запросы и их статусы, включая маршрутные ошибки.
func RequestMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
		endpoint := "unmatched"
		if route := mux.CurrentRoute(request); route != nil {
			if routeTemplate, err := route.GetPathTemplate(); err == nil {
				endpoint = routeTemplate
			}
		}
		isMetricsEndpoint := endpoint == "/metrics"
		method := utils.HTTPMethodLabel(request.Method)
		startedAt := time.Now()
		if !isMetricsEndpoint {
			httpRequestsTotal.WithLabelValues(method, endpoint).Inc()
		}
		statusWriter := &responseStatusWriter{ResponseWriter: responseWriter}
		next.ServeHTTP(statusWriter, request)
		statusCode := statusWriter.statusCode
		if statusCode == 0 {
			statusCode = http.StatusOK
		}
		if statusCode >= http.StatusBadRequest {
			httpErrorsTotal.WithLabelValues(method, endpoint, strconv.Itoa(statusCode)).Inc()
		}
		if !isMetricsEndpoint {
			httpRequestDuration.WithLabelValues(method, endpoint).Observe(time.Since(startedAt).Seconds())
		}
	})
}

type responseStatusWriter struct {
	http.ResponseWriter
	statusCode int
}

func (responseWriter *responseStatusWriter) WriteHeader(statusCode int) {
	if responseWriter.statusCode != 0 {
		return
	}
	responseWriter.statusCode = statusCode
	responseWriter.ResponseWriter.WriteHeader(statusCode)
}

func (responseWriter *responseStatusWriter) Write(body []byte) (int, error) {
	if responseWriter.statusCode == 0 {
		responseWriter.WriteHeader(http.StatusOK)
	}
	return responseWriter.ResponseWriter.Write(body)
}

func (responseWriter *responseStatusWriter) Unwrap() http.ResponseWriter {
	return responseWriter.ResponseWriter
}
