package crypto

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ioncode/gophkeeper/internal/domain"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

const (
	// DefaultOTPPeriod задаёт стандартный интервал жизни TOTP-кода в секундах.
	DefaultOTPPeriod = 30
	// DefaultOTPDigits задаёт стандартную длину TOTP-кода.
	DefaultOTPDigits = 6
	// ExtendedOTPDigits задаёт расширенную длину TOTP-кода.
	ExtendedOTPDigits = 8

	defaultOTPSkew  = 1
	labelPartsCount = 2
)

// OTPCodeResult содержит сгенерированный одноразовый пароль и оставшееся время его действия.
type OTPCodeResult struct {
	Code             string
	RemainingSeconds int
	Period           int
}

// GenerateTOTP вычисляет текущий одноразовый пароль и количество секунд до его смены.
func GenerateTOTP(cfg domain.OTPPayload, now time.Time) (OTPCodeResult, error) {
	secret := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(cfg.Secret), " ", ""))
	if secret == "" {
		return OTPCodeResult{}, fmt.Errorf("empty otp secret")
	}

	period := cfg.Period
	if period <= 0 {
		period = DefaultOTPPeriod
	}

	digits := otp.DigitsSix
	if cfg.Digits == ExtendedOTPDigits {
		digits = otp.DigitsEight
	}

	algo := otp.AlgorithmSHA1
	switch strings.ToUpper(cfg.Algorithm) {
	case "SHA256":
		algo = otp.AlgorithmSHA256
	case "SHA512":
		algo = otp.AlgorithmSHA512
	}

	code, err := totp.GenerateCodeCustom(secret, now.UTC(), totp.ValidateOpts{
		Period:    uint(period),
		Skew:      defaultOTPSkew,
		Digits:    digits,
		Algorithm: algo,
	})
	if err != nil {
		return OTPCodeResult{}, fmt.Errorf("generate totp code: %w", err)
	}

	elapsed := int(now.UTC().Unix()) % period
	remaining := period - elapsed

	return OTPCodeResult{
		Code:             code,
		RemainingSeconds: remaining,
		Period:           period,
	}, nil
}

// ParseOTPAuthURI разбирает стандартную ссылку вида otpauth://totp/Issuer:Account?secret=...
func ParseOTPAuthURI(rawURI string) (domain.OTPPayload, error) {
	u, err := url.Parse(strings.TrimSpace(rawURI))
	if err != nil {
		return domain.OTPPayload{}, fmt.Errorf("parse otpauth uri: %w", err)
	}
	if u.Scheme != "otpauth" || strings.ToLower(u.Host) != "totp" {
		return domain.OTPPayload{}, fmt.Errorf("unsupported otpauth uri type: %s://%s", u.Scheme, u.Host)
	}

	q := u.Query()
	secret := strings.TrimSpace(q.Get("secret"))
	if secret == "" {
		return domain.OTPPayload{}, fmt.Errorf("missing secret in otpauth uri")
	}

	label := strings.TrimPrefix(u.Path, "/")
	issuer := q.Get("issuer")
	account := label
	if parts := strings.SplitN(label, ":", labelPartsCount); len(parts) == labelPartsCount {
		if issuer == "" {
			issuer = parts[0]
		}
		account = parts[1]
	}

	digits := DefaultOTPDigits
	if d, err := strconv.Atoi(q.Get("digits")); err == nil && (d == DefaultOTPDigits || d == ExtendedOTPDigits) {
		digits = d
	}

	period := DefaultOTPPeriod
	if p, err := strconv.Atoi(q.Get("period")); err == nil && p > 0 {
		period = p
	}

	algo := strings.ToUpper(q.Get("algorithm"))
	if algo == "" {
		algo = "SHA1"
	}

	return domain.OTPPayload{
		Issuer:    issuer,
		Account:   account,
		Secret:    secret,
		Algorithm: algo,
		Digits:    digits,
		Period:    period,
	}, nil
}
