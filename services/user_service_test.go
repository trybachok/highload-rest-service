package services_test

import (
	"context"
	"errors"
	"testing"

	"highload-rest-service/models"
	"highload-rest-service/repositories"
	"highload-rest-service/services"
)

type userRepositoryStub struct {
	storedUser           models.User
	requestedUserID      int
	getUserByIDCallCount int
	users                map[int]models.User
	createUserError      error
	createUserCallCount  int
}

func (repository *userRepositoryStub) GetUserByID(_ context.Context, userID int) (models.User, error) {
	repository.requestedUserID = userID
	repository.getUserByIDCallCount++
	if user, exists := repository.users[userID]; exists {
		return user, nil
	}
	return repository.storedUser, nil
}

func (repository *userRepositoryStub) ListUsers(context.Context) ([]models.User, error) {
	return nil, nil
}
func (repository *userRepositoryStub) CreateUser(_ context.Context, user models.User) (models.User, error) {
	repository.createUserCallCount++
	if repository.createUserError != nil {
		return models.User{}, repository.createUserError
	}
	if repository.users == nil {
		repository.users = make(map[int]models.User)
	}
	user.ID = 42
	repository.users[user.ID] = user
	return user, nil
}
func (repository *userRepositoryStub) UpdateUser(_ context.Context, userID int, user models.User) (models.User, error) {
	return user, nil
}
func (repository *userRepositoryStub) DeleteUser(context.Context, int) error { return nil }

// TestGetUserByID проверяет получение пользователя по его идентификатору
func TestGetUserByID(t *testing.T) {
	t.Log("Проверяется получение пользователя через сервис по заданному ID")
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
	t.Logf("Пользователь с ID %d получен из хранилища", actualUser.ID)
}

// TestCreateUser проверяет передачу корректных данных в хранилище и возврат созданного пользователя
func TestCreateUser(t *testing.T) {
	t.Log("Проверяется создание пользователя и последующее получение его данных через сервис")
	userToCreate := models.User{Name: "Анна Иванова", Email: "anna.ivanova@example.com"}
	userRepository := &userRepositoryStub{}
	userService := services.CreateUserService(userRepository)

	createdUser, err := userService.CreateUser(context.Background(), userToCreate)
	if err != nil {
		t.Fatalf("ошибка создания пользователя: %v", err)
	}
	if createdUser.ID <= 0 {
		t.Fatalf("созданному пользователю присвоен некорректный идентификатор: %d", createdUser.ID)
	}

	actualUser, err := userService.GetUserByID(context.Background(), createdUser.ID)
	if err != nil {
		t.Fatalf("ошибка получения созданного пользователя по идентификатору %d: %v", createdUser.ID, err)
	}
	expectedUser := userToCreate
	expectedUser.ID = createdUser.ID
	if actualUser != expectedUser {
		t.Errorf("получен пользователь %+v, ожидался %+v", actualUser, expectedUser)
	}
	if userRepository.createUserCallCount != 1 {
		t.Errorf("число вызовов сохранения пользователя: %d, ожидался 1 вызов", userRepository.createUserCallCount)
	}
	if userRepository.getUserByIDCallCount != 1 {
		t.Errorf("число вызовов получения созданного пользователя: %d, ожидался 1 вызов", userRepository.getUserByIDCallCount)
	}
	t.Logf("Пользователь создан и получен повторно: ID=%d, имя=%q, email=%q", actualUser.ID, actualUser.Name, actualUser.Email)
}

// TestCreateUserRejectsInvalidUser проверяет, что некорректный пользователь не передаётся в хранилище
func TestCreateUserRejectsInvalidUser(t *testing.T) {
	t.Log("Проверяется, что сервис отклоняет некорректные данные до вызова хранилища")
	testCases := []struct {
		name          string
		userToCreate  models.User
		expectedError error
	}{
		{
			name:          "имя короче минимальной длины",
			userToCreate:  models.User{Name: "А", Email: "anna@example.com"},
			expectedError: models.ErrInvalidUser,
		},
		{
			name:          "неверный адрес электронной почты",
			userToCreate:  models.User{Name: "Анна", Email: "не адрес"},
			expectedError: models.ErrInvalidEmail,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			userRepository := &userRepositoryStub{}
			userService := services.CreateUserService(userRepository)

			_, err := userService.CreateUser(context.Background(), testCase.userToCreate)
			if !errors.Is(err, testCase.expectedError) {
				t.Fatalf("ошибка создания пользователя = %v, ожидалась %v", err, testCase.expectedError)
			}
			if userRepository.createUserCallCount != 0 {
				t.Errorf("хранилище вызвано %d раз для некорректного пользователя", userRepository.createUserCallCount)
			}
			t.Logf("Некорректные данные отклонены ожидаемой ошибкой: %v", err)
		})
	}
}

// TestCreateUserReturnsRepositoryError проверяет передачу ошибки сохранения вызывающему коду.
func TestCreateUserReturnsRepositoryError(t *testing.T) {
	t.Log("Проверяется возврат вызывающему коду ошибки хранилища при создании пользователя")
	expectedError := errors.New("ошибка сохранения пользователя")
	userRepository := &userRepositoryStub{createUserError: expectedError}
	userService := services.CreateUserService(userRepository)
	userToCreate := models.User{Name: "Анна Иванова", Email: "anna.ivanova@example.com"}

	_, err := userService.CreateUser(context.Background(), userToCreate)
	if !errors.Is(err, expectedError) {
		t.Fatalf("ошибка создания пользователя = %v, ожидалась ошибка хранилища %v", err, expectedError)
	}
	if userRepository.createUserCallCount != 1 {
		t.Errorf("число вызовов сохранения пользователя: %d, ожидался 1 вызов", userRepository.createUserCallCount)
	}
	t.Logf("Ошибка репозитория возвращена вызывающему коду: %v", err)
}
