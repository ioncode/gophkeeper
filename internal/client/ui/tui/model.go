package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/ioncode/gophkeeper/internal/client/crypto"
	syncclient "github.com/ioncode/gophkeeper/internal/client/sync"
	"github.com/ioncode/gophkeeper/internal/domain"
)

const (
	otpTickInterval = time.Second

	authFieldLogin    = 0
	authFieldPassword = 1
	authFieldsCount   = 2
)

type tickMsg time.Time

// Model хранит состояние терминального интерфейса GophKeeper.
type Model struct {
	mgr       *syncclient.VaultManager
	screen    screenState
	isRegMode bool

	authInputs [authFieldsCount]string
	authFocus  int

	items      []syncclient.DecryptedItem
	cursor     int
	selected   syncclient.DecryptedItem
	otpPreview string
	otpRemain  int
	otpPeriod  int

	editID       uuid.UUID
	createType   domain.ItemType
	createInputs [maxFormRows]string
	createFocus  int

	statusMsg string
	errMsg    string
}

// NewModel создаёт начальную модель TUI-приложения.
func NewModel(mgr *syncclient.VaultManager, hasSession bool) Model {
	status := "Введите логин и мастер-пароль (Tab — переключение полей, Ctrl+R — режим регистрации)"
	if hasSession {
		status = "Найдена локальная сессия. Введите мастер-пароль для разблокировки (или Ctrl+R для нового аккаунта)"
	}
	return Model{
		mgr:        mgr,
		screen:     screenAuth,
		createType: domain.ItemTypeCredential,
		statusMsg:  status,
	}
}

// Init запускает секундный тикер для живого обновления одноразовых паролей (OTP).
func (m Model) Init() tea.Cmd {
	return tickEverySecond()
}

func tickEverySecond() tea.Cmd {
	return tea.Tick(otpTickInterval, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (m *Model) refreshItems() {
	list, err := m.mgr.ListDecrypted()
	if err != nil {
		m.errMsg = err.Error()
		return
	}
	m.items = list
	if m.cursor >= len(m.items) && len(m.items) > 0 {
		m.cursor = len(m.items) - 1
	}
}

func (m *Model) refreshSelectedOTP() {
	if m.screen != screenDetail || m.selected.Type != domain.ItemTypeOTP {
		return
	}
	var cfg domain.OTPPayload
	if err := json.Unmarshal(m.selected.Payload, &cfg); err != nil {
		m.errMsg = fmt.Sprintf("ошибка чтения OTP: %v", err)
		return
	}
	res, err := crypto.GenerateTOTP(cfg, time.Now())
	if err != nil {
		m.errMsg = err.Error()
		return
	}
	m.otpPreview = res.Code
	m.otpRemain = res.RemainingSeconds
	m.otpPeriod = res.Period
}

func (m *Model) startEdit(item syncclient.DecryptedItem) {
	if item.Type == domain.ItemTypeBinary {
		m.errMsg = "бинарные файлы редактируются через CLI команду gophkeeper add-file"
		return
	}
	m.editID = item.ID
	m.createType = item.Type
	m.createInputs = fillFormFromItem(item)
	m.createFocus = formRowTitle
	m.errMsg = ""
	m.screen = screenCreate
}

func (m *Model) submitAuth() {
	login := strings.TrimSpace(m.authInputs[authFieldLogin])
	pass := m.authInputs[authFieldPassword]
	if pass == "" {
		m.errMsg = "мастер-пароль не может быть пустым"
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), syncclient.DefaultRPCTimeout)
	defer cancel()

	var err error
	switch {
	case m.isRegMode:
		err = m.mgr.Register(ctx, login, pass)
	case login == "":
		err = m.mgr.Unlock(pass)
	default:
		err = m.mgr.Login(ctx, login, pass)
	}

	if err != nil {
		m.errMsg = err.Error()
		return
	}

	m.errMsg = ""
	m.authInputs[authFieldPassword] = ""
	if !m.isRegMode && login != "" {
		_, _ = m.mgr.Sync(ctx)
	}
	m.refreshItems()
	m.screen = screenList
	m.statusMsg = "Хранилище разблокировано. [n] Добавить  [e] Изменить  [s] Синхронизировать  [Enter] Открыть"
}

func (m *Model) submitCreate() {
	if err := saveCreateForm(m.mgr, m.editID, m.createType, m.createInputs); err != nil {
		m.errMsg = err.Error()
		return
	}

	action := "сохранена"
	if m.editID != uuid.Nil {
		action = "обновлена"
	}

	m.editID = uuid.Nil
	m.errMsg = ""
	m.createInputs = [maxFormRows]string{}
	m.refreshItems()
	m.screen = screenList
	m.statusMsg = fmt.Sprintf("Запись %s локально (нажмите [s] для синхронизации с сервером)", action)
}
