package utils

import (
	"fmt"
	"net/http"

	"golang.org/x/time/rate"
)

// RateLimiter ограничивает число запросов, которые приложение принимает за секунду.
type RateLimiter struct {
	limiter *rate.Limiter
}

// CreateRateLimiter создаёт ограничитель с указанной частотой и запасом токенов на одну секунду.
func CreateRateLimiter(requestsPerSecond int) (*RateLimiter, error) {
	if requestsPerSecond <= 0 {
		return nil, fmt.Errorf("лимит запросов в секунду должен быть положительным")
	}

	return &RateLimiter{
		limiter: rate.NewLimiter(rate.Limit(requestsPerSecond), requestsPerSecond),
	}, nil
}

// Middleware отклоняет запросы сверх лимита без ожидания, возвращая HTTP 429.
func (rateLimiter *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
		if !rateLimiter.limiter.Allow() {
			http.Error(responseWriter, "превышен лимит запросов", http.StatusTooManyRequests)
			return
		}

		next.ServeHTTP(responseWriter, request)
	})
}
