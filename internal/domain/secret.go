// Package domain содержит базовые сущности, типы секретов и ошибки предметной области GophKeeper.
package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// ItemType задает категорию хранимых приватных данных.
type ItemType uint8

const (
	// ItemTypeCredential представляет пару логин/пароль.
	ItemTypeCredential ItemType = 1
	// ItemTypeText представляет произвольные текстовые данные.
	ItemTypeText ItemType = 2
	// ItemTypeBinary представляет произвольные бинарные данные.
	ItemTypeBinary ItemType = 3
	// ItemTypeCard представляет данные банковской карты.
	ItemTypeCard ItemType = 4
	// ItemTypeOTP представляет одноразовый пароль (TOTP/HOTP).
	ItemTypeOTP ItemType = 5
)

var (
	// ErrUserAlreadyExists возвращается при попытке регистрации занятого логина.
	ErrUserAlreadyExists = errors.New("user already exists")
	// ErrInvalidCredentials возвращается при неверном логине или ключе аутентификации.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrItemNotFound возвращается, если запись или бинарный объект не найдены.
	ErrItemNotFound = errors.New("vault item not found")
	// ErrBlobTooLarge возвращается при превышении максимально допустимого размера файла.
	ErrBlobTooLarge = errors.New("binary blob exceeds maximum allowed size")
	// ErrChecksumMismatch возвращается при несовпадении контрольной суммы SHA-256 бинарных данных.
	ErrChecksumMismatch = errors.New("blob checksum mismatch")
)

// User описывает учетную запись пользователя на сервере.
type User struct {
	ID        uuid.UUID
	Login     string
	AuthHash  string
	KDFSalt   []byte
	CreatedAt time.Time
}

// EncryptedItem представляет запись хранилища в зашифрованном виде на сервере и в локальном кэше.
type EncryptedItem struct {
	ID               uuid.UUID
	UserID           uuid.UUID `json:"-"`
	Type             ItemType
	TitleEncrypted   []byte
	PayloadEncrypted []byte
	MetaEncrypted    []byte
	Version          int64
	Revision         int32
	IsDeleted        bool
	UpdatedAt        time.Time
}

// BlobInfo содержит метаданные зашифрованного бинарного объекта.
type BlobInfo struct {
	ItemID         uuid.UUID
	ChecksumSHA256 []byte
	SizeBytes      int64
}

// CredentialPayload описывает расшифрованное содержимое пары логин/пароль (шифруется на клиенте).
type CredentialPayload struct {
	Login    string `json:"login"`
	Password string `json:"password"`
	URL      string `json:"url,omitempty"`
}

// TextPayload описывает расшифрованную текстовую заметку.
type TextPayload struct {
	Content string `json:"content"`
}

// CardPayload описывает расшифрованные реквизиты банковской карты.
type CardPayload struct {
	Number     string `json:"number"`
	HolderName string `json:"holder_name"`
	Expiry     string `json:"expiry"`
	CVV        string `json:"cvv"`
}

// OTPPayload описывает расшифрованные параметры генерации одноразовых паролей (RFC 6238 / 4226).
type OTPPayload struct {
	Issuer    string `json:"issuer"`
	Account   string `json:"account"`
	Secret    string `json:"secret"`
	Algorithm string `json:"algorithm"`
	Digits    int    `json:"digits"`
	Period    int    `json:"period"`
}
