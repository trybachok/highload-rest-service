package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"highload-rest-service/models"
	"highload-rest-service/repositories"
	"highload-rest-service/services"
	"highload-rest-service/utils"

	"github.com/gorilla/mux"
)

type userServiceStub struct {
	users            []models.User
	user             models.User
	listCallCount    int
	createCallCount  int
	updateCallCount  int
	deleteCallCount  int
	getUserCallCount int
}

func (service *userServiceStub) ListUsers(context.Context, int, int) ([]models.User, int, error) {
	service.listCallCount++
	return service.users, 0, nil
}

func (service *userServiceStub) GetUserByID(_ context.Context, userID int) (models.User, error) {
	service.getUserCallCount++
	user := service.user
	user.ID = userID
	return user, nil
}

func TestUserListRejectsInvalidQueryParameters(t *testing.T) {
	userService := &userServiceStub{}
	router := mux.NewRouter()
	CreateUserHandler(userService).RegisterRoutes(router)

	for _, query := range []string{
		"unknown=10", "limit=2&limit=3", "after_id=2&after_id=3",
		"limit=", "limit=-1", "limit=1.5", "limit=%zz", "after_id=-1", "after_id=9223372036854775808",
	} {
		t.Run(query, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/users?"+query, nil)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("HTTP-статус = %d, ожидался %d", response.Code, http.StatusBadRequest)
			}
		})
	}
	if userService.listCallCount != 0 {
		t.Errorf("сервис вызван %d раз для запросов с некорректными параметрами", userService.listCallCount)
	}
}

