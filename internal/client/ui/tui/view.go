package tui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/goccy/go-json"
	"github.com/google/uuid"
	syncclient "github.com/ioncode/gophkeeper/internal/client/sync"
	"github.com/ioncode/gophkeeper/internal/domain"
)

const (
	keyCtrlC     = "ctrl+c"
	keyCtrlR     = "ctrl+r"
	keyTab       = "tab"
	keyEnter     = "enter"
	keyEsc       = "esc"
	keyBackspace = "backspace"
	keyUp        = "up"
	keyDown      = "down"
	keyLeft      = "left"
	keyRight     = "right"

	minItemType = domain.ItemTypeCredential
	maxItemType = domain.ItemTypeOTP
)

// Update обрабатывает события клавиатуры и секундный таймер обновления OTP.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch ev := msg.(type) {
	case tickMsg:
		m.refreshSelectedOTP()
		return m, tickEverySecond()

	case tea.KeyMsg:
		key := ev.String()
		if key == keyCtrlC {
			return m, tea.Quit
		}

		switch m.screen {
		case screenAuth:
			return m.updateAuth(ev)
		case screenList:
			return m.updateList(key)
		case screenDetail:
			return m.updateDetail(key)
		case screenCreate:
			return m.updateCreate(ev)
		}
	}

	return m, nil
}

func (m Model) updateAuth(ev tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch ev.String() {
	case keyCtrlR:
		m.isRegMode = !m.isRegMode
		m.errMsg = ""
	case keyTab, keyDown, keyUp:
		m.authFocus = (m.authFocus + 1) % authFieldsCount
	case keyEnter:
		m.submitAuth()
	case keyBackspace:
		cur := m.authInputs[m.authFocus]
		if len(cur) > 0 {
			m.authInputs[m.authFocus] = cur[:len(cur)-1]
		}
	default:
		if len(ev.Runes) > 0 {
			m.authInputs[m.authFocus] += string(ev.Runes)
		}
	}
	return m, nil
}

func (m Model) updateList(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "q":
		return m, tea.Quit
	case keyUp, "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case keyDown, "j":
		if m.cursor < len(m.items)-1 {
			m.cursor++
		}
	case keyEnter:
		if len(m.items) > 0 {
			m.selected = m.items[m.cursor]
			m.screen = screenDetail
			m.refreshSelectedOTP()
		}
	case "n":
		m.editID = uuid.Nil
		m.createInputs = [maxFormRows]string{}
		m.createFocus = formRowType
		m.errMsg = ""
		m.screen = screenCreate
	case "e":
		if len(m.items) > 0 {
			m.startEdit(m.items[m.cursor])
		}
	case "d":
		if len(m.items) > 0 {
			if err := m.mgr.Delete(m.items[m.cursor].ID); err != nil {
				m.errMsg = err.Error()
			} else {
				m.refreshItems()
				m.statusMsg = "Запись помечена на удаление (нажмите [s] для синхронизации)"
			}
		}
	case "s":
		ctx, cancel := context.WithTimeout(context.Background(), syncclient.DefaultRPCTimeout)
		conflicts, err := m.mgr.Sync(ctx)
		cancel()
		if err != nil {
			m.errMsg = fmt.Sprintf("ошибка синхронизации: %v", err)
		} else {
			m.errMsg = ""
			m.refreshItems()
			m.statusMsg = fmt.Sprintf("Синхронизация завершена (конфликтов разрешено: %d)", conflicts)
		}
	}
	return m, nil
}

func (m Model) updateDetail(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "e":
		m.startEdit(m.selected)
	case keyEsc, "q", keyBackspace:
		m.screen = screenList
		m.otpPreview = ""
	}
	return m, nil
}

func (m Model) updateCreate(ev tea.KeyMsg) (tea.Model, tea.Cmd) {
	rowsCount := totalRowsForType(m.createType)
	isEditing := m.editID != uuid.Nil

	switch ev.String() {
	case keyEsc:
		m.editID = uuid.Nil
		m.screen = screenList
	case keyTab, keyDown:
		m.createFocus = (m.createFocus + 1) % rowsCount
		if isEditing && m.createFocus == formRowType {
			m.createFocus = formRowTitle
		}
	case keyUp:
		m.createFocus = (m.createFocus - 1 + rowsCount) % rowsCount
		if isEditing && m.createFocus == formRowType {
			m.createFocus = rowsCount - 1
		}
	case keyLeft:
		if !isEditing && m.createFocus == formRowType {
			m.cycleCreateType(-1)
		}
	case keyRight:
		if !isEditing && m.createFocus == formRowType {
			m.cycleCreateType(1)
		}
	case keyEnter:
		m.submitCreate()
	case keyBackspace:
		if m.createFocus != formRowType {
			cur := m.createInputs[m.createFocus]
			if len(cur) > 0 {
				m.createInputs[m.createFocus] = cur[:len(cur)-1]
			}
		}
	default:
		if m.createFocus != formRowType && len(ev.Runes) > 0 {
			m.createInputs[m.createFocus] += string(ev.Runes)
		}
	}
	return m, nil
}

func (m *Model) cycleCreateType(delta int) {
	next := int(m.createType) + delta
	if next == int(domain.ItemTypeBinary) {
		next += delta
	}
	if next < int(minItemType) {
		next = int(maxItemType)
	}
	if next > int(maxItemType) {
		next = int(minItemType)
	}
	m.createType = domain.ItemType(next)
	m.createInputs = [maxFormRows]string{}
	m.createFocus = formRowType
}

