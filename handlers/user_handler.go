package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"highload-rest-service/models"
	"highload-rest-service/services"
	"highload-rest-service/utils"

	"github.com/gorilla/mux"
)

const (
	maximumUserRequestBodyBytes = 1 << 20
	defaultUserPageLimit        = 50
)

// UserHandler преобразует HTTP-запросы в вызовы операций сервиса пользователей.
type UserHandler struct {
	users services.UserService
}

type userInput struct {
	Name  string
	Email string
}

type apiError struct {
	Message string `json:"message"`
}

func CreateUserHandler(users services.UserService) UserHandler {
	return UserHandler{users: users}
}

// RegisterRoutes подключает и возвращает маршруты API пользователей.
func (handler UserHandler) RegisterRoutes(router *mux.Router) []*mux.Route {
	userRoutes := []*mux.Route{
		router.HandleFunc("/api/users", handler.listUsers).Methods(http.MethodGet),
		router.HandleFunc("/api/users", handler.createUser).Methods(http.MethodPost),
		router.HandleFunc("/api/users/{id}", handler.getUserByID).Methods(http.MethodGet),
		router.HandleFunc("/api/users/{id}", handler.updateUser).Methods(http.MethodPut),
		router.HandleFunc("/api/users/{id}", handler.deleteUser).Methods(http.MethodDelete),
	}
	router.MethodNotAllowedHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", strings.Join(allowedMethods(router, r), ", "))
		writeAPIError(w, http.StatusMethodNotAllowed, "Метод запроса для этого пути не поддерживается.")
	})
	router.NotFoundHandler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeAPIError(w, http.StatusNotFound, "Запрошенный путь не найден.")
	})
	return userRoutes
}

func allowedMethods(router *mux.Router, request *http.Request) []string {
	probe := *request
	var allowed []string
	_ = router.Walk(func(route *mux.Route, _ *mux.Router, _ []*mux.Route) error {
		methods, _ := route.GetMethods()
		for _, method := range methods {
			probe.Method = method
			if route.Match(&probe, &mux.RouteMatch{}) {
				allowed = append(allowed, method)
			}
		}
		return nil
	})
	slices.Sort(allowed)
	return slices.Compact(allowed)
}

func (handler UserHandler) listUsers(w http.ResponseWriter, r *http.Request) {
	afterID, limit, err := parseUserPage(r.URL.RawQuery)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	users, nextAfterID, err := handler.users.ListUsers(r.Context(), afterID, limit)
	if err != nil {
		if errors.Is(err, services.ErrInvalidUserPage) {
			writeAPIError(w, http.StatusBadRequest, err.Error())
		} else {
			utils.RecordRequestError(r, "list_users", err)
			writeAPIError(w, http.StatusInternalServerError, "Не удалось получить список пользователей.")
		}
		return
	}
	if nextAfterID != 0 {
		w.Header().Set("Link", fmt.Sprintf(`</api/users?after_id=%d&limit=%d>; rel="next"`, nextAfterID, limit))
	}
	writeUserJSON(w, r, http.StatusOK, users)
}

func parseUserPage(rawQuery string) (afterID, limit int, err error) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return 0, 0, errors.New("Некорректная строка параметров запроса.")
	}
	limit = defaultUserPageLimit
	for name, values := range query {
		if (name != "after_id" && name != "limit") || len(values) != 1 {
			return 0, 0, errors.New("Допустимы только параметры after_id и limit без повторов.")
		}
		value, err := strconv.ParseUint(values[0], 10, strconv.IntSize-1)
		if err != nil {
			return 0, 0, fmt.Errorf("параметр %s должен быть неотрицательным целым числом", name)
		}
		if name == "limit" {
			limit = int(value)
		} else {
			afterID = int(value)
		}
	}
	return afterID, limit, nil
}

func (handler UserHandler) getUserByID(w http.ResponseWriter, r *http.Request) {
	if !rejectUnexpectedQueryParameters(w, r) {
		return
	}
	userID, ok := parseUserID(w, r)
	if !ok {
		return
	}

	user, err := handler.users.GetUserByID(r.Context(), userID)
	if err != nil {
		handleServiceError(w, r, "get_user", err)
		return
	}
	writeUserJSON(w, r, http.StatusOK, user)
}