func TestUserListPaginationWithSQLite(t *testing.T) {
	repository, err := repositories.OpenSQLiteUserRepository(t.Context(), repositories.SQLiteConfig{
		Path: filepath.Join(t.TempDir(), "users.sqlite"), JournalMode: "WAL", MaxOpenConnections: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer repository.Close()
	for range 105 {
		if _, err := repository.CreateUser(t.Context(), models.User{Name: "Анна", Email: "anna@example.com"}); err != nil {
			t.Fatal(err)
		}
	}
	router := mux.NewRouter()
	audit, err := services.CreateAuditService(utils.NewUserActionLogger(), 16, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := audit.Shutdown(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	CreateUserHandler(services.CreateUserService(repository, audit)).RegisterRoutes(router)

	for _, testCase := range []struct {
		path        string
		wantStatus  int
		wantCount   int
		wantFirstID int
		wantLink    string
	}{
		{"/api/users", 200, 50, 1, `</api/users?after_id=50&limit=50>; rel="next"`},
		{"/api/users?after_id=50&limit=50", 200, 50, 51, `</api/users?after_id=100&limit=50>; rel="next"`},
		{"/api/users?limit=100", 200, 100, 1, `</api/users?after_id=100&limit=100>; rel="next"`},
		{"/api/users?after_id=100&limit=50", 200, 5, 101, ""},
		{"/api/users?after_id=100&limit=5", 200, 5, 101, ""},
		{"/api/users?after_id=105", 200, 0, 0, ""},
		{"/api/users?limit=0", 400, 0, 0, ""},
		{"/api/users?limit=101", 400, 0, 0, ""},
	} {
		t.Run(testCase.path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, testCase.path, nil)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != testCase.wantStatus {
				t.Fatalf("HTTP-статус = %d, ожидался %d", response.Code, testCase.wantStatus)
			}
			if gotLink := response.Header().Get("Link"); gotLink != testCase.wantLink {
				t.Errorf("Link = %q, ожидался %q", gotLink, testCase.wantLink)
			}
			if response.Code != http.StatusOK {
				return
			}
			var users []models.User
			if err := json.Unmarshal(response.Body.Bytes(), &users); err != nil || users == nil {
				t.Fatalf("ожидался JSON-массив, получено %s", response.Body.String())
			}
			if len(users) != testCase.wantCount {
				t.Fatalf("размер страницы = %d, ожидался %d", len(users), testCase.wantCount)
			}
			for index, user := range users {
				if user.ID != testCase.wantFirstID+index {
					t.Errorf("ID пользователя на позиции %d = %d", index, user.ID)
				}
			}
		})
	}
}

func (service *userServiceStub) CreateUser(_ context.Context, user models.User) (models.User, error) {
	service.createCallCount++
	user.ID = 42
	service.user = user
	return user, nil
}

func (service *userServiceStub) UpdateUser(_ context.Context, userID int, user models.User) (models.User, error) {
	service.updateCallCount++
	user.ID = userID
	service.user = user
	return user, nil
}

func (service *userServiceStub) DeleteUser(context.Context, int) error {
	service.deleteCallCount++
	return nil
}

// TestUserRoutesMatchCrudContract проверяет HTTP-методы и маршруты CRUD из контракта API.
func TestUserRoutesMatchCrudContract(t *testing.T) {
	userService := &userServiceStub{
		users: []models.User{{ID: 42, Name: "Анна Иванова", Email: "anna@example.com"}},
		user:  models.User{ID: 42, Name: "Анна Иванова", Email: "anna@example.com"},
	}
	router := mux.NewRouter()
	CreateUserHandler(userService).RegisterRoutes(router)

	requests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
	}{
		{name: "получить список", method: http.MethodGet, path: "/api/users", wantStatus: http.StatusOK},
		{name: "получить по идентификатору", method: http.MethodGet, path: "/api/users/42", wantStatus: http.StatusOK},
		{name: "создать", method: http.MethodPost, path: "/api/users", body: `{"name":"Анна Иванова","email":"anna@example.com"}`, wantStatus: http.StatusCreated},
		{name: "обновить", method: http.MethodPut, path: "/api/users/42", body: `{"name":"Анна Петрова","email":"anna.p@example.com"}`, wantStatus: http.StatusOK},
		{name: "удалить", method: http.MethodDelete, path: "/api/users/42", wantStatus: http.StatusNoContent},
	}

	for _, testCase := range requests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Logf("Проверяется маршрут %s %s; ожидается HTTP %d", testCase.method, testCase.path, testCase.wantStatus)
			request := httptest.NewRequest(testCase.method, testCase.path, strings.NewReader(testCase.body))
			if testCase.body != "" {
				request.Header.Set("Content-Type", "application/json")
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != testCase.wantStatus {
				t.Fatalf("HTTP-статус = %d, ожидался %d; ответ: %s", response.Code, testCase.wantStatus, response.Body.String())
			}
			t.Logf("Получен ожидаемый HTTP %d", response.Code)
		})
	}
	if userService.getUserCallCount != 1 || userService.createCallCount != 1 || userService.updateCallCount != 1 || userService.deleteCallCount != 1 {
		t.Errorf("счётчики вызовов сервиса: получение=%d, создание=%d, обновление=%d, удаление=%d",
			userService.getUserCallCount, userService.createCallCount, userService.updateCallCount, userService.deleteCallCount)
	}
	if !t.Failed() {
		t.Log("Все CRUD-маршруты вернули ожидаемые HTTP-статусы и вызвали соответствующие операции сервиса")
	}
}

