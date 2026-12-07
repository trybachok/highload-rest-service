package services_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"highload-rest-service/models"
	"highload-rest-service/repositories"
	"highload-rest-service/services"
)

type userRepositoryStub struct {
	usersToList          []models.User
	listUsersError       error
	listAfterID          int
	listLimit            int
	storedUser           models.User
	requestedUserID      int
	getUserByIDCallCount int
	getUserByIDError     error
	users                map[int]models.User
	createUserError      error
	createUserCallCount  int
	updateUserError      error
	deleteUserError      error
}

type noOpAuditService struct{}

func (noOpAuditService) LogUserAction(string, int) {}

type recordingAuditService struct {
	events []auditEvent
}

func (service *recordingAuditService) LogUserAction(action string, userID int) {
	service.events = append(service.events, auditEvent{action: action, userID: userID})
}

func createUserServiceForTest(userRepository repositories.UserRepository) services.UserService {
	return services.CreateUserService(userRepository, noOpAuditService{})
}

func (repository *userRepositoryStub) GetUserByID(_ context.Context, userID int) (models.User, error) {
	repository.requestedUserID = userID
	repository.getUserByIDCallCount++
	if repository.getUserByIDError != nil {
		return models.User{}, repository.getUserByIDError
	}
	if user, exists := repository.users[userID]; exists {
		return user, nil
	}
	if repository.users != nil {
		return models.User{}, models.ErrUserNotFound
	}
	return repository.storedUser, nil
}

func (repository *userRepositoryStub) ListUsers(_ context.Context, afterID, limit int) ([]models.User, error) {
	repository.listAfterID = afterID
	repository.listLimit = limit
	return repository.usersToList, repository.listUsersError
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
	if repository.updateUserError != nil {
		return models.User{}, repository.updateUserError
	}
	if _, exists := repository.users[userID]; !exists {
		return models.User{}, models.ErrUserNotFound
	}
	user.ID = userID
	repository.users[userID] = user
	return user, nil
}
func (repository *userRepositoryStub) DeleteUser(_ context.Context, userID int) error {
	if repository.deleteUserError != nil {
		return repository.deleteUserError
	}
	if _, exists := repository.users[userID]; !exists {
		return models.ErrUserNotFound
	}
	delete(repository.users, userID)
	return nil
}

// TestListUsers проверяет успешное получение списка пользователей через сервис.
func TestListUsers(t *testing.T) {
	t.Log("Проверяется получение последней страницы пользователей через сервис")
	expectedUsers := []models.User{
		{ID: 1, Name: "Анна Иванова", Email: "anna.ivanova@example.com"},
		{ID: 2, Name: "Иван Петров", Email: "ivan.petrov@example.com"},
	}
	userService := createUserServiceForTest(&userRepositoryStub{usersToList: expectedUsers})

	actualUsers, nextAfterID, err := userService.ListUsers(context.Background(), 0, 2)
	if err != nil {
		t.Fatalf("ошибка получения списка пользователей: %v", err)
	}
	if len(actualUsers) != len(expectedUsers) {
		t.Fatalf("получено пользователей: %d, ожидалось: %d", len(actualUsers), len(expectedUsers))
	}
	if nextAfterID != 0 {
		t.Fatalf("на последней странице курсор = %d, ожидался 0", nextAfterID)
	}
	for index, expectedUser := range expectedUsers {
		if actualUsers[index] != expectedUser {
			t.Fatalf("пользователь с индексом %d = %+v, ожидался %+v", index, actualUsers[index], expectedUser)
		}
	}
	t.Logf("Сервис вернул %d пользователей; ID: %d, %d", len(actualUsers), actualUsers[0].ID, actualUsers[1].ID)
}

func TestListUsersReturnsNextCursor(t *testing.T) {
	repository := &userRepositoryStub{usersToList: []models.User{{ID: 8}, {ID: 10}}}
	userService := createUserServiceForTest(repository)

	users, nextAfterID, err := userService.ListUsers(t.Context(), 7, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0].ID != 8 || nextAfterID != 8 {
		t.Fatalf("страница = %+v, курсор = %d, ожидались ID 8 и курсор 8", users, nextAfterID)
	}
	if repository.listAfterID != 7 || repository.listLimit != 2 {
		t.Fatalf("репозиторий получил курсор %d и лимит %d, ожидались 7 и 2",
			repository.listAfterID, repository.listLimit)
	}
}

