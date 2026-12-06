package services_test

import (
	"context"
	"testing"

	"highload-rest-service/models"
	"highload-rest-service/repositories"
	"highload-rest-service/services"
)

type userRepositoryStub struct {
	storedUser           models.User
	requestedUserID      int
	getUserByIDCallCount int
}

func (repository *userRepositoryStub) GetUserByID(_ context.Context, userID int) (models.User, error) {
	repository.requestedUserID = userID
	repository.getUserByIDCallCount++
	return repository.storedUser, nil
}

func (repository *userRepositoryStub) ListUsers(context.Context) ([]models.User, error) {
	return nil, nil
}
func (repository *userRepositoryStub) CreateUser(_ context.Context, user models.User) (models.User, error) {
	return user, nil
}
func (repository *userRepositoryStub) UpdateUser(_ context.Context, userID int, user models.User) (models.User, error) {
	return user, nil
}
func (repository *userRepositoryStub) DeleteUser(context.Context, int) error { return nil }

// TestGetUserByID проверяет получение пользователя по его идентификатору.
func TestGetUserByID(t *testing.T) {
	const expectedUserID = 42
	expectedUser := models.User{ID: expectedUserID, Name: "Анна Иванова", Email: "anna.ivanova@example.com"}
	userRepository := &userRepositoryStub{storedUser: expectedUser}
	var repositoryContract repositories.UserRepository = userRepository
	userService := services.CreateUserService(repositoryContract)

	actualUser, err := userService.GetUserByID(context.Background(), expectedUserID)
	if err != nil {
		t.Fatalf("ошибка получения пользователя по идентификатору: %v", err)
	}
	if actualUser != expectedUser {
		t.Errorf("получен пользователь %+v, ожидался %+v", actualUser, expectedUser)
	}
	if userRepository.getUserByIDCallCount != 1 {
		t.Errorf("число вызовов получения пользователя в хранилище: %d, ожидался 1 вызов",
			userRepository.getUserByIDCallCount)
	}
	if userRepository.requestedUserID != expectedUserID {
		t.Errorf("хранилище получило идентификатор %d, ожидался %d", userRepository.requestedUserID, expectedUserID)
	}
}
