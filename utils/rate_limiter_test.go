package utils_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"highload-rest-service/utils"
)

// TestRateLimiterAllowsFiveHundredConcurrentRequests проверяет обработку 500 одновременных запросов без задержки до освобождения токена.
func TestRateLimiterAllowsFiveHundredConcurrentRequests(t *testing.T) {
	t.Log("Проверяется, что ограничитель пропускает 500 одновременных запросов при лимите 1000 запросов в секунду")

	const requestCount = 500
	rateLimiter, err := utils.CreateRateLimiter(1000)
	if err != nil {
		t.Fatalf("не удалось создать ограничитель запросов: %v", err)
	}

	server := httptest.NewServer(rateLimiter.Middleware(http.HandlerFunc(func(responseWriter http.ResponseWriter, _ *http.Request) {
		responseWriter.WriteHeader(http.StatusNoContent)
	})))
	defer server.Close()

	client := &http.Client{Timeout: 5 * time.Second}
	startRequests := make(chan struct{})
	responseStatuses := make(chan int, requestCount)
	requestErrors := make(chan error, requestCount)
	var workers sync.WaitGroup
	startedAt := time.Now()

	for requestIndex := 0; requestIndex < requestCount; requestIndex++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-startRequests

			request, requestError := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
			if requestError != nil {
				requestErrors <- requestError
				return
			}
			response, requestError := client.Do(request)
			if requestError != nil {
				requestErrors <- requestError
				return
			}
			if requestError = response.Body.Close(); requestError != nil {
				requestErrors <- requestError
				return
			}
			responseStatuses <- response.StatusCode
		}()
	}

	close(startRequests)
	workers.Wait()
	close(responseStatuses)
	close(requestErrors)

	for requestError := range requestErrors {
		t.Errorf("не удалось выполнить параллельный запрос: %v", requestError)
	}
	completedRequests := 0
	for statusCode := range responseStatuses {
		completedRequests++
		if statusCode != http.StatusNoContent {
			t.Errorf("HTTP-статус параллельного запроса = %d, ожидался %d", statusCode, http.StatusNoContent)
		}
	}
	if completedRequests != requestCount {
		t.Fatalf("успешно завершено %d запросов из %d", completedRequests, requestCount)
	}
	if elapsed := time.Since(startedAt); elapsed > 5*time.Second {
		t.Fatalf("обработка 500 параллельных запросов заняла %s; ожидалось не более 5 секунд", elapsed)
	}
	t.Logf("Все %d одновременных запросов прошли без ожидания освобождения лимита", completedRequests)
}

// TestRateLimiterRejectsExcessRequestsWithoutWaiting проверяет быстрый отказ при превышении лимита.
func TestRateLimiterRejectsExcessRequestsWithoutWaiting(t *testing.T) {
	t.Log("Проверяется, что запрос сверх лимита сразу получает HTTP 429, не ожидая пополнения токена")

	rateLimiter, err := utils.CreateRateLimiter(1)
	if err != nil {
		t.Fatalf("не удалось создать ограничитель запросов: %v", err)
	}
	server := httptest.NewServer(rateLimiter.Middleware(http.HandlerFunc(func(responseWriter http.ResponseWriter, _ *http.Request) {
		responseWriter.WriteHeader(http.StatusNoContent)
	})))
	defer server.Close()

	for requestNumber, expectedStatus := range []int{http.StatusNoContent, http.StatusTooManyRequests} {
		response, requestError := http.Get(server.URL)
		if requestError != nil {
			t.Fatalf("не удалось выполнить запрос %d: %v", requestNumber+1, requestError)
		}
		if closeError := response.Body.Close(); closeError != nil {
			t.Errorf("не удалось закрыть тело ответа на запрос %d: %v", requestNumber+1, closeError)
		}
		if response.StatusCode != expectedStatus {
			t.Errorf("HTTP-статус запроса %d = %d, ожидался %d", requestNumber+1, response.StatusCode, expectedStatus)
		}
	}
	t.Log("Первый запрос обработан, второй сразу отклонён с HTTP 429")
}

// TestCreateRateLimiterRejectsNonPositiveLimit проверяет запрет нулевого и отрицательного лимита.
func TestCreateRateLimiterRejectsNonPositiveLimit(t *testing.T) {
	t.Log("Проверяется, что ограничитель нельзя создать с нулевым или отрицательным лимитом")

	for _, requestsPerSecond := range []int{0, -1} {
		if _, err := utils.CreateRateLimiter(requestsPerSecond); err == nil {
			t.Errorf("лимит %d запросов в секунду принят без ошибки", requestsPerSecond)
		}
	}
	t.Log("Нулевой и отрицательный лимиты отклонены")
}