func TestListUsersRejectsInvalidLimitBeforeQuery(t *testing.T) {
	repository := &userRepositoryStub{}
	userService := createUserServiceForTest(repository)

	for _, limit := range []int{0, -1, 101} {
		_, _, err := userService.ListUsers(t.Context(), 0, limit)
		if !errors.Is(err, services.ErrInvalidUserPage) || repository.listLimit != 0 {
			t.Fatalf("для лимита %d ожидалась ошибка валидации без запроса к хранилищу", limit)
		}
	}
}

// TestListUsersReturnsRepositoryError проверяет возврат ошибки хранилища при получении списка.
func TestListUsersReturnsRepositoryError(t *testing.T) {
	t.Log("Проверяется возврат вызывающему коду ошибки хранилища при получении списка пользователей")
	expectedError := errors.New("ошибка чтения списка пользователей")
	userService := createUserServiceForTest(&userRepositoryStub{listUsersError: expectedError})

	_, _, err := userService.ListUsers(context.Background(), 0, 50)
	if !errors.Is(err, expectedError) {
		t.Fatalf("ошибка получения списка пользователей = %v, ожидалась ошибка хранилища %v", err, expectedError)
	}
	t.Logf("Ошибка хранилища возвращена вызывающему коду: %v", err)
}

// TestUserServiceLogsSuccessfulCrudActions проверяет аудит успешных операций со списком пользователей.
func TestUserServiceLogsSuccessfulCrudActions(t *testing.T) {
	t.Log("Проверяется запись событий аудита после успешного выполнения всех CRUD-операций")
	const existingUserID = 41
	userRepository := &userRepositoryStub{
		usersToList: []models.User{{ID: existingUserID, Name: "Анна Иванова", Email: "anna.ivanova@example.com"}},
		users: map[int]models.User{
			existingUserID: {ID: existingUserID, Name: "Анна Иванова", Email: "anna.ivanova@example.com"},
		},
	}
	auditRecorder := &recordingAuditService{}
	userService := services.CreateUserService(userRepository, auditRecorder)

	if _, _, err := userService.ListUsers(context.Background(), 0, 50); err != nil {
		t.Fatalf("ошибка получения списка пользователей: %v", err)
	}
	if _, err := userService.GetUserByID(context.Background(), existingUserID); err != nil {
		t.Fatalf("ошибка получения пользователя с ID %d: %v", existingUserID, err)
	}
	createdUser, err := userService.CreateUser(context.Background(), models.User{
		Name:  "Иван Петров",
		Email: "ivan.petrov@example.com",
	})
	if err != nil {
		t.Fatalf("ошибка создания пользователя: %v", err)
	}
	if _, err := userService.UpdateUser(context.Background(), existingUserID, models.User{
		Name:  "Анна Петрова",
		Email: "anna.petrova@example.com",
	}); err != nil {
		t.Fatalf("ошибка обновления пользователя с ID %d: %v", existingUserID, err)
	}
	if err := userService.DeleteUser(context.Background(), createdUser.ID); err != nil {
		t.Fatalf("ошибка удаления пользователя с ID %d: %v", createdUser.ID, err)
	}

	expectedEvents := []auditEvent{
		{action: services.AuditActionListUsers, userID: 0},
		{action: services.AuditActionGetUser, userID: existingUserID},
		{action: services.AuditActionCreateUser, userID: createdUser.ID},
		{action: services.AuditActionUpdateUser, userID: existingUserID},
		{action: services.AuditActionDeleteUser, userID: createdUser.ID},
	}
	if len(auditRecorder.events) != len(expectedEvents) {
		t.Fatalf("записано событий аудита: %d, ожидалось: %d (%+v)", len(auditRecorder.events), len(expectedEvents), expectedEvents)
	}
	for index, expectedEvent := range expectedEvents {
		if actualEvent := auditRecorder.events[index]; actualEvent != expectedEvent {
			t.Fatalf("событие аудита с индексом %d = %+v, ожидалось %+v", index, actualEvent, expectedEvent)
		}
	}
	t.Logf("Записаны ожидаемые события: LIST, GET, CREATE, UPDATE и DELETE; ID созданного пользователя: %d", createdUser.ID)
}

