package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"highload-rest-service/models"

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

func (service *userServiceStub) ListUsers(context.Context) ([]models.User, error) {
	service.listCallCount++
	return service.users, nil
}

func (service *userServiceStub) GetUserByID(_ context.Context, userID int) (models.User, error) {
	service.getUserCallCount++
	user := service.user
	user.ID = userID
	return user, nil
}

// TestUserListRejectsUndocumentedQueryParameters проверяет отклонение параметров, отсутствующих в контракте.
func TestUserListRejectsUndocumentedQueryParameters(t *testing.T) {
	t.Log("Проверяется отклонение параметра запроса, которого нет в контракте")
	userService := &userServiceStub{}
	router := mux.NewRouter()
	CreateUserHandler(userService).RegisterRoutes(router)
	request := httptest.NewRequest(http.MethodGet, "/api/users?limit=10", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("HTTP-статус = %d, ожидался %d", response.Code, http.StatusBadRequest)
	}
	if userService.listCallCount != 0 {
		t.Errorf("сервис вызван %d раз для запроса с неизвестным параметром", userService.listCallCount)
	}
	if !t.Failed() {
		t.Logf("Получен HTTP %d; сервис списка не вызван", response.Code)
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
	}{
		{name: "неизвестный путь", method: http.MethodGet, path: "/api/unknown", wantStatus: http.StatusNotFound},
		{name: "неподдерживаемый метод", method: http.MethodPatch, path: "/api/users", wantStatus: http.StatusMethodNotAllowed},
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

// TestCreateUserRejectsInvalidRequest проверяет строгую проверку JSON, Content-Type и полей пользователя.
func TestCreateUserRejectsInvalidRequest(t *testing.T) {
	testCases := []struct {
		name           string
		contentType    string
		body           string
		wantHTTPStatus int
	}{
		{name: "неизвестное поле", contentType: "application/json", body: `{"name":"Анна","email":"anna@example.com","id":42}`, wantHTTPStatus: http.StatusBadRequest},
		{name: "повторяющееся поле", contentType: "application/json", body: `{"name":"Анна","name":"Елена","email":"anna@example.com"}`, wantHTTPStatus: http.StatusBadRequest},
		{name: "отсутствующее поле", contentType: "application/json", body: `{"name":"Анна"}`, wantHTTPStatus: http.StatusBadRequest},
		{name: "неверный тип поля", contentType: "application/json", body: `{"name":42,"email":"anna@example.com"}`, wantHTTPStatus: http.StatusBadRequest},
		{name: "пустое имя", contentType: "application/json", body: `{"name":"  ","email":"anna@example.com"}`, wantHTTPStatus: http.StatusBadRequest},
		{name: "имя короче двух символов", contentType: "application/json", body: `{"name":"А","email":"anna@example.com"}`, wantHTTPStatus: http.StatusBadRequest},
		{name: "имя длиннее ста символов", contentType: "application/json", body: `{"name":"` + strings.Repeat("а", 101) + `","email":"anna@example.com"}`, wantHTTPStatus: http.StatusBadRequest},
		{name: "неверный адрес электронной почты", contentType: "application/json", body: `{"name":"Анна","email":"не адрес"}`, wantHTTPStatus: http.StatusBadRequest},
		{name: "email короче минимальной длины формата", contentType: "application/json", body: `{"name":"Анна","email":"a@b.c"}`, wantHTTPStatus: http.StatusBadRequest},
		{name: "email длиннее ста символов", contentType: "application/json", body: `{"name":"Анна","email":"` + strings.Repeat("a", 89) + `@example.com"}`, wantHTTPStatus: http.StatusBadRequest},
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
			if !t.Failed() {
				t.Logf("Запрос отклонён с HTTP %d; сервис создания не вызван", response.Code)
			}
		})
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