func (handler UserHandler) createUser(w http.ResponseWriter, r *http.Request) {
	if !rejectUnexpectedQueryParameters(w, r) {
		return
	}
	user, ok := decodeUserInput(w, r)
	if !ok {
		return
	}

	createdUser, err := handler.users.CreateUser(r.Context(), user)
	if err != nil {
		handleServiceError(w, r, "create_user", err)
		return
	}
	w.Header().Set("Location", "/api/users/"+strconv.Itoa(createdUser.ID))
	writeUserJSON(w, r, http.StatusCreated, createdUser)
}

func (handler UserHandler) updateUser(w http.ResponseWriter, r *http.Request) {
	if !rejectUnexpectedQueryParameters(w, r) {
		return
	}
	userID, ok := parseUserID(w, r)
	if !ok {
		return
	}
	user, ok := decodeUserInput(w, r)
	if !ok {
		return
	}

	updatedUser, err := handler.users.UpdateUser(r.Context(), userID, user)
	if err != nil {
		handleServiceError(w, r, "update_user", err)
		return
	}
	writeUserJSON(w, r, http.StatusOK, updatedUser)
}

func (handler UserHandler) deleteUser(w http.ResponseWriter, r *http.Request) {
	if !rejectUnexpectedQueryParameters(w, r) {
		return
	}
	userID, ok := parseUserID(w, r)
	if !ok {
		return
	}
	if err := handler.users.DeleteUser(r.Context(), userID); err != nil {
		handleServiceError(w, r, "delete_user", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func rejectUnexpectedQueryParameters(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.RawQuery != "" {
		writeAPIError(w, http.StatusBadRequest, "Параметры запроса для этого API не предусмотрены.")
		return false
	}
	return true
}

func parseUserID(w http.ResponseWriter, r *http.Request) (int, bool) {
	rawUserID := mux.Vars(r)["id"]
	if rawUserID == "" || strings.Trim(rawUserID, "0123456789") != "" {
		writeAPIError(w, http.StatusBadRequest, "Параметр id должен быть положительным целым числом.")
		return 0, false
	}
	userID, err := strconv.Atoi(rawUserID)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "Параметр id выходит за допустимый диапазон.")
		return 0, false
	}
	if userID <= 0 {
		writeAPIError(w, http.StatusBadRequest, "Параметр id должен быть положительным целым числом.")
		return 0, false
	}
	return userID, true
}

func decodeUserInput(w http.ResponseWriter, r *http.Request) (models.User, bool) {
	bodyReader := http.MaxBytesReader(w, r.Body, maximumUserRequestBodyBytes)
	contentTypes := r.Header.Values("Content-Type")
	if len(contentTypes) != 1 {
		if err := bodyReader.Close(); err != nil {
			utils.RecordRequestError(r, "close_request_body", err)
			writeAPIError(w, http.StatusInternalServerError, "Не удалось закрыть тело запроса.")
			return models.User{}, false
		}
		writeAPIError(w, http.StatusUnsupportedMediaType, "Требуется ровно один заголовок Content-Type со значением application/json.")
		return models.User{}, false
	}
	mediaType, _, err := mime.ParseMediaType(contentTypes[0])
	if err != nil || mediaType != "application/json" {
		if err := bodyReader.Close(); err != nil {
			utils.RecordRequestError(r, "close_request_body", err)
			writeAPIError(w, http.StatusInternalServerError, "Не удалось закрыть тело запроса.")
			return models.User{}, false
		}
		writeAPIError(w, http.StatusUnsupportedMediaType, "Заголовок Content-Type должен быть application/json.")
		return models.User{}, false
	}

	body, readError := io.ReadAll(bodyReader)
	closeError := bodyReader.Close()
	if readError != nil || closeError != nil {
		err := errors.Join(readError, closeError)
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			writeAPIError(w, http.StatusRequestEntityTooLarge, "Размер тела запроса не должен превышать 1 МиБ.")
		} else if closeError != nil && readError == nil {
			utils.RecordRequestError(r, "close_request_body", closeError)
			writeAPIError(w, http.StatusInternalServerError, "Не удалось закрыть тело запроса.")
		} else {
			writeAPIError(w, http.StatusBadRequest, "Не удалось прочитать тело запроса.")
		}
		return models.User{}, false
	}

	input, err := decodeStrictUserInput(body)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return models.User{}, false
	}

	user := models.User{Name: input.Name, Email: input.Email}
	if err := user.Validate(); err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return models.User{}, false
	}
	return user, true
}

