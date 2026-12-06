package handlers

import "highload-rest-service/services"

// UserHandler преобразует HTTP-запросы в вызовы операций сервиса пользователей
type UserHandler struct {
	users services.UserService
}

func NewUserHandler(users services.UserService) UserHandler {
	return UserHandler{users: users}
}