// TestUserServiceDoesNotLogFailedCrudActions проверяет, что неуспешные CRUD-операции не попадают в аудит.
func TestUserServiceDoesNotLogFailedCrudActions(t *testing.T) {
	t.Log("Проверяется отсутствие событий аудита при ошибках всех CRUD-операций")
	validUser := models.User{Name: "Анна Иванова", Email: "anna.ivanova@example.com"}
	storageError := errors.New("ошибка хранилища")
	testCases := []struct {
		name       string
		repository *userRepositoryStub
		perform    func(services.UserService) error
	}{
		{
			name:       "ошибка получения списка",
			repository: &userRepositoryStub{listUsersError: storageError},
			perform: func(userService services.UserService) error {
				_, _, err := userService.ListUsers(context.Background(), 0, 50)
				return err
			},
		},
		{
			name:       "ошибка получения пользователя",
			repository: &userRepositoryStub{getUserByIDError: storageError},
			perform: func(userService services.UserService) error {
				_, err := userService.GetUserByID(context.Background(), 42)
				return err
			},
		},
		{
			name:       "пользователь не найден при чтении",
			repository: &userRepositoryStub{users: map[int]models.User{}},
			perform: func(userService services.UserService) error {
				_, err := userService.GetUserByID(context.Background(), 42)
				return err
			},
		},
		{
			name:       "некорректные данные создания",
			repository: &userRepositoryStub{},
			perform: func(userService services.UserService) error {
				_, err := userService.CreateUser(context.Background(), models.User{Name: "А", Email: validUser.Email})
				return err
			},
		},
		{
			name:       "ошибка создания в хранилище",
			repository: &userRepositoryStub{createUserError: storageError},
			perform: func(userService services.UserService) error {
				_, err := userService.CreateUser(context.Background(), validUser)
				return err
			},
		},
		{
			name:       "некорректный ID обновления",
			repository: &userRepositoryStub{},
			perform: func(userService services.UserService) error {
				_, err := userService.UpdateUser(context.Background(), 0, validUser)
				return err
			},
		},
		{
			name: "некорректные данные обновления",
			repository: &userRepositoryStub{users: map[int]models.User{
				42: {ID: 42, Name: validUser.Name, Email: validUser.Email},
			}},
			perform: func(userService services.UserService) error {
				_, err := userService.UpdateUser(context.Background(), 42, models.User{Name: "А", Email: validUser.Email})
				return err
			},
		},
		{
			name:       "пользователь не найден при обновлении",
			repository: &userRepositoryStub{users: map[int]models.User{}},
			perform: func(userService services.UserService) error {
				_, err := userService.UpdateUser(context.Background(), 42, validUser)
				return err
			},
		},
		{
			name: "ошибка обновления в хранилище",
			repository: &userRepositoryStub{
				users: map[int]models.User{
					42: {ID: 42, Name: validUser.Name, Email: validUser.Email},
				},
				updateUserError: storageError,
			},
			perform: func(userService services.UserService) error {
				_, err := userService.UpdateUser(context.Background(), 42, validUser)
				return err
			},
		},
		{
			name:       "некорректный ID удаления",
			repository: &userRepositoryStub{},
			perform: func(userService services.UserService) error {
				return userService.DeleteUser(context.Background(), 0)
			},
		},
		{
			name:       "пользователь не найден при удалении",
			repository: &userRepositoryStub{users: map[int]models.User{}},
			perform: func(userService services.UserService) error {
				return userService.DeleteUser(context.Background(), 42)
			},
		},
		{
			name: "ошибка удаления в хранилище",
			repository: &userRepositoryStub{
				users: map[int]models.User{
					42: {ID: 42, Name: validUser.Name, Email: validUser.Email},
				},
				deleteUserError: storageError,
			},
			perform: func(userService services.UserService) error {
				return userService.DeleteUser(context.Background(), 42)
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			auditRecorder := &recordingAuditService{}
			userService := services.CreateUserService(testCase.repository, auditRecorder)
			err := testCase.perform(userService)
			if err == nil {
				t.Fatal("операция завершилась без ожидаемой ошибки")
			}
			if len(auditRecorder.events) != 0 {
				t.Fatalf("при ошибке записаны события аудита: %+v", auditRecorder.events)
			}
			t.Logf("Операция завершилась ошибкой %q; событий аудита нет", err)
		})
	}
}