func decodeStrictUserInput(body []byte) (userInput, error) {
	if !utf8.Valid(body) {
		return userInput{}, errors.New("тело запроса содержит некорректную кодировку UTF-8")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	openingToken, err := decoder.Token()
	if err != nil || openingToken != json.Delim('{') {
		return userInput{}, errors.New("тело запроса должно быть JSON-объектом")
	}

	fields := make(map[string]json.RawMessage, 2)
	for decoder.More() {
		fieldToken, err := decoder.Token()
		if err != nil {
			return userInput{}, errors.New("некорректное тело JSON-запроса")
		}
		fieldName, ok := fieldToken.(string)
		if !ok {
			return userInput{}, errors.New("имена полей JSON должны быть строками")
		}
		if fieldName != "name" && fieldName != "email" {
			return userInput{}, errors.New("допустимы только поля name и email")
		}
		if _, exists := fields[fieldName]; exists {
			return userInput{}, errors.New("повторяющиеся поля в JSON-запросе запрещены")
		}
		var fieldValue json.RawMessage
		if err := decoder.Decode(&fieldValue); err != nil {
			return userInput{}, errors.New("Некорректное значение поля JSON.")
		}
		fields[fieldName] = fieldValue
	}
	if _, err := decoder.Token(); err != nil {
		return userInput{}, errors.New("Некорректное тело JSON-запроса.")
	}

	if _, exists := fields["name"]; !exists {
		return userInput{}, errors.New("Обязательное поле name отсутствует.")
	}
	if _, exists := fields["email"]; !exists {
		return userInput{}, errors.New("Обязательное поле email отсутствует.")
	}

	var input userInput
	if err := json.Unmarshal(fields["name"], &input.Name); err != nil {
		return userInput{}, errors.New("поле name должно быть строкой")
	}
	if err := json.Unmarshal(fields["email"], &input.Email); err != nil {
		return userInput{}, errors.New("поле email должно быть строкой")
	}
	if strings.TrimSpace(input.Name) == "" {
		return userInput{}, models.ErrInvalidUser
	}
	if strings.TrimSpace(input.Email) == "" {
		return userInput{}, models.ErrInvalidUser
	}

	var trailingValue json.RawMessage
	if err := decoder.Decode(&trailingValue); err != io.EOF {
		return userInput{}, errors.New("после JSON-объекта не должно быть дополнительных данных")
	}
	return input, nil
}

func handleServiceError(w http.ResponseWriter, r *http.Request, operation string, err error) {
	switch {
	case errors.Is(err, services.ErrInvalidUserID), errors.Is(err, models.ErrInvalidUser), errors.Is(err, models.ErrInvalidEmail):
		writeAPIError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, services.ErrUserNotFound):
		writeAPIError(w, http.StatusNotFound, err.Error())
	default:
		utils.RecordRequestError(r, operation, err)
		writeAPIError(w, http.StatusInternalServerError, "Внутренняя ошибка сервера.")
	}
}

func writeAPIError(w http.ResponseWriter, statusCode int, message string) {
	_ = writeJSON(w, statusCode, apiError{Message: message})
}

func writeUserJSON(w http.ResponseWriter, r *http.Request, statusCode int, value any) {
	if err := writeJSON(w, statusCode, value); err != nil {
		utils.RecordRequestError(r, "encode_response", err)
		writeAPIError(w, http.StatusInternalServerError, "Не удалось сформировать ответ.")
	}
}

func writeJSON(w http.ResponseWriter, statusCode int, value any) error {
	responseBody, err := json.Marshal(value)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_, _ = w.Write(append(responseBody, '\n'))
	return nil
}
