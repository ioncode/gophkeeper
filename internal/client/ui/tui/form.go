package tui

import (
	"strings"

	"github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/ioncode/gophkeeper/internal/client/crypto"
	syncclient "github.com/ioncode/gophkeeper/internal/client/sync"
	"github.com/ioncode/gophkeeper/internal/domain"
)

const (
	formRowType  = 0
	formRowTitle = 1
	maxFormRows  = 7
)

type formFieldSpec struct {
	label  string
	secret bool
}

func fieldsForType(t domain.ItemType) []formFieldSpec {
	switch t {
	case domain.ItemTypeCredential:
		return []formFieldSpec{
			{label: "Логин: "},
			{label: "Пароль: ", secret: true},
			{label: "URL: "},
			{label: "Метаинформация: "},
		}
	case domain.ItemTypeText:
		return []formFieldSpec{
			{label: "Текст: "},
			{label: "Метаинформация: "},
		}
	case domain.ItemTypeCard:
		return []formFieldSpec{
			{label: "Номер карты: "},
			{label: "Держатель карты: "},
			{label: "Срок действия (MM/YY): "},
			{label: "CVV: ", secret: true},
			{label: "Метаинформация: "},
		}
	case domain.ItemTypeOTP:
		return []formFieldSpec{
			{label: "OTP Secret или otpauth://: "},
			{label: "Метаинформация: "},
		}
	default:
		return nil
	}
}

func totalRowsForType(t domain.ItemType) int {
	return len(fieldsForType(t)) + 2
}

func fillFormFromItem(item syncclient.DecryptedItem) [maxFormRows]string {
	var inputs [maxFormRows]string
	inputs[formRowTitle] = item.Title

	switch item.Type {
	case domain.ItemTypeCredential:
		var p domain.CredentialPayload
		_ = json.Unmarshal(item.Payload, &p)
		inputs[2] = p.Login
		inputs[3] = p.Password
		inputs[4] = p.URL
		inputs[5] = item.Meta
	case domain.ItemTypeText:
		var p domain.TextPayload
		_ = json.Unmarshal(item.Payload, &p)
		inputs[2] = p.Content
		inputs[3] = item.Meta
	case domain.ItemTypeCard:
		var p domain.CardPayload
		_ = json.Unmarshal(item.Payload, &p)
		inputs[2] = p.Number
		inputs[3] = p.HolderName
		inputs[4] = p.Expiry
		inputs[5] = p.CVV
		inputs[6] = item.Meta
	case domain.ItemTypeOTP:
		var p domain.OTPPayload
		_ = json.Unmarshal(item.Payload, &p)
		inputs[2] = p.Secret
		inputs[3] = item.Meta
	}
	return inputs
}

func saveCreateForm(mgr *syncclient.VaultManager, editID uuid.UUID, itemType domain.ItemType, inputs [maxFormRows]string) error {
	title := strings.TrimSpace(inputs[formRowTitle])
	if title == "" {
		return &formValidationError{msg: "название записи обязательно"}
	}

	switch itemType {
	case domain.ItemTypeCredential:
		_, err := mgr.SaveStructured(editID, domain.ItemTypeCredential, title, domain.CredentialPayload{
			Login:    strings.TrimSpace(inputs[2]),
			Password: inputs[3],
			URL:      strings.TrimSpace(inputs[4]),
		}, strings.TrimSpace(inputs[5]))
		return err

	case domain.ItemTypeText:
		_, err := mgr.SaveStructured(editID, domain.ItemTypeText, title, domain.TextPayload{
			Content: inputs[2],
		}, strings.TrimSpace(inputs[3]))
		return err

	case domain.ItemTypeCard:
		_, err := mgr.SaveStructured(editID, domain.ItemTypeCard, title, domain.CardPayload{
			Number:     strings.TrimSpace(inputs[2]),
			HolderName: strings.TrimSpace(inputs[3]),
			Expiry:     strings.TrimSpace(inputs[4]),
			CVV:        strings.TrimSpace(inputs[5]),
		}, strings.TrimSpace(inputs[6]))
		return err

	case domain.ItemTypeOTP:
		rawSecret := strings.TrimSpace(inputs[2])
		var (
			otpCfg domain.OTPPayload
			err    error
		)
		if strings.HasPrefix(rawSecret, "otpauth://") {
			otpCfg, err = crypto.ParseOTPAuthURI(rawSecret)
		} else {
			otpCfg = domain.OTPPayload{
				Issuer: title,
				Secret: rawSecret,
				Digits: crypto.DefaultOTPDigits,
				Period: crypto.DefaultOTPPeriod,
			}
		}
		if err != nil {
			return err
		}
		_, err = mgr.SaveStructured(editID, domain.ItemTypeOTP, title, otpCfg, strings.TrimSpace(inputs[3]))
		return err
	}

	return nil
}

type formValidationError struct {
	msg string
}

// Error возвращает текст ошибки валидации формы.
func (e *formValidationError) Error() string {
	return e.msg
}
