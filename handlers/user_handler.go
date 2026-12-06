package handlers

import "highload-rest-service/services"

// UserHandler adapts HTTP requests to user service operations.
// HTTP routes and request handling are added in the endpoint stage.
type UserHandler struct {
	users services.UserService
}

func NewUserHandler(users services.UserService) UserHandler {
	return UserHandler{users: users}
}
