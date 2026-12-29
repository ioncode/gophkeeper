package tui_test

import (
	"path/filepath"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ioncode/gophkeeper/internal/client/crypto"
	"github.com/ioncode/gophkeeper/internal/client/storage"
	syncclient "github.com/ioncode/gophkeeper/internal/client/sync"
	"github.com/ioncode/gophkeeper/internal/client/ui/tui"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sendKeys(m tui.Model, text string) tui.Model {
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)})
	return updated.(tui.Model)
}

func sendSpecialKey(m tui.Model, kt tea.KeyType) tui.Model {
	updated, _ := m.Update(tea.KeyMsg{Type: kt})
	return updated.(tui.Model)
}

func TestTUIWorkflowAllTypes(t *testing.T) {
	store, err := storage.Open(filepath.Join(t.TempDir(), "tui_test.db"))
	require.NoError(t, err)
	defer func() { _ = store.Close() }()

	salt, err := crypto.GenerateSalt()
	require.NoError(t, err)
	require.NoError(t, store.SaveSession(storage.Session{
		Login:     "tui_user",
		KDFSalt:   salt,
		UpdatedAt: time.Now(),
	}))

	mgr := syncclient.NewVaultManager(store, nil)
	m := tui.NewModel(mgr, true)
	assert.Contains(t, m.View(), "ВХОД / РАЗБЛОКИРОВКА")

	// Локальная разблокировка
	m = sendSpecialKey(m, tea.KeyTab)
	m = sendKeys(m, "MasterPass123")
	m = sendSpecialKey(m, tea.KeyEnter)
	assert.Contains(t, m.View(), "Хранилище пусто")

	// 1. Создание [PASS]
	m = sendKeys(m, "n")
	m = sendSpecialKey(m, tea.KeyTab)
	m = sendKeys(m, "GitHub")
	m = sendSpecialKey(m, tea.KeyTab)
	m = sendKeys(m, "ioncode")
	m = sendSpecialKey(m, tea.KeyTab)
	m = sendKeys(m, "secret123")
	m = sendSpecialKey(m, tea.KeyEnter)
	assert.Contains(t, m.View(), "[PASS] GitHub (v1)")

	// 2. Создание [TEXT]
	m = sendKeys(m, "n")
	m = sendSpecialKey(m, tea.KeyRight)
	m = sendSpecialKey(m, tea.KeyTab)
	m = sendKeys(m, "SecretNote")
	m = sendSpecialKey(m, tea.KeyTab)
	m = sendKeys(m, "hello world")
	m = sendSpecialKey(m, tea.KeyEnter)
	assert.Contains(t, m.View(), "[TEXT] SecretNote (v1)")

	// 3. Создание [CARD]
	m = sendKeys(m, "n")
	m = sendSpecialKey(m, tea.KeyRight)
	m = sendSpecialKey(m, tea.KeyTab)
	m = sendKeys(m, "MyCard")
	m = sendSpecialKey(m, tea.KeyTab)
	m = sendKeys(m, "4276000011112222")
	m = sendSpecialKey(m, tea.KeyTab)
	m = sendKeys(m, "IVAN")
	m = sendSpecialKey(m, tea.KeyTab)
	m = sendKeys(m, "12/29")
	m = sendSpecialKey(m, tea.KeyTab)
	m = sendKeys(m, "123")
	m = sendSpecialKey(m, tea.KeyEnter)
	assert.Contains(t, m.View(), "[CARD] MyCard (v1)")

	// 4. Создание [OTP]
	m = sendKeys(m, "n")
	m = sendSpecialKey(m, tea.KeyRight)
	m = sendSpecialKey(m, tea.KeyTab)
	m = sendKeys(m, "AWS2FA")
	m = sendSpecialKey(m, tea.KeyTab)
	m = sendKeys(m, "JBSWY3DPEHPK3PXP")
	m = sendSpecialKey(m, tea.KeyEnter)
	assert.Contains(t, m.View(), "[OTP ] AWS2FA (v1)")

	// Просмотр карточки и редактирование ('e')
	m = sendSpecialKey(m, tea.KeyEnter)
	assert.Contains(t, m.View(), "ID:")

	m = sendKeys(m, "e")
	assert.Contains(t, m.View(), "РЕДАКТИРОВАНИЕ ЗАПИСИ")
	m = sendSpecialKey(m, tea.KeyEnter)
	assert.Contains(t, m.View(), "(v2)")

	// Удаление записи ('d')
	m = sendKeys(m, "d")
	assert.Contains(t, m.View(), "помечена на удаление")
}
