package repositories

import (
	"context"

	"highload-rest-service/models"
)

// UserRepository описывает операции хранения пользователей независимо от типа базы данных.
type UserRepository interface {
	// ListUsers возвращает до limit пользователей с идентификатором больше afterID по возрастанию.
	ListUsers(ctx context.Context, afterID, limit int) ([]models.User, error)
	// GetUserByID находит пользователя по идентификатору.
	GetUserByID(ctx context.Context, userID int) (models.User, error)
	// CreateUser сохраняет нового пользователя.
	CreateUser(ctx context.Context, user models.User) (models.User, error)
	// UpdateUser заменяет данные пользователя с указанным идентификатором.
	UpdateUser(ctx context.Context, userID int, user models.User) (models.User, error)
	// DeleteUser удаляет пользователя с указанным идентификатором.
	DeleteUser(ctx context.Context, userID int) error
}
