package services

import (
	"context"
	"errors"

	"highload-rest-service/models"
	"highload-rest-service/repositories"
)

var (
	ErrUserNotFound  = errors.New("пользователь не найден")
	ErrInvalidUserID = errors.New("идентификатор пользователя должен быть положительным")
)

// UserService описывает сценарии работы с пользователями, доступные HTTP-слою.
type UserService interface {
	// ListUsers возвращает список пользователей.
	ListUsers(ctx context.Context) ([]models.User, error)
	// GetUserByID возвращает пользователя с указанным идентификатором.
	GetUserByID(ctx context.Context, userID int) (models.User, error)
	// CreateUser проверяет данные и создаёт пользователя.
	CreateUser(ctx context.Context, user models.User) (models.User, error)
	// UpdateUser проверяет данные и обновляет пользователя.
	UpdateUser(ctx context.Context, userID int, user models.User) (models.User, error)
	// DeleteUser удаляет пользователя с указанным идентификатором.
	DeleteUser(ctx context.Context, userID int) error
}

type userService struct {
	userRepository repositories.UserRepository
}

// CreateUserService создаёт сервис, используя переданный репозиторий пользователей
func CreateUserService(userRepository repositories.UserRepository) UserService {
	return &userService{userRepository: userRepository}
}

func (service *userService) ListUsers(ctx context.Context) ([]models.User, error) {
	return service.userRepository.ListUsers(ctx)
}

func (service *userService) GetUserByID(ctx context.Context, userID int) (models.User, error) {
	if userID <= 0 {
		return models.User{}, ErrInvalidUserID
	}

	user, err := service.userRepository.GetUserByID(ctx, userID)
	if errors.Is(err, models.ErrUserNotFound) {
		return models.User{}, ErrUserNotFound
	}
	return user, err
}

func (service *userService) CreateUser(ctx context.Context, user models.User) (models.User, error) {
	if err := user.Validate(); err != nil {
		return models.User{}, err
	}

	return service.userRepository.CreateUser(ctx, user)
}

func (service *userService) UpdateUser(ctx context.Context, userID int, user models.User) (models.User, error) {
	if userID <= 0 {
		return models.User{}, ErrInvalidUserID
	}
	if err := user.Validate(); err != nil {
		return models.User{}, err
	}

	updatedUser, err := service.userRepository.UpdateUser(ctx, userID, user)
	if errors.Is(err, models.ErrUserNotFound) {
		return models.User{}, ErrUserNotFound
	}
	return updatedUser, err
}

func (service *userService) DeleteUser(ctx context.Context, userID int) error {
	if userID <= 0 {
		return ErrInvalidUserID
	}

	err := service.userRepository.DeleteUser(ctx, userID)
	if errors.Is(err, models.ErrUserNotFound) {
		return ErrUserNotFound
	}
	return err
}