// TestGetUserByID проверяет получение пользователя по его идентификатору
func TestGetUserByID(t *testing.T) {
	t.Log("Проверяется получение пользователя через сервис по заданному ID")
	const expectedUserID = 42
	expectedUser := models.User{ID: expectedUserID, Name: "Анна Иванова", Email: "anna.ivanova@example.com"}
	userRepository := &userRepositoryStub{storedUser: expectedUser}
	var repositoryContract repositories.UserRepository = userRepository
	userService := createUserServiceForTest(repositoryContract)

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

// TestGetUserByIDRejectsInvalidID проверяет отказ сервиса для нулевого и отрицательного ID.
func TestGetUserByIDRejectsInvalidID(t *testing.T) {
	t.Log("Проверяется отклонение нулевого и отрицательного ID при получении пользователя")
	for _, userID := range []int{0, -1} {
		t.Run(fmt.Sprintf("ID_%d", userID), func(t *testing.T) {
			userService := createUserServiceForTest(&userRepositoryStub{})
			_, err := userService.GetUserByID(context.Background(), userID)
			if !errors.Is(err, services.ErrInvalidUserID) {
				t.Fatalf("ошибка получения пользователя = %v, ожидалась ErrInvalidUserID", err)
			}
			t.Logf("ID %d отклонён ожидаемой ошибкой: %v", userID, err)
		})
	}
}

// TestGetUserByIDReturnsNotFound проверяет преобразование ошибки отсутствующего пользователя.
func TestGetUserByIDReturnsNotFound(t *testing.T) {
	t.Log("Проверяется, что сервис сообщает об отсутствии пользователя")
	userService := createUserServiceForTest(&userRepositoryStub{users: map[int]models.User{}})

	_, err := userService.GetUserByID(context.Background(), 42)
	if !errors.Is(err, services.ErrUserNotFound) {
		t.Fatalf("ошибка получения пользователя = %v, ожидалась ErrUserNotFound", err)
	}
	t.Logf("Сервис вернул ошибку отсутствующего пользователя: %v", err)
}

// TestGetUserByIDReturnsRepositoryError проверяет возврат ошибки хранилища вызывающему коду.
func TestGetUserByIDReturnsRepositoryError(t *testing.T) {
	t.Log("Проверяется возврат вызывающему коду ошибки хранилища при получении пользователя")
	expectedError := errors.New("ошибка чтения пользователя")
	userService := createUserServiceForTest(&userRepositoryStub{getUserByIDError: expectedError})

	_, err := userService.GetUserByID(context.Background(), 42)
	if !errors.Is(err, expectedError) {
		t.Fatalf("ошибка получения пользователя = %v, ожидалась ошибка хранилища %v", err, expectedError)
	}
	t.Logf("Ошибка хранилища возвращена вызывающему коду: %v", err)
}

// TestCreateUser проверяет передачу корректных данных в хранилище и возврат созданного пользователя
func TestCreateUser(t *testing.T) {
	t.Log("Проверяется создание пользователя и последующее получение его данных через сервис")
	userToCreate := models.User{Name: "Анна Иванова", Email: "anna.ivanova@example.com"}
	userRepository := &userRepositoryStub{}
	userService := createUserServiceForTest(userRepository)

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
			userService := createUserServiceForTest(userRepository)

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
	userService := createUserServiceForTest(userRepository)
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

// TestUpdateUser проверяет обновление пользователя и чтение изменённых данных через сервис.
func TestUpdateUser(t *testing.T) {
	t.Log("Проверяется обновление пользователя и последующее получение изменённых данных через сервис")
	const userID = 42
	userToUpdate := models.User{Name: "Анна Петрова", Email: "anna.petrova@example.com"}
	userRepository := &userRepositoryStub{
		users: map[int]models.User{
			userID: {ID: userID, Name: "Анна Иванова", Email: "anna.ivanova@example.com"},
		},
	}
	userService := createUserServiceForTest(userRepository)

	updatedUser, err := userService.UpdateUser(context.Background(), userID, userToUpdate)
	if err != nil {
		t.Fatalf("ошибка обновления пользователя с ID %d: %v", userID, err)
	}
	expectedUser := userToUpdate
	expectedUser.ID = userID
	if updatedUser != expectedUser {
		t.Fatalf("сервис вернул пользователя %+v, ожидался %+v", updatedUser, expectedUser)
	}
	actualUser, err := userService.GetUserByID(context.Background(), userID)
	if err != nil {
		t.Fatalf("ошибка получения обновлённого пользователя с ID %d: %v", userID, err)
	}
	if actualUser != expectedUser {
		t.Fatalf("получен пользователь %+v, ожидался %+v", actualUser, expectedUser)
	}
	t.Logf("Пользователь обновлён и прочитан через сервис: ID=%d, имя=%q, email=%q", actualUser.ID, actualUser.Name, actualUser.Email)
}

// TestUpdateUserRejectsInvalidInput проверяет отказ при некорректном ID или данных пользователя.
func TestUpdateUserRejectsInvalidInput(t *testing.T) {
	t.Log("Проверяется отклонение некорректного ID и данных пользователя при обновлении")
	testCases := []struct {
		name          string
		userID        int
		userToUpdate  models.User
		expectedError error
	}{
		{
			name:          "нулевой ID",
			userID:        0,
			userToUpdate:  models.User{Name: "Анна Петрова", Email: "anna.petrova@example.com"},
			expectedError: services.ErrInvalidUserID,
		},
		{
			name:          "имя короче минимальной длины",
			userID:        42,
			userToUpdate:  models.User{Name: "А", Email: "anna.petrova@example.com"},
			expectedError: models.ErrInvalidUser,
		},
		{
			name:          "неверный адрес электронной почты",
			userID:        42,
			userToUpdate:  models.User{Name: "Анна Петрова", Email: "не адрес"},
			expectedError: models.ErrInvalidEmail,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			userService := createUserServiceForTest(&userRepositoryStub{})
			_, err := userService.UpdateUser(context.Background(), testCase.userID, testCase.userToUpdate)
			if !errors.Is(err, testCase.expectedError) {
				t.Fatalf("ошибка обновления пользователя = %v, ожидалась %v", err, testCase.expectedError)
			}
			t.Logf("Обновление отклонено ожидаемой ошибкой: %v", err)
		})
	}
}

// TestUpdateUserReturnsNotFound проверяет ошибку сервиса при обновлении отсутствующего пользователя.
func TestUpdateUserReturnsNotFound(t *testing.T) {
	t.Log("Проверяется ответ сервиса при обновлении пользователя, которого нет в хранилище")
	userService := createUserServiceForTest(&userRepositoryStub{users: map[int]models.User{}})
	userToUpdate := models.User{Name: "Анна Петрова", Email: "anna.petrova@example.com"}

	_, err := userService.UpdateUser(context.Background(), 42, userToUpdate)
	if !errors.Is(err, services.ErrUserNotFound) {
		t.Fatalf("ошибка обновления пользователя = %v, ожидалась ErrUserNotFound", err)
	}
	t.Logf("Сервис вернул ошибку отсутствующего пользователя: %v", err)
}

// TestUpdateUserReturnsRepositoryError проверяет возврат ошибки хранилища при обновлении.
func TestUpdateUserReturnsRepositoryError(t *testing.T) {
	t.Log("Проверяется возврат вызывающему коду ошибки хранилища при обновлении пользователя")
	expectedError := errors.New("ошибка обновления пользователя в хранилище")
	userRepository := &userRepositoryStub{
		users: map[int]models.User{
			42: {ID: 42, Name: "Анна Иванова", Email: "anna.ivanova@example.com"},
		},
		updateUserError: expectedError,
	}
	userService := createUserServiceForTest(userRepository)
	userToUpdate := models.User{Name: "Анна Петрова", Email: "anna.petrova@example.com"}

	_, err := userService.UpdateUser(context.Background(), 42, userToUpdate)
	if !errors.Is(err, expectedError) {
		t.Fatalf("ошибка обновления пользователя = %v, ожидалась ошибка хранилища %v", err, expectedError)
	}
	t.Logf("Ошибка хранилища возвращена вызывающему коду: %v", err)
}

// TestDeleteUser проверяет удаление пользователя и подтверждает его отсутствие через сервис.
func TestDeleteUser(t *testing.T) {
	t.Log("Проверяется удаление пользователя и последующее получение ошибки отсутствия через сервис")
	const userID = 42
	userRepository := &userRepositoryStub{
		users: map[int]models.User{
			userID: {ID: userID, Name: "Анна Иванова", Email: "anna.ivanova@example.com"},
		},
	}
	userService := createUserServiceForTest(userRepository)

	if err := userService.DeleteUser(context.Background(), userID); err != nil {
		t.Fatalf("ошибка удаления пользователя с ID %d: %v", userID, err)
	}
	_, err := userService.GetUserByID(context.Background(), userID)
	if !errors.Is(err, services.ErrUserNotFound) {
		t.Fatalf("ошибка получения удалённого пользователя = %v, ожидалась ErrUserNotFound", err)
	}
	t.Logf("Пользователь с ID %d удалён; сервис возвращает ErrUserNotFound", userID)
}

// TestDeleteUserRejectsInvalidID проверяет отказ при удалении по некорректному ID.
func TestDeleteUserRejectsInvalidID(t *testing.T) {
	t.Log("Проверяется отклонение нулевого и отрицательного ID при удалении")
	for _, userID := range []int{0, -1} {
		t.Run(fmt.Sprintf("ID_%d", userID), func(t *testing.T) {
			userService := createUserServiceForTest(&userRepositoryStub{})
			err := userService.DeleteUser(context.Background(), userID)
			if !errors.Is(err, services.ErrInvalidUserID) {
				t.Fatalf("ошибка удаления пользователя = %v, ожидалась ErrInvalidUserID", err)
			}
			t.Logf("ID %d отклонён ожидаемой ошибкой: %v", userID, err)
		})
	}
}

// TestDeleteUserReturnsNotFound проверяет ошибку сервиса при удалении отсутствующего пользователя.
func TestDeleteUserReturnsNotFound(t *testing.T) {
	t.Log("Проверяется ответ сервиса при удалении пользователя, которого нет в хранилище")
	userService := createUserServiceForTest(&userRepositoryStub{users: map[int]models.User{}})

	err := userService.DeleteUser(context.Background(), 42)
	if !errors.Is(err, services.ErrUserNotFound) {
		t.Fatalf("ошибка удаления пользователя = %v, ожидалась ErrUserNotFound", err)
	}
	t.Logf("Сервис вернул ошибку отсутствующего пользователя: %v", err)
}

// TestDeleteUserReturnsRepositoryError проверяет возврат ошибки хранилища при удалении.
func TestDeleteUserReturnsRepositoryError(t *testing.T) {
	t.Log("Проверяется возврат вызывающему коду ошибки хранилища при удалении пользователя")
	expectedError := errors.New("ошибка удаления пользователя в хранилище")
	userRepository := &userRepositoryStub{
		users: map[int]models.User{
			42: {ID: 42, Name: "Анна Иванова", Email: "anna.ivanova@example.com"},
		},
		deleteUserError: expectedError,
	}
	userService := createUserServiceForTest(userRepository)

	err := userService.DeleteUser(context.Background(), 42)
	if !errors.Is(err, expectedError) {
		t.Fatalf("ошибка удаления пользователя = %v, ожидалась ошибка хранилища %v", err, expectedError)
	}
	t.Logf("Ошибка хранилища возвращена вызывающему коду: %v", err)
}
