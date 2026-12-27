// Package crypto реализует клиентское Zero-Knowledge шифрование (Argon2id + AES-256-GCM) и генерацию OTP.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/hkdf"
)

const (
	// SaltSize определяет размер криптографической соли в байтах.
	SaltSize = 16
	// KeySize определяет размер производных ключей AES-256 и AuthKey в байтах.
	KeySize = 32

	argonTime    uint32 = 2
	argonMemory  uint32 = 64 * 1024
	argonThreads uint8  = 4
)

// DerivedKeys содержит разделённые ключи аутентификации и локального шифрования.
type DerivedKeys struct {
	AuthKey []byte
	EncKey  []byte
}

// GenerateSalt создаёт случайную криптографическую соль заданной длины.
func GenerateSalt() ([]byte, error) {
	salt := make([]byte, SaltSize)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, fmt.Errorf("generate random salt: %w", err)
	}
	return salt, nil
}

// DeriveKeys выводит из мастер-пароля и соли пару независимых ключей:
// AuthKey (передаётся на сервер) и EncKey (остаётся исключительно в памяти клиента).
func DeriveKeys(masterPassword string, salt []byte) (DerivedKeys, error) {
	if masterPassword == "" {
		return DerivedKeys{}, errors.New("master password cannot be empty")
	}
	if len(salt) < SaltSize {
		return DerivedKeys{}, errors.New("salt is too short")
	}

	masterSecret := argon2.IDKey([]byte(masterPassword), salt, argonTime, argonMemory, argonThreads, KeySize)

	authReader := hkdf.New(sha256.New, masterSecret, salt, []byte("gophkeeper-auth-v1"))
	authKey := make([]byte, KeySize)
	if _, err := io.ReadFull(authReader, authKey); err != nil {
		return DerivedKeys{}, fmt.Errorf("derive auth key: %w", err)
	}

	encReader := hkdf.New(sha256.New, masterSecret, salt, []byte("gophkeeper-enc-v1"))
	encKey := make([]byte, KeySize)
	if _, err := io.ReadFull(encReader, encKey); err != nil {
		return DerivedKeys{}, fmt.Errorf("derive encryption key: %w", err)
	}

	clear(masterSecret)
	return DerivedKeys{
		AuthKey: authKey,
		EncKey:  encKey,
	}, nil
}

// Encrypt шифрует открытые данные алгоритмом AES-256-GCM с добавлением случайного nonce в начало шифротекста.
func Encrypt(encKey, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(encKey)
	if err != nil {
		return nil, fmt.Errorf("create aes cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create gcm mode: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("generate nonce: %w", err)
	}

	return gcm.Seal(nonce, nonce, plaintext, nil), nil
}

// Decrypt расшифровывает шифротекст, созданный функцией Encrypt, и проверяет его целостность.
func Decrypt(encKey, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(encKey)
	if err != nil {
		return nil, fmt.Errorf("create aes cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create gcm mode: %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, errors.New("ciphertext is too short")
	}

	nonce, encrypted := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, encrypted, nil)
	if err != nil {
		return nil, fmt.Errorf("decrypt data: %w", err)
	}

	return plaintext, nil
}