// TestUserRoutesReturnDocumentedRoutingErrors проверяет JSON-ошибки для неизвестных путей и методов.
func TestUserRoutesReturnDocumentedRoutingErrors(t *testing.T) {
	router := mux.NewRouter()
	CreateUserHandler(&userServiceStub{}).RegisterRoutes(router)
	testCases := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantAllow  string
	}{
		{name: "неизвестный путь", method: http.MethodGet, path: "/api/unknown", wantStatus: http.StatusNotFound},
		{name: "неподдерживаемый метод списка", method: http.MethodPatch, path: "/api/users", wantStatus: http.StatusMethodNotAllowed, wantAllow: "GET, POST"},
		{name: "неподдерживаемый метод записи", method: http.MethodPatch, path: "/api/users/42", wantStatus: http.StatusMethodNotAllowed, wantAllow: "DELETE, GET, PUT"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Logf("Проверяется ответ HTTP %d и JSON-описание ошибки", testCase.wantStatus)
			request := httptest.NewRequest(testCase.method, testCase.path, nil)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != testCase.wantStatus {
				t.Fatalf("HTTP-статус = %d, ожидался %d", response.Code, testCase.wantStatus)
			}
			if allow := response.Header().Get("Allow"); allow != testCase.wantAllow {
				t.Errorf("Allow = %q, ожидался %q", allow, testCase.wantAllow)
			}
			if contentType := response.Header().Get("Content-Type"); contentType != "application/json" {
				t.Errorf("Content-Type = %q, ожидался application/json", contentType)
			}
			var responseBody map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &responseBody); err != nil {
				t.Fatalf("ответ об ошибке не является JSON: %v", err)
			}
			if responseBody["message"] == "" {
				t.Error("в JSON-ответе отсутствует описание ошибки")
			}
			if !t.Failed() {
				t.Logf("Получен JSON-ответ с описанием ошибки и HTTP %d", response.Code)
			}
		})
	}
}

// TestCreateUserRejectsInvalidRequest проверяет формат HTTP-запроса до вызова сервиса.
func TestCreateUserRejectsInvalidRequest(t *testing.T) {
	testCases := []struct {
		name           string
		contentType    string
		body           string
		wantHTTPStatus int
		wantMessage    string
	}{
		{name: "неизвестное поле", contentType: "application/json", body: `{"name":"Анна","email":"anna@example.com","id":42}`, wantHTTPStatus: http.StatusBadRequest},
		{name: "повторяющееся поле", contentType: "application/json", body: `{"name":"Анна","name":"Елена","email":"anna@example.com"}`, wantHTTPStatus: http.StatusBadRequest},
		{name: "повтор поля с экранированной буквой", contentType: "application/json", body: `{"name":"Анна","\u006eame":"Елена","email":"anna@example.com"}`, wantHTTPStatus: http.StatusBadRequest, wantMessage: "повторяющиеся поля в JSON-запросе запрещены"},
		{name: "отсутствующее поле", contentType: "application/json", body: `{"name":"Анна"}`, wantHTTPStatus: http.StatusBadRequest},
		{name: "неверный тип поля", contentType: "application/json", body: `{"name":42,"email":"anna@example.com"}`, wantHTTPStatus: http.StatusBadRequest},
		{name: "null вместо email", contentType: "application/json", body: `{"name":"Анна","email":null}`, wantHTTPStatus: http.StatusBadRequest, wantMessage: "поле email должно быть строкой"},
		{name: "null вместо имени", contentType: "application/json", body: `{"name":null,"email":"anna@example.com"}`, wantHTTPStatus: http.StatusBadRequest, wantMessage: "поле name должно быть строкой"},
		{name: "одиночная старшая половина Unicode", contentType: "application/json", body: `{"name":"Анна\uD800","email":"anna@example.com"}`, wantHTTPStatus: http.StatusBadRequest, wantMessage: "поле name содержит некорректное значение JSON"},
		{name: "одиночная младшая половина Unicode", contentType: "application/json", body: `{"name":"Анна\uDC00","email":"anna@example.com"}`, wantHTTPStatus: http.StatusBadRequest, wantMessage: "поле name содержит некорректное значение JSON"},
		{name: "ID в теле запроса", contentType: "application/json", body: `{"id":42,"name":"Анна","email":"anna@example.com"}`, wantHTTPStatus: http.StatusBadRequest},
		{name: "несколько JSON-значений", contentType: "application/json", body: `{"name":"Анна","email":"anna@example.com"}{}`, wantHTTPStatus: http.StatusBadRequest},
		{name: "тело не объект", contentType: "application/json", body: `null`, wantHTTPStatus: http.StatusBadRequest},
		{name: "некорректная кодировка UTF-8", contentType: "application/json", body: string([]byte{0xff}), wantHTTPStatus: http.StatusBadRequest},
		{name: "неподдерживаемый тип содержимого", contentType: "text/plain", body: `{"name":"Анна","email":"anna@example.com"}`, wantHTTPStatus: http.StatusUnsupportedMediaType},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Logf("Проверяется отклонение некорректного запроса с ожидаемым HTTP %d", testCase.wantHTTPStatus)
			userService := &userServiceStub{}
			router := mux.NewRouter()
			CreateUserHandler(userService).RegisterRoutes(router)

			request := httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader(testCase.body))
			request.Header.Set("Content-Type", testCase.contentType)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != testCase.wantHTTPStatus {
				t.Fatalf("HTTP-статус = %d, ожидался %d; ответ: %s", response.Code, testCase.wantHTTPStatus, response.Body.String())
			}
			if userService.createCallCount != 0 {
				t.Errorf("сервис вызван %d раз при некорректном запросе", userService.createCallCount)
			}
			var responseBody map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &responseBody); err != nil {
				t.Fatalf("ответ об ошибке не является JSON: %v", err)
			}
			if responseBody["message"] == "" {
				t.Error("в JSON-ответе отсутствует описание ошибки")
			}
			if testCase.wantMessage != "" && responseBody["message"] != testCase.wantMessage {
				t.Errorf("сообщение = %q, ожидалось %q", responseBody["message"], testCase.wantMessage)
			}
			if !t.Failed() {
				t.Logf("Запрос отклонён с HTTP %d; сервис создания не вызван", response.Code)
			}
		})
	}
}

