# Домашнее задание №2. Разработка и интеграция микросервиса на Go (vo_HW)

## Хранение пользователей

Сервис пользователей зависит от интерфейса `repositories.UserRepository`. SQLite-адаптер реализует этот интерфейс; чтобы заменить базу, нужно предоставить другую реализацию и выбрать её при сборке приложения в `main.go`.

Путь к файлу SQLite задаётся переменной `DB_PATH`. По умолчанию используется `data/users.sqlite`; в Docker Compose — `/data/users.sqlite`, расположенный в постоянном томе `users-data`.

## Запуск

```bash
docker compose up --build
```

Проверка доступности:

```bash
curl http://localhost:8080/health
```

Получение пользователя по ID:

```bash
curl http://localhost:8080/api/users/1
```

