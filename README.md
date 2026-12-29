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