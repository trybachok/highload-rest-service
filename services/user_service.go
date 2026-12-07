package services

import (
	"context"
	"errors"
	"fmt"

	"highload-rest-service/models"
	"highload-rest-service/repositories"
)

// DefaultUserPageLimit задаёт размер страницы списка без параметра limit.
const DefaultUserPageLimit = 50

const maxUserPageLimit = 100

var (
	ErrUserNotFound    = errors.New("пользователь не найден")
	ErrInvalidUserID   = errors.New("идентификатор пользователя должен быть положительным")
	ErrInvalidUserPage = fmt.Errorf("after_id должен быть неотрицательным целым числом, limit должен быть от 1 до %d", maxUserPageLimit)
)

// UserService описывает сценарии работы с пользователями, доступные HTTP-слою.
type UserService interface {
	// ListUsers возвращает страницу пользователей и курсор следующей страницы, если она есть.
	ListUsers(ctx context.Context, afterID, limit int) (users []models.User, nextAfterID int, err error)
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

func (service *userService) ListUsers(ctx context.Context, afterID, limit int) ([]models.User, int, error) {
	if afterID < 0 || limit < 1 || limit > maxUserPageLimit {
		return nil, 0, ErrInvalidUserPage
	}
	users, err := service.userRepository.ListUsers(ctx, afterID, limit+1)
	if err != nil {
		return nil, 0, err
	}
	service.auditService.LogUserAction(AuditActionListUsers, 0)
	if len(users) > limit {
		return users[:limit], users[limit-1].ID, nil
	}
	return users, 0, nil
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
