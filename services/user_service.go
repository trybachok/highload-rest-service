package services

import "highload-rest-service/models"

// UserService defines user operations used by the HTTP layer.
// Implementations and persistence are added with the CRUD use cases.
type UserService interface {
	List() ([]models.User, error)
	Get(id int) (models.User, error)
	Create(user models.User) (models.User, error)
	Update(id int, user models.User) (models.User, error)
	Delete(id int) error
}
