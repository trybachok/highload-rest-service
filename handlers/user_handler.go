package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"highload-rest-service/services"

	"github.com/gorilla/mux"
)

// UserHandler преобразует HTTP-запросы в вызовы операций сервиса пользователей
type UserHandler struct {
	users services.UserService
}

func CreateUserHandler(users services.UserService) UserHandler {
	return UserHandler{users: users}
}

func (handler UserHandler) RegisterRoutes(router *mux.Router) {
	router.HandleFunc("/api/users/{id}", handler.getUserByID).Methods(http.MethodGet)
}

func (handler UserHandler) getUserByID(w http.ResponseWriter, r *http.Request) {
	userID, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil {
		http.Error(w, "идентификатор пользователя должен быть числом", http.StatusBadRequest)
		return
	}

	user, err := handler.users.GetUserByID(r.Context(), userID)
	if errors.Is(err, services.ErrInvalidUserID) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if errors.Is(err, services.ErrUserNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "не удалось получить пользователя", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(user); err != nil {
		http.Error(w, "не удалось сформировать ответ", http.StatusInternalServerError)
	}
}
