package services

import "highload-rest-service/models"

// UserService описывает операции с пользователями, которые вызывает HTTP-слой
type UserService interface {
	ListUsers() ([]models.User, error)
	GetUserByID(userID int) (models.User, error)
	CreateUser(user models.User) (models.User, error)
	UpdateUser(userID int, user models.User) (models.User, error)
	DeleteUser(userID int) error
}
