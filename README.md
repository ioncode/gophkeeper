# GophKeeper

Клиент-серверная система для безопасного хранения, синхронизации и офлайн-доступа к паролям, текстовым заметкам, банковским картам, одноразовым паролям (TOTP) и произвольным бинарным файлам.

## Архитектура и модель безопасности (Zero-Knowledge)

1. **Криптография на стороне клиента (`Argon2id` + `HKDF-SHA256` + `AES-256-GCM`)**:
   - Из мастер-пароля и криптографической соли пользователя выводятся два независимых 256-битных ключа:
     - `AuthKey` — передаётся на сервер при регистрации/входе и хэшируется через `bcrypt`.
     - `EncKey` — остаётся исключительно в оперативной памяти клиента.
   - Сервер хранит только зашифрованные `BYTEA`-блобы и не имеет технической возможности расшифровать данные пользователя.
2. **Транспорт и API**:
   - Бинарный **gRPC** с TLS 1.3 (поддержка готовых сертификатов или автогенерации в памяти) и потоковой передачей бинарных файлов чанками по 64 КБ (`UploadBlob` / `DownloadBlob`) с проверкой целостности `SHA-256`.
   - **REST / OpenAPI (Swagger UI)** через `grpc-gateway` (`/swagger/`, `/healthz`).
3. **Офлайн-режим и дельта-синхронизация**:
   - Локальный персистентный кэш на базе `bbolt` (`~/.gophkeeper/vault.db`, права доступа `0600`).
   - Транзакционная дельта-синхронизация с монотонным курсором версий и отслеживанием ревизии каждой записи (`v1`, `v2`, ...).

## Поддерживаемые типы секретов

- **Логины и пароли (`[PASS]`)**: логин, пароль, URL, произвольная метаинформация.
- **Текстовые данные (`[TEXT]`)**: заметки, ключи восстановления и метаинформация.
- **Банковские карты (`[CARD]`)**: номер карты, держатель, срок действия, CVV, метаинформация.
- **Одноразовые пароли (`[OTP ]`)**: генератор кодов по RFC 6238 (TOTP) с живым таймером обновления и импортом `otpauth://totp/...` URI.
- **Бинарные файлы (`[FILE]`)**: шифрование и потоковая передача произвольных файлов.

## Конфигурация

### Сервер (`cmd/server`)

Настраивается через переменные окружения с префиксом `GK_` или флаги командной строки (приоритет у флагов):

| Переменная окружения | Флаг CLI | По умолчанию | Обязательно | Описание |
| :--- | :--- | :--- | :---: | :--- |
| `GK_GRPC_ADDR` | `--grpc-addr` | `:3200` | Нет | Адрес и порт запуска gRPC-сервера |
| `GK_HTTP_ADDR` | `--http-addr` | `:8080` | Нет | Адрес и порт запуска HTTP/Swagger шлюза |
| `GK_DATABASE_DSN` | `-d` | — | **Да** | DSN подключения к PostgreSQL |
| `GK_JWT_SECRET` | `--jwt-secret` | — | **Да** | Секретный ключ подписи JWT-токенов |
| `GK_TOKEN_TTL` | `--token-ttl` | `24h` | Нет | Время жизни сессионного JWT-токена |
| `GK_MAX_BLOB_MB` | `--max-blob-mb` | `25` | Нет | Максимальный размер бинарного файла в МБ (`1..100`) |
| `GK_ENABLE_TLS` | `-s` | `true` | Нет | Включить TLS 1.3 шифрование |
| `GK_TLS_CERT` | `--tls-cert` | `""` | Нет | Путь к TLS-сертификату (пусто = автогенерация в памяти) |
| `GK_TLS_KEY` | `--tls-key` | `""` | Нет | Путь к приватному ключу TLS |

### Клиент (`cmd/client`)

| Переменная окружения | Флаг CLI | По умолчанию | Описание |
| :--- | :--- | :--- | :--- |
| `GK_SERVER_ADDR` | `--server` | `localhost:3200` | Адрес gRPC-сервера |
| `GK_DB_PATH` | `--db` | `~/.gophkeeper/vault.db` | Путь к локальной зашифрованной базе `bbolt` |
| `GK_ENABLE_TLS` | `--tls` | `true` | Использовать TLS 1.3 соединение при подключении к серверу |
| `GK_SKIP_TLS_VERIFY` | `--insecure-tls` | `false` | Отключить проверку TLS-сертификата сервера (только для локальной отладки) |
| `GK_CA_CERT` | `--ca-cert` | `""` | Путь к корневому/самоподписанному CA-сертификату сервера (PEM) |

## Быстрый старт

### 1. Запуск PostgreSQL и сервера

```bash
docker compose up -d --wait

export GK_DATABASE_DSN="postgres://gophkeeper:gophkeeper_secret@localhost:5432/gophkeeper?sslmode=disable"
export GK_JWT_SECRET="change_me_to_strong_secret"
export GK_ENABLE_TLS="false"

go run ./cmd/server
```

После запуска Swagger UI доступен по адресу `http://localhost:8080/swagger/`.

### 2. Использование CLI и интерактивного TUI клиента

```bash
# Сборка клиента
go build -o gophkeeper ./cmd/client

# Регистрация и вход
./gophkeeper register -l alice -p "MasterPassword2026"
./gophkeeper login -l alice -p "MasterPassword2026"

# Работа с бинарными файлами и OTP из командной строки
./gophkeeper add-file -t "backup" -f ./secret.bin -m "архив" -p "MasterPassword2026"
./gophkeeper list -p "MasterPassword2026"
./gophkeeper get-file --id <UUID> -o ./restored.bin -p "MasterPassword2026"
./gophkeeper otp -t "GitHub" -p "MasterPassword2026"

# Запуск интерактивного TUI-интерфейса (по умолчанию без подкоманд)
./gophkeeper
```

## Тестирование, линтер и сборка релизов

```bash
# Запуск кастомного статического анализатора (standard passes + staticcheck + godoccheck)
make lint

# Запуск юнит- и интеграционных тестов (testcontainers) с проверкой покрытия (>= 70%)
make cover

# Кросс-компиляция клиента под Linux, macOS (amd64/arm64) и Windows с метаданными сборки
make build-all VERSION=v1.0.0
```

## Кодогенерация gRPC и OpenAPI

Контракты API описаны в `api/proto/gophkeeper.proto` и генерируются с использованием `API_HYBRID` (совместимость Opaque API с `grpc-gateway`).

1. Установите `protoc` (версии `v29+` / `v37+`) и зафиксированные версии Go-плагинов:
   ```bash
   make install-tools
   ```
   Устанавливаемые плагины:
   - `protoc-gen-go` (`v1.36.12`)
   - `protoc-gen-go-grpc` (`v1.6.2`)
   - `protoc-gen-grpc-gateway` (`v2.35.0`)
   - `protoc-gen-openapiv2` (`v2.35.0`)

2. Перегенерируйте Go-код и Swagger-спецификацию (`api/openapi/gophkeeper.swagger.json`):
   ```bash
   make generate
   ```