func TestUserWritesValidateFieldsBeforeStorage(t *testing.T) {
	ctx := t.Context()
	repository, err := repositories.OpenSQLiteUserRepository(ctx, repositories.SQLiteConfig{
		Path: filepath.Join(t.TempDir(), "users.sqlite"), JournalMode: "WAL", MaxOpenConnections: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer repository.Close()

	existing, err := repository.CreateUser(ctx, models.User{Name: "Анна", Email: "anna@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	audit, err := services.CreateAuditService(utils.NewUserActionLogger(), 4, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = audit.Shutdown(ctx) }()
	router := mux.NewRouter()
	CreateUserHandler(services.CreateUserService(repository, audit)).RegisterRoutes(router)
	userPath := "/api/users/" + strconv.Itoa(existing.ID)
	send := func(method, path, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response
	}

	for _, invalid := range []struct {
		body, message string
	}{
		{`{"name":"  ","email":"anna@example.com"}`, models.ErrInvalidUser.Error()},
		{`{"name":"А","email":"anna@example.com"}`, models.ErrInvalidUser.Error()},
		{`{"name":"` + strings.Repeat("а", 101) + `","email":"anna@example.com"}`, models.ErrInvalidUser.Error()},
		{`{"name":"Анна","email":""}`, models.ErrInvalidEmail.Error()},
		{`{"name":"Анна","email":"не адрес"}`, models.ErrInvalidEmail.Error()},
		{`{"name":"Анна","email":"a@b.c"}`, models.ErrInvalidEmail.Error()},
		{`{"name":"Анна","email":"` + strings.Repeat("a", 89) + `@example.com"}`, models.ErrInvalidEmail.Error()},
		{`{"name":"Анна","email":"anna@-example.com"}`, models.ErrInvalidEmail.Error()},
		{`{"name":"Анна","email":"anna@example-.com"}`, models.ErrInvalidEmail.Error()},
		{`{"name":"Анна","email":null}`, "поле email должно быть строкой"},
		{`{"name":"Анна\uD800","email":"anna@example.com"}`, "поле name содержит некорректное значение JSON"},
	} {
		for _, method := range []string{http.MethodPost, http.MethodPut} {
			path := "/api/users"
			if method == http.MethodPut {
				path = userPath
			}
			response := send(method, path, invalid.body)
			var body apiError
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil ||
				response.Code != http.StatusBadRequest || body.Message != invalid.message {
				t.Errorf("%s %s: ожидались 400 и %q, получены %d и %s",
					method, invalid.body, invalid.message, response.Code, response.Body)
			}
		}
	}
	users, err := repository.ListUsers(ctx, 0, 10)
	if err != nil || len(users) != 1 || users[0] != existing {
		t.Fatalf("некорректные запросы изменили данные: %+v, ошибка: %v", users, err)
	}

	response := send(http.MethodPut, userPath, `{"name":"Анна \uD83D\uDE00 \uFFFD \\uD800","email":"anna@my-domain.example.com"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("корректный Unicode и домен должны приниматься: %d %s", response.Code, response.Body)
	}
	saved, err := repository.GetUserByID(ctx, existing.ID)
	if err != nil || saved.Name != `Анна 😀 � \uD800` || saved.Email != "anna@my-domain.example.com" {
		t.Fatalf("ожидались исходные символы имени и email, получены %+v, ошибка: %v", saved, err)
	}
}

// TestCreateUserRejectsOversizedRequest проверяет установленный предел размера тела запроса.
func TestCreateUserRejectsOversizedRequest(t *testing.T) {
	t.Log("Проверяется отклонение тела запроса размером больше 1 МиБ без вызова сервиса")
	userService := &userServiceStub{}
	router := mux.NewRouter()
	CreateUserHandler(userService).RegisterRoutes(router)
	body := `{"name":"` + strings.Repeat("а", maximumUserRequestBodyBytes) + `","email":"anna@example.com"}`
	request := httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("HTTP-статус = %d, ожидался %d", response.Code, http.StatusRequestEntityTooLarge)
	}
	if userService.createCallCount != 0 {
		t.Errorf("сервис вызван %d раз для слишком большого тела", userService.createCallCount)
	}
	if !t.Failed() {
		t.Logf("Получен HTTP %d; сервис создания не вызван", response.Code)
	}
}

// TestCreateUserRejectsRepeatedContentTypeHeader проверяет однозначность заголовка типа содержимого.
func TestCreateUserRejectsRepeatedContentTypeHeader(t *testing.T) {
	t.Log("Проверяется отклонение запроса с двумя заголовками Content-Type")
	userService := &userServiceStub{}
	router := mux.NewRouter()
	CreateUserHandler(userService).RegisterRoutes(router)
	request := httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader(`{"name":"Анна","email":"anna@example.com"}`))
	request.Header.Add("Content-Type", "application/json")
	request.Header.Add("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("HTTP-статус = %d, ожидался %d", response.Code, http.StatusUnsupportedMediaType)
	}
	if userService.createCallCount != 0 {
		t.Errorf("сервис вызван %d раз при повторяющемся Content-Type", userService.createCallCount)
	}
	if !t.Failed() {
		t.Logf("Получен HTTP %d; сервис создания не вызван", response.Code)
	}
}

// TestUserIDMustBePositiveInteger проверяет формат ID в пути запроса.
func TestUserIDMustBePositiveInteger(t *testing.T) {
	for _, userID := range []string{"0", "-1", "+1", "abc"} {
		t.Run(userID, func(t *testing.T) {
			t.Logf("Проверяется отклонение недопустимого идентификатора %q", userID)
			userService := &userServiceStub{}
			router := mux.NewRouter()
			CreateUserHandler(userService).RegisterRoutes(router)
			request := httptest.NewRequest(http.MethodGet, "/api/users/"+userID, nil)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("HTTP-статус = %d, ожидался %d", response.Code, http.StatusBadRequest)
			}
			if userService.getUserCallCount != 0 {
				t.Errorf("сервис вызван для некорректного ID %q", userID)
			}
			if !t.Failed() {
				t.Logf("Получен HTTP %d; сервис получения не вызван", response.Code)
			}
		})
	}
}
