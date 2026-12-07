package repositories_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"highload-rest-service/models"
	"highload-rest-service/repositories"
)

// TestSQLiteUserRepositoryPersistsUsers проверяет операции создания, чтения, обновления и удаления в SQLite.
func TestSQLiteUserRepositoryPersistsUsers(t *testing.T) {
	t.Log("Проверяются создание, чтение, список, обновление и удаление пользователя в SQLite")
	ctx := context.Background()
	databasePath := filepath.Join(t.TempDir(), "users.sqlite")
	repository, err := repositories.OpenSQLiteUserRepository(ctx, testSQLiteConfig(databasePath))
	if err != nil {
		t.Fatalf("не удалось открыть базу данных: %v", err)
	}
	defer repository.Close()

	createdUser, err := repository.CreateUser(ctx, models.User{
		Name:  "Анна Иванова",
		Email: "anna.ivanova@example.com",
	})
	if err != nil {
		t.Fatalf("не удалось создать пользователя: %v", err)
	}
	if createdUser.ID == 0 {
		t.Fatal("созданному пользователю не присвоен идентификатор")
	}
	t.Logf("Пользователь создан с ID %d", createdUser.ID)

	actualUser, err := repository.GetUserByID(ctx, createdUser.ID)
	if err != nil {
		t.Fatalf("не удалось получить пользователя: %v", err)
	}
	if actualUser != createdUser {
		t.Errorf("получен пользователь %+v, ожидался %+v", actualUser, createdUser)
	}
	if !t.Failed() {
		t.Logf("Пользователь прочитан по ID %d; данные совпали", createdUser.ID)
	}

	users, err := repository.ListUsers(ctx, 0, 50)
	if err != nil {
		t.Fatalf("не удалось получить список пользователей: %v", err)
	}
	if len(users) != 1 || users[0] != createdUser {
		t.Errorf("список пользователей = %+v, ожидался [%+v]", users, createdUser)
	}
	if !t.Failed() {
		t.Logf("Список содержит созданного пользователя; записей: %d", len(users))
	}

	updatedUserData := models.User{Name: "Анна Петрова", Email: "anna.petrova@example.com"}
	updatedUser, err := repository.UpdateUser(ctx, createdUser.ID, updatedUserData)
	if err != nil {
		t.Fatalf("не удалось обновить пользователя: %v", err)
	}
	updatedUserData.ID = createdUser.ID
	if updatedUser != updatedUserData {
		t.Errorf("обновлён пользователь %+v, ожидался %+v", updatedUser, updatedUserData)
	}
	if !t.Failed() {
		t.Logf("Данные пользователя с ID %d обновлены", updatedUser.ID)
	}

	if err := repository.DeleteUser(ctx, createdUser.ID); err != nil {
		t.Fatalf("не удалось удалить пользователя: %v", err)
	}
	_, err = repository.GetUserByID(ctx, createdUser.ID)
	if !errors.Is(err, models.ErrUserNotFound) {
		t.Errorf("ошибка получения удалённого пользователя = %v, ожидалась ErrUserNotFound", err)
	}
	if !t.Failed() {
		t.Logf("Пользователь с ID %d удалён и больше не находится", createdUser.ID)
	}
}

func TestSQLiteListUsersLimitsRowsAfterCursor(t *testing.T) {
	ctx := t.Context()
	repository, err := repositories.OpenSQLiteUserRepository(ctx, testSQLiteConfig(filepath.Join(t.TempDir(), "users.sqlite")))
	if err != nil {
		t.Fatal(err)
	}
	defer repository.Close()

	var createdUsers []models.User
	for range 4 {
		user, err := repository.CreateUser(ctx, models.User{Name: "Анна", Email: "anna@example.com"})
		if err != nil {
			t.Fatal(err)
		}
		createdUsers = append(createdUsers, user)
	}

	users, err := repository.ListUsers(ctx, createdUsers[0].ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 2 || users[0] != createdUsers[1] || users[1] != createdUsers[2] {
		t.Fatalf("получены пользователи %+v, ожидались %+v", users, createdUsers[1:3])
	}

	if _, err := repository.ListUsers(ctx, 0, -1); err == nil {
		t.Fatal("SQLite получает только положительный лимит")
	}
}

// TestSQLiteUserRepositoryPersistsDataAfterReopening проверяет сохранность записей после повторного открытия файла базы.
func TestSQLiteUserRepositoryPersistsDataAfterReopening(t *testing.T) {
	t.Log("Проверяется сохранность пользователя после закрытия и повторного открытия файла SQLite")
	ctx := context.Background()
	databasePath := filepath.Join(t.TempDir(), "users.sqlite")
	firstRepository, err := repositories.OpenSQLiteUserRepository(ctx, testSQLiteConfig(databasePath))
	if err != nil {
		t.Fatalf("не удалось открыть базу данных: %v", err)
	}

	want := models.User{Name: "Иван Сидоров", Email: "ivan.sidorov@example.com"}
	want, err = firstRepository.CreateUser(ctx, want)
	if err != nil {
		_ = firstRepository.Close()
		t.Fatalf("не удалось сохранить пользователя: %v", err)
	}
	if err := firstRepository.Close(); err != nil {
		t.Fatalf("не удалось закрыть базу данных: %v", err)
	}

	secondRepository, err := repositories.OpenSQLiteUserRepository(ctx, testSQLiteConfig(databasePath))
	if err != nil {
		t.Fatalf("не удалось повторно открыть базу данных: %v", err)
	}
	defer secondRepository.Close()

	got, err := secondRepository.GetUserByID(ctx, want.ID)
	if err != nil {
		t.Fatalf("не удалось прочитать сохранённого пользователя: %v", err)
	}
	if got != want {
		t.Errorf("после повторного открытия получен пользователь %+v, ожидался %+v", got, want)
	}
	if !t.Failed() {
		t.Logf("После повторного открытия прочитан пользователь ID=%d, имя=%q, email=%q", got.ID, got.Name, got.Email)
	}
}

func testSQLiteConfig(databasePath string) repositories.SQLiteConfig {
	return repositories.SQLiteConfig{
		Path:                    databasePath,
		BusyTimeoutMilliseconds: 5000,
		JournalMode:             "WAL",
		MaxOpenConnections:      8,
	}
}