// View отрисовывает текущий экран терминального интерфейса.
func (m Model) View() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render(" GOPHKEEPER — Zero-Knowledge Vault "))
	b.WriteString("\n\n")

	switch m.screen {
	case screenAuth:
		b.WriteString(m.viewAuth())
	case screenList:
		b.WriteString(m.viewList())
	case screenDetail:
		b.WriteString(m.viewDetail())
	case screenCreate:
		b.WriteString(m.viewCreate())
	}

	if m.errMsg != "" {
		b.WriteString("\n")
		b.WriteString(errorStyle.Render("Ошибка: " + m.errMsg))
	}
	if m.statusMsg != "" {
		b.WriteString("\n")
		b.WriteString(statusStyle.Render(m.statusMsg))
	}
	b.WriteString("\n")
	return b.String()
}

func (m Model) viewAuth() string {
	mode := "ВХОД / РАЗБЛОКИРОВКА"
	if m.isRegMode {
		mode = "РЕГИСТРАЦИЯ НОВОГО ПОЛЬЗОВАТЕЛЯ"
	}

	maskedPass := strings.Repeat("*", len(m.authInputs[authFieldPassword]))
	loginCursor := " "
	passCursor := " "
	if m.authFocus == authFieldLogin {
		loginCursor = ">"
	} else {
		passCursor = ">"
	}

	return fmt.Sprintf(
		"%s\n\n%s Логин (пусто для локальной разблокировки): %s\n%s Мастер-пароль: %s\n\n[Enter] Подтвердить  [Tab] Поле  [Ctrl+R] Сменить режим  [Ctrl+C] Выход\n",
		subtitleStyle.Render(mode),
		loginCursor, m.authInputs[authFieldLogin],
		passCursor, maskedPass,
	)
}

func (m Model) viewList() string {
	if len(m.items) == 0 {
		return "Хранилище пусто.\n\n[n] Добавить секрет  [s] Синхронизировать  [q] Выход\n"
	}

	var b strings.Builder
	for i, item := range m.items {
		prefix := "  "
		line := fmt.Sprintf("%s %s (v%d)", formatItemType(item.Type), item.Title, item.Revision)
		if item.Dirty {
			line += " *"
		}
		if i == m.cursor {
			prefix = "> "
			line = selectedRowStyle.Render(line)
		}
		b.WriteString(prefix + line + "\n")
	}
	b.WriteString("\n[↑/↓] Выбор  [Enter] Открыть  [n] Добавить  [e] Изменить  [d] Удалить  [s] Синхронизировать  [q] Выход\n")
	return b.String()
}

func (m Model) viewDetail() string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("%s %s\n", formatItemType(m.selected.Type), selectedRowStyle.Render(m.selected.Title)))
	b.WriteString(subtitleStyle.Render(fmt.Sprintf("ID: %s | Версия: %d | Мета: %s", m.selected.ID, m.selected.Revision, m.selected.Meta)))
	b.WriteString("\n\n")

	switch m.selected.Type {
	case domain.ItemTypeCredential:
		var p domain.CredentialPayload
		_ = json.Unmarshal(m.selected.Payload, &p)
		b.WriteString(fmt.Sprintf("Логин:  %s\nПароль: %s\nURL:    %s\n", p.Login, p.Password, p.URL))
	case domain.ItemTypeText:
		var p domain.TextPayload
		_ = json.Unmarshal(m.selected.Payload, &p)
		b.WriteString(fmt.Sprintf("Текст:\n%s\n", p.Content))
	case domain.ItemTypeCard:
		var p domain.CardPayload
		_ = json.Unmarshal(m.selected.Payload, &p)
		b.WriteString(fmt.Sprintf("Номер:     %s\nДержатель: %s\nСрок:      %s\nCVV:       %s\n", p.Number, p.HolderName, p.Expiry, p.CVV))
	case domain.ItemTypeOTP:
		bar := strings.Repeat("█", m.otpRemain) + strings.Repeat("░", max(0, m.otpPeriod-m.otpRemain))
		b.WriteString(otpCodeStyle.Render(m.otpPreview))
		b.WriteString(fmt.Sprintf("\nОсталось: %2d сек [%s]\n", m.otpRemain, bar))
	case domain.ItemTypeBinary:
		b.WriteString("Бинарный файл (используйте CLI команду gophkeeper get-file для выгрузки на диск)\n")
	}

	b.WriteString("\n[e] Редактировать  [Esc] Назад к списку\n")
	return b.String()
}

func (m Model) viewCreate() string {
	specs := fieldsForType(m.createType)
	rowsCount := len(specs) + 2

	isEditing := m.editID != uuid.Nil
	header := "НОВАЯ ЗАПИСЬ"
	if m.editID != uuid.Nil {
		header = "РЕДАКТИРОВАНИЕ ЗАПИСИ"
	}

	var b strings.Builder
	b.WriteString(subtitleStyle.Render(header))
	b.WriteString("\n\n")

	for row := range rowsCount {
		cursor := "  "
		if row == m.createFocus {
			cursor = "> "
		}

		switch row {
		case formRowType:
			b.WriteString(fmt.Sprintf("%sТип (←/→): %s\n", cursor, formatItemType(m.createType)))
		case formRowTitle:
			b.WriteString(fmt.Sprintf("%sНазвание:  %s\n", cursor, m.createInputs[formRowTitle]))
		default:
			spec := specs[row-2]
			val := m.createInputs[row]
			if spec.secret {
				val = strings.Repeat("*", len(val))
			}
			b.WriteString(fmt.Sprintf("%s%s%s\n", cursor, spec.label, val))
		}
	}
	if isEditing {
		b.WriteString("\n[Tab] Следующее поле  [Enter] Сохранить  [Esc] Отмена\n")
	} else {
		b.WriteString("\n[Tab] Следующее поле  [←/→] Тип секрета  [Enter] Сохранить  [Esc] Отмена\n")
	}
	return b.String()
}
