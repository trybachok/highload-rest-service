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
	auditService   AuditService
}

// CreateUserService создаёт сервис пользователей с хранилищем и сервисом аудита.
func CreateUserService(userRepository repositories.UserRepository, auditService AuditService) UserService {
	return &userService{
		userRepository: userRepository,
		auditService:   auditService,
	}
}

func (service *userService) ListUsers(ctx context.Context) ([]models.User, error) {
	users, err := service.userRepository.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	service.auditService.LogUserAction(AuditActionListUsers, 0)
	return users, nil
}

func (service *userService) GetUserByID(ctx context.Context, userID int) (models.User, error) {
	if userID <= 0 {
		return models.User{}, ErrInvalidUserID
	}

	user, err := service.userRepository.GetUserByID(ctx, userID)
	if errors.Is(err, models.ErrUserNotFound) {
		return models.User{}, ErrUserNotFound
	}
	if err == nil {
		service.auditService.LogUserAction(AuditActionGetUser, userID)
	}
	return user, err
}

func (service *userService) CreateUser(ctx context.Context, user models.User) (models.User, error) {
	if err := user.Validate(); err != nil {
		return models.User{}, err
	}

	createdUser, err := service.userRepository.CreateUser(ctx, user)
	if err != nil {
		return models.User{}, err
	}
	service.auditService.LogUserAction(AuditActionCreateUser, createdUser.ID)
	return createdUser, nil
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
	if err == nil {
		service.auditService.LogUserAction(AuditActionUpdateUser, updatedUser.ID)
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
	if err == nil {
		service.auditService.LogUserAction(AuditActionDeleteUser, userID)
	}
	return err
}
