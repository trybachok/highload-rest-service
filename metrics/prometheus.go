package metrics

import (
	"net/http"
	"time"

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
)

func init() {
	prometheus.MustRegister(httpRequestsTotal, httpRequestDuration)
}

// RegisterRoutes подключает сбор метрик и HTTP-эндпоинт Prometheus.
func RegisterRoutes(router *mux.Router) {
	router.Use(prometheusMiddleware)
	router.Handle("/metrics", promhttp.Handler()).Methods(http.MethodGet)
}

func prometheusMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
		endpoint := "unmatched"
		if route := mux.CurrentRoute(request); route != nil {
			if routeTemplate, err := route.GetPathTemplate(); err == nil {
				endpoint = routeTemplate
			}
		}
		if endpoint == "/metrics" {
			next.ServeHTTP(responseWriter, request)
			return
		}

		method := request.Method
		startedAt := time.Now()
		httpRequestsTotal.WithLabelValues(method, endpoint).Inc()
		next.ServeHTTP(responseWriter, request)
		httpRequestDuration.WithLabelValues(method, endpoint).Observe(time.Since(startedAt).Seconds())
	})
}
