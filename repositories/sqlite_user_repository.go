package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"

	"highload-rest-service/models"

	_ "modernc.org/sqlite"
)

// SQLiteUserRepository хранит пользователей в локальном файле SQLite.
type SQLiteUserRepository struct {
	database *sql.DB
}

// SQLiteConfig содержит параметры подключения к файлу SQLite.
type SQLiteConfig struct {
	Path                    string
	BusyTimeoutMilliseconds int
	JournalMode             string
	MaxOpenConnections      int
}

// OpenSQLiteUserRepository открывает файл базы данных и подготавливает таблицу пользователей.
func OpenSQLiteUserRepository(ctx context.Context, config SQLiteConfig) (*SQLiteUserRepository, error) {
	if config.Path == "" {
		return nil, errors.New("путь к файлу базы данных не задан")
	}
	if config.BusyTimeoutMilliseconds < 0 {
		return nil, errors.New("тайм-аут ожидания базы данных не может быть отрицательным")
	}
	if config.JournalMode == "" {
		return nil, errors.New("режим журнала базы данных не задан")
	}
	if config.MaxOpenConnections <= 0 {
		return nil, errors.New("максимальное число соединений должно быть положительным")
	}

	absolutePath, err := filepath.Abs(config.Path)
	if err != nil {
		return nil, fmt.Errorf("не удалось определить путь к базе данных: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(absolutePath), 0o750); err != nil {
		return nil, fmt.Errorf("не удалось создать каталог базы данных: %w", err)
	}

	databaseURL := url.URL{
		Scheme: "file",
		Path:   filepath.ToSlash(absolutePath),
		RawQuery: url.Values{
			"_busy_timeout": {strconv.Itoa(config.BusyTimeoutMilliseconds)},
			"_journal_mode": {config.JournalMode},
		}.Encode(),
	}
	database, err := sql.Open("sqlite", databaseURL.String())
	if err != nil {
		return nil, fmt.Errorf("не удалось открыть базу данных SQLite: %w", err)
	}
	database.SetMaxOpenConns(config.MaxOpenConnections)
	database.SetMaxIdleConns(config.MaxOpenConnections)

	repository := &SQLiteUserRepository{database: database}
	if err := database.PingContext(ctx); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("не удалось подключиться к базе данных SQLite: %w", err)
	}
	if err := repository.createUsersTable(ctx); err != nil {
		_ = database.Close()
		return nil, err
	}

	return repository, nil
}

func (repository *SQLiteUserRepository) createUsersTable(ctx context.Context) error {
	const createUsersTable = `
		CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			email TEXT NOT NULL
		)`
	if _, err := repository.database.ExecContext(ctx, createUsersTable); err != nil {
		return fmt.Errorf("не удалось создать таблицу пользователей: %w", err)
	}
	return nil
}

// CheckReady проверяет, что SQLite может прочитать таблицу пользователей.
func (repository *SQLiteUserRepository) CheckReady(ctx context.Context) error {
	var hasUsers bool
	return repository.database.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM users)").Scan(&hasUsers)
}

// ListUsers возвращает до limit пользователей с идентификатором больше afterID по возрастанию.
func (repository *SQLiteUserRepository) ListUsers(ctx context.Context, afterID, limit int) ([]models.User, error) {
	if limit <= 0 {
		return nil, errors.New("предел числа строк должен быть положительным")
	}
	rows, err := repository.database.QueryContext(ctx,
		"SELECT id, name, email FROM users WHERE id > ? ORDER BY id LIMIT ?", afterID, limit)
	if err != nil {
		return nil, fmt.Errorf("не удалось получить список пользователей: %w", err)
	}
	defer rows.Close()

	users := make([]models.User, 0)
	for rows.Next() {
		var user models.User
		if err := rows.Scan(&user.ID, &user.Name, &user.Email); err != nil {
			return nil, fmt.Errorf("не удалось прочитать данные пользователя: %w", err)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ошибка при чтении списка пользователей: %w", err)
	}

	return users, nil
}

// GetUserByID возвращает пользователя с указанным идентификатором.
func (repository *SQLiteUserRepository) GetUserByID(ctx context.Context, userID int) (models.User, error) {
	var user models.User
	err := repository.database.QueryRowContext(ctx,
		"SELECT id, name, email FROM users WHERE id = ?", userID).
		Scan(&user.ID, &user.Name, &user.Email)
	if errors.Is(err, sql.ErrNoRows) {
		return models.User{}, models.ErrUserNotFound
	}
	if err != nil {
		return models.User{}, fmt.Errorf("не удалось получить пользователя: %w", err)
	}

	return user, nil
}

// CreateUser сохраняет пользователя и возвращает запись с присвоенным идентификатором.
func (repository *SQLiteUserRepository) CreateUser(ctx context.Context, user models.User) (models.User, error) {
	result, err := repository.database.ExecContext(ctx,
		"INSERT INTO users (name, email) VALUES (?, ?)", user.Name, user.Email)
	if err != nil {
		return models.User{}, fmt.Errorf("не удалось сохранить пользователя: %w", err)
	}

	userID, err := result.LastInsertId()
	if err != nil {
		return models.User{}, fmt.Errorf("не удалось получить идентификатор пользователя: %w", err)
	}
	user.ID = int(userID)
	return user, nil
}

// UpdateUser заменяет имя и адрес электронной почты пользователя.
func (repository *SQLiteUserRepository) UpdateUser(ctx context.Context, userID int, user models.User) (models.User, error) {
	result, err := repository.database.ExecContext(ctx,
		"UPDATE users SET name = ?, email = ? WHERE id = ?", user.Name, user.Email, userID)
	if err != nil {
		return models.User{}, fmt.Errorf("не удалось обновить пользователя: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return models.User{}, fmt.Errorf("не удалось проверить обновление пользователя: %w", err)
	}
	if rowsAffected == 0 {
		return models.User{}, models.ErrUserNotFound
	}

	user.ID = userID
	return user, nil
}

// DeleteUser удаляет пользователя с указанным идентификатором.
func (repository *SQLiteUserRepository) DeleteUser(ctx context.Context, userID int) error {
	result, err := repository.database.ExecContext(ctx,
		"DELETE FROM users WHERE id = ?", userID)
	if err != nil {
		return fmt.Errorf("не удалось удалить пользователя: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("не удалось проверить удаление пользователя: %w", err)
	}
	if rowsAffected == 0 {
		return models.ErrUserNotFound
	}

	return nil
}

// Close закрывает пул соединений с базой данных.
func (repository *SQLiteUserRepository) Close() error {
	if err := repository.database.Close(); err != nil {
		return fmt.Errorf("не удалось закрыть базу данных SQLite: %w", err)
	}
	return nil
}

var _ UserRepository = (*SQLiteUserRepository)(nil)
