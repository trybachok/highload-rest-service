package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"highload-rest-service/handlers"
	"highload-rest-service/services"
	"highload-rest-service/utils"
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

func TestOperationalRoutesRemainAvailableWhenCRUDLimited(t *testing.T) {
	repository, err := openUserRepository(t.Context(), applicationConfig{
		databaseDriver: "sqlite", databasePath: filepath.Join(t.TempDir(), "users.sqlite"),
		databaseJournal: "WAL", databaseMaxConns: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repository.Close() })

	audit, err := services.CreateAuditService(utils.NewUserActionLogger(), 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = audit.Shutdown(t.Context()) }()
	rateLimiter, err := utils.CreateRateLimiter(1)
	if err != nil {
		t.Fatal(err)
	}
	bearerAuth, err := handlers.CreateBearerAuthMiddleware("test-token")
	if err != nil {
		t.Fatal(err)
	}
	router := bearerAuth(newApplicationRouter(services.CreateUserService(repository, audit), rateLimiter, repository.CheckReady, nil))

	for _, path := range []string{"/health", "/ready", "/metrics"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("%s без токена вернул %d, ожидался 401", path, response.Code)
		}
		checkTestRoute(t, router, path, http.StatusOK)
	}

	checkTestRoute(t, router, "/api/users", http.StatusOK)
	checkTestRoute(t, router, "/api/users", http.StatusTooManyRequests)
	checkTestRoute(t, router, "/health", http.StatusOK)
	checkTestRoute(t, router, "/ready", http.StatusOK)
	metricsResponse := checkTestRoute(t, router, "/metrics", http.StatusOK)
	if !strings.Contains(metricsResponse.Body.String(), `http_errors_total{endpoint="/api/users",method="GET",status_code="429"}`) {
		t.Error("ответ 429 должен учитываться с меткой маршрута /api/users")
	}

	if err := repository.Close(); err != nil {
		t.Fatal(err)
	}
	ready := checkTestRoute(t, router, "/ready", http.StatusServiceUnavailable)
	if ready.Body.String() != "service unavailable\n" {
		t.Error("ответ 503 должен содержать общее сообщение")
	}
	checkTestRoute(t, router, "/health", http.StatusOK)
	checkTestRoute(t, router, "/metrics", http.StatusOK)
}

func TestReadinessWithLockedSQLite(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "users.sqlite")
	repository, err := openUserRepository(t.Context(), applicationConfig{
		databaseDriver: "sqlite", databasePath: databasePath, databaseBusyTime: 5000,
		databaseJournal: "DELETE", databaseMaxConns: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer repository.Close()

	lockDatabase, err := sql.Open("sqlite", databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer lockDatabase.Close()
	connection, err := lockDatabase.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	if _, err := connection.ExecContext(t.Context(), "BEGIN EXCLUSIVE"); err != nil {
		t.Fatal(err)
	}
	rateLimiter, err := utils.CreateRateLimiter(1)
	if err != nil {
		t.Fatal(err)
	}
	router := newApplicationRouter(nil, rateLimiter, repository.CheckReady, nil)
	started := time.Now()
	checkTestRoute(t, router, "/ready", http.StatusServiceUnavailable)
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Errorf("проверка заняла %s при тайм-ауте %s", elapsed, readinessTimeout)
	}

	if _, err := connection.ExecContext(t.Context(), "ROLLBACK"); err != nil {
		t.Fatal(err)
	}
	checkTestRoute(t, router, "/ready", http.StatusOK)
}

func checkTestRoute(t *testing.T, handler http.Handler, path string, wantStatus int) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.Header.Set("Authorization", "Bearer test-token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != wantStatus {
		t.Fatalf("%s вернул %d, ожидался %d; ответ: %s", path, response.Code, wantStatus, response.Body)
	}
	return response
}
