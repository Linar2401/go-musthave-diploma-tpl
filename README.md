# Gophermart — накопительная система лояльности

Реализация HTTP API накопительной системы лояльности «Гофермарт».

## Стек

- Go 1.25, `chi` для роутинга, `pgx/v5` для PostgreSQL.
- JWT-аутентификация (заголовок `Authorization: Bearer ...`), пароли — bcrypt.
- Фоновый воркер опрашивает внешнюю accrual-систему и обновляет статусы заказов.
- PostgreSQL запускается через Docker Compose.

## Структура

```
cmd/gophermart/   — точка входа сервиса
cmd/accrual/      — поставляемый бинарь accrual-системы (внешняя зависимость)
internal/config/  — флаги и переменные окружения
internal/auth/    — bcrypt, JWT, HTTP-middleware
internal/storage/ — PostgreSQL + миграции (идемпотентные)
internal/handlers/— HTTP-хендлеры API
internal/accrual/ — клиент к accrual-системе и фоновый воркер
internal/luhn/    — валидатор номера заказа
internal/domain/  — доменные типы
```

## Конфигурация

| Флаг | Переменная окружения      | Значение по умолчанию     | Описание                        |
|------|---------------------------|---------------------------|---------------------------------|
| `-a` | `RUN_ADDRESS`             | `:8080`                   | Адрес и порт HTTP-сервера       |
| `-d` | `DATABASE_URI`            | —                         | DSN PostgreSQL (обязательно)    |
| `-r` | `ACCRUAL_SYSTEM_ADDRESS`  | —                         | Базовый URL accrual-системы     |
| —    | `JWT_SECRET`              | `change-me-in-production` | Секрет для подписи JWT          |

## Запуск

1. Поднять PostgreSQL:

   ```powershell
   docker compose up -d
   ```

   DSN по умолчанию: `postgres://gophermart:gophermart@localhost:5432/gophermart?sslmode=disable`

2. Запустить accrual-систему (из поставки):

   ```powershell
   .\cmd\accrual\accrual_windows_amd64.exe -a :8090
   ```

3. Запустить сервис:

   ```powershell
   $env:DATABASE_URI = "postgres://gophermart:gophermart@localhost:5432/gophermart?sslmode=disable"
   $env:ACCRUAL_SYSTEM_ADDRESS = "http://localhost:8090"
   go run ./cmd/gophermart -a :8081
   ```

## Тесты

Юнит-тесты (без БД):

```powershell
go test ./...
```

Интеграционные тесты для пакета `internal/storage` запускаются на реальной
PostgreSQL. Поднятие БД через `docker compose up -d postgres`, затем:

```powershell
$env:TEST_DATABASE_URI = "postgres://gophermart:gophermart@localhost:5433/gophermart?sslmode=disable"
go test ./... -count=1 -cover
```

Покрытие по пакетам: `auth` 94%, `config` 95%, `handlers` 81%, `luhn` 100%,
`accrual` 80%, `storage` 77%.
