package main

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"log"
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

func TestRoutingErrorsRespectLimitAndAreObserved(t *testing.T) {
	var logs bytes.Buffer
	previousLogOutput := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(previousLogOutput)

	rateLimiter, err := utils.CreateRateLimiter(2)
	if err != nil {
		t.Fatal(err)
	}
	bearerAuth, err := handlers.CreateBearerAuthMiddleware("test-token")
	if err != nil {
		t.Fatal(err)
	}
	router := newApplicationRouter(nil, rateLimiter, func(context.Context) error { return nil }, nil)
	handler := utils.RequestIDMiddleware(bearerAuth(router))

	for _, testCase := range []struct {
		method     string
		path       string
		wantStatus int
		wantAllow  string
	}{
		{"PRIVATE-METHOD", "/private-path", http.StatusNotFound, ""},
		{http.MethodPatch, "/api/users", http.StatusMethodNotAllowed, "GET, POST"},
		{http.MethodGet, "/another-missing-path", http.StatusTooManyRequests, ""},
		{http.MethodPatch, "/api/users", http.StatusTooManyRequests, ""},
	} {
		request := httptest.NewRequest(testCase.method, testCase.path, nil)
		request.Header.Set("Authorization", "Bearer test-token")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != testCase.wantStatus {
			t.Fatalf("%s %s вернул %d, ожидался %d", testCase.method, testCase.path, response.Code, testCase.wantStatus)
		}
		if allow := response.Header().Get("Allow"); allow != testCase.wantAllow {
			t.Errorf("Allow = %q, ожидался %q", allow, testCase.wantAllow)
		}
		requestID := response.Header().Get("X-Request-ID")
		logPrefix := fmt.Sprintf(`путь="unmatched" статус=%d `, response.Code)
		if requestID == "" || !strings.Contains(logs.String(), logPrefix) || !strings.Contains(logs.String(), "request_id="+requestID) {
			t.Errorf("ответ %d должен быть в журнале с меткой unmatched и идентификатором запроса", response.Code)
		}
	}
	if strings.Contains(logs.String(), "PRIVATE-METHOD") || strings.Contains(logs.String(), "/private-path") {
		t.Error("произвольные HTTP-методы и неизвестные пути не должны попадать в журнал")
	}

	checkTestRoute(t, handler, "/health", http.StatusOK)
	checkTestRoute(t, handler, "/ready", http.StatusOK)
	metricsResponse := checkTestRoute(t, handler, "/metrics", http.StatusOK)
	for _, metric := range []string{
		`http_errors_total{endpoint="unmatched",method="OTHER",status_code="404"}`,
		`http_errors_total{endpoint="unmatched",method="PATCH",status_code="405"}`,
		`http_errors_total{endpoint="unmatched",method="GET",status_code="429"}`,
		`http_requests_total{endpoint="unmatched",method="PATCH"}`,
	} {
		if !strings.Contains(metricsResponse.Body.String(), metric) {
			t.Errorf("в метриках отсутствует %q", metric)
		}
	}
}

func TestOperationalRoutesAllowOnlyGet(t *testing.T) {
	rateLimiter, err := utils.CreateRateLimiter(10)
	if err != nil {
		t.Fatal(err)
	}
	router := newApplicationRouter(nil, rateLimiter, nil, nil)
	for _, path := range []string{"/health", "/ready", "/metrics"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, path, nil))
		if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != "GET" {
			t.Errorf("POST %s вернул статус %d и Allow %q, ожидались 405 и GET", path, response.Code, response.Header().Get("Allow"))
		}
	}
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

func TestInternalHTTPFailuresLogSQLiteCause(t *testing.T) {
	var logs bytes.Buffer
	previousLogOutput := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(previousLogOutput)

	databasePath := filepath.Join(t.TempDir(), "users.sqlite")
	repository, err := openUserRepository(t.Context(), applicationConfig{
		databaseDriver: "sqlite", databasePath: databasePath,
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

	audit, err := services.CreateAuditService(utils.NewUserActionLogger(), 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = audit.Shutdown(t.Context()) }()
	httpErrors, err := services.CreateAsyncErrorService(utils.NewHTTPErrorLogger(), 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer httpErrors.Close()
	rateLimiter, err := utils.CreateRateLimiter(10)
	if err != nil {
		t.Fatal(err)
	}
	userService := services.CreateUserService(repository, audit)
	router := utils.RequestIDMiddleware(newApplicationRouter(userService, rateLimiter, repository.CheckReady, httpErrors.HandleHTTPError))

	if _, err := connection.ExecContext(t.Context(), "BEGIN EXCLUSIVE"); err != nil {
		t.Fatal(err)
	}
	busy := checkTestRoute(t, router, "/api/users", http.StatusInternalServerError)
	if _, err := connection.ExecContext(t.Context(), "ROLLBACK"); err != nil {
		t.Fatal(err)
	}
	if err := repository.Close(); err != nil {
		t.Fatal(err)
	}
	closed := checkTestRoute(t, router, "/api/users", http.StatusInternalServerError)
	httpErrors.Close()

	busyID, closedID := busy.Header().Get("X-Request-ID"), closed.Header().Get("X-Request-ID")
	if busyID == "" || closedID == "" || busyID == closedID {
		t.Fatal("у двух ответов должны быть разные идентификаторы запросов")
	}
	if busy.Body.String() != closed.Body.String() || !strings.Contains(closed.Body.String(), "Не удалось получить список пользователей.") {
		t.Fatal("клиент должен получать одно и то же общее сообщение для обеих ошибок SQLite")
	}

	for _, entry := range []string{
		"request_id=" + busyID + " операция=list_users причина=database_busy sqlite_code=5",
		"request_id=" + closedID + " операция=list_users причина=database_closed",
	} {
		if !strings.Contains(logs.String(), entry) {
			t.Errorf("в журнале отсутствует %q", entry)
		}
	}
	if strings.Contains(logs.String(), "sql: database is closed") || strings.Contains(logs.String(), databasePath) {
		t.Error("сообщение драйвера и путь к БД не должны попадать в журнал")
	}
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
